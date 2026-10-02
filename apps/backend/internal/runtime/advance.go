package runtime

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/google/uuid"
)

func (s *Service) AdvanceAll(ctx context.Context) error {
	_, err := s.AdvanceAllWithCount(ctx)
	return err
}

func (s *Service) AdvanceAllWithCount(ctx context.Context) (int, error) {
	now := s.now()
	executions, err := s.repo.ClaimReadyExecutions(ctx, s.workerID, s.workerBatch, now.Add(s.leaseTTL), now)
	if err != nil {
		return 0, err
	}
	limit := max(s.workerConcurrency, 1)
	sem := make(chan struct{}, limit)
	var wg sync.WaitGroup
	var errorsMu sync.Mutex
	var advanceErrors []error
	for _, execution := range executions {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			if err := s.AdvanceExecution(ctx, execution); err != nil {
				errorsMu.Lock()
				advanceErrors = append(advanceErrors, err)
				errorsMu.Unlock()
			}
		})
	}
	wg.Wait()
	return len(executions), errors.Join(advanceErrors...)
}

func (s *Service) AdvanceRequest(ctx context.Context, requestID string) error {
	return s.advanceRequest(ctx, requestID, "")
}

func (s *Service) AdvanceExecution(ctx context.Context, execution WorkflowExecution) error {
	return s.advanceRequest(ctx, execution.RequestID, execution.ExecutionID)
}

func (s *Service) advanceRequest(ctx context.Context, requestID, onlyExecutionID string) error {
	lock := s.lock(requestID)
	lock.Lock()
	defer lock.Unlock()

	request, err := s.repo.GetRequest(ctx, requestID)
	if err != nil {
		return err
	}
	if request.Status != RequestStatusActive {
		return nil
	}
	version, err := s.workflowForRequest(ctx, request)
	if err != nil {
		return err
	}
	blocks := version.Definition.BlockMap()
	now := s.now()
	for _, execution := range request.ActiveExecutions {
		if onlyExecutionID != "" && execution.ExecutionID != onlyExecutionID {
			continue
		}
		if execution.Status != ExecutionStatusWaiting {
			continue
		}
		block := blocks[execution.BlockID]
		if block.Kind != BlockKindReceive && block.Kind != BlockKindRace {
			continue
		}
		topic := block.Topic
		if block.Kind == BlockKindRace {
			topic = execution.WaitingTopic
		}
		message, lookupErr := s.repo.PendingInboxMessage(ctx, request.WorkflowName, request.RequestID, request.BusinessKey, topic, now)
		if errors.Is(lookupErr, ErrNotFound) {
			continue
		}
		if lookupErr != nil {
			return lookupErr
		}
		events := make([]RequestEvent, 0, 2)
		if err := s.applyReceive(ctx, &request, version, execution.ExecutionID, topic, message.Payload, "message:"+message.MessageID, now, &events); err != nil {
			return err
		}
		request.Revision++
		request.UpdatedAt = now
		write := ServiceJobWrite{Kind: ServiceJobConsumeInbox, MessageID: message.MessageID, ExecutionID: execution.ExecutionID, Now: now}
		return s.repo.CommitRequestTransition(ctx, request, events, request.Revision-1, []ServiceJobWrite{write})
	}
	events := make([]RequestEvent, 0)
	step := advanceStep{
		service:   s,
		ctx:       ctx,
		version:   version,
		request:   &request,
		events:    &events,
		now:       now,
		jobWrites: &[]ServiceJobWrite{},
	}
	changed := step.reconcileScopes()
	for idx, execution := range request.ActiveExecutions {
		if request.Status != RequestStatusActive {
			break
		}
		if execution.ScopeInterruptID != "" {
			continue
		}
		// A previous BPMN token in this same pass may have terminated its
		// containing scope. Do not dispatch the stale copy from the range slice.
		if !executionIsLive(request.ActiveExecutions, execution.ExecutionID) {
			continue
		}
		if onlyExecutionID != "" && execution.ExecutionID != onlyExecutionID {
			continue
		}
		block := blocks[execution.BlockID]
		serviceJobReady := onlyExecutionID != "" && execution.Status == ExecutionStatusWaiting && block.Kind == BlockKindService
		if execution.Status != ExecutionStatusActive && !isDueWaitingExecution(execution, block, now) && !serviceJobReady {
			continue
		}
		changed = true
		if execution.Status == ExecutionStatusWaiting && execution.DelayedTarget != "" && execution.WakeUpAt != nil && !now.Before(*execution.WakeUpAt) {
			nextExecutionID := execution.ExecutionID
			if execution.DelayedTarget != execution.BlockID {
				nextExecutionID = uuid.NewString()
			}
			step.activateNextBlockFromEdge(idx, execution.DelayedTarget, nextExecutionID, execution.DelayedEdgeID, execution.ArrivalID)
			step.addEvent(execution.ExecutionID, workflow.EventTypeTimerFired, "delayed route fired", workflow.NewEventPayload(workflow.PayloadBlockID(execution.BlockID), workflow.PayloadTo(execution.DelayedTarget), workflow.PayloadEdgeID(execution.DelayedEdgeID)))
			step.addActivatedEvent(nextExecutionID, execution.DelayedTarget, execution.DelayedEdgeID)
			continue
		}
		step.handleExecution(idx, execution, block)
		if request.Status != RequestStatusActive {
			break
		}
	}
	if request.Status == RequestStatusActive && step.reconcileScopes() {
		changed = true
	}
	if request.Status == RequestStatusActive && step.reconcileBPMNJoins() {
		changed = true
	}
	if request.Status == RequestStatusActive && step.reconcileSubprocesses() {
		changed = true
	}
	if !changed {
		return nil
	}
	request.Revision++
	request.UpdatedAt = now
	request.ActiveExecutions = filterActiveExecutions(request.ActiveExecutions)
	if len(request.ActiveExecutions) == 0 && request.Status == RequestStatusActive {
		request.Status = RequestStatusCompleted
	}
	if err := s.repo.CommitRequestTransition(ctx, request, events, request.Revision-1, *step.jobWrites); err != nil {
		return err
	}
	return nil
}

func executionIsLive(executions []ExecutionState, executionID string) bool {
	for _, execution := range executions {
		if execution.ExecutionID == executionID {
			return isLiveExecution(execution)
		}
	}
	return false
}

type advanceStep struct {
	service   *Service
	ctx       context.Context
	version   WorkflowSnapshot
	request   *Request
	events    *[]RequestEvent
	now       time.Time
	jobWrites *[]ServiceJobWrite
}

func isDueWaitingExecution(execution ExecutionState, block BlockSpec, now time.Time) bool {
	if execution.Status != ExecutionStatusWaiting {
		return false
	}
	if block.Kind == BlockKindTimer && block.ThrowKind == "conditionCatch" {
		return true
	}
	if execution.WakeUpAt == nil {
		return false
	}
	if block.Kind != BlockKindTimer && block.Kind != BlockKindService && block.Kind != BlockKindTask && block.Kind != BlockKindReceive {
		return execution.DelayedTarget != "" || block.Kind == BlockKindRace
	}
	return !now.Before(*execution.WakeUpAt)
}
