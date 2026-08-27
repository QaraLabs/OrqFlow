package runtime

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/operator"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/google/uuid"
)

type Service struct {
	repo              Repository
	mu                sync.Mutex
	locks             map[string]*sync.Mutex
	workerID          string
	workerBatch       int
	workerConcurrency int
	leaseTTL          time.Duration
}

const (
	initialRequestRevision   = 1
	requestEventHistoryLimit = 100
	runtimeRecentEventLimit  = 50
	runtimeDeploymentLimit   = 50
	defaultWorkerBatchSize   = 32
	defaultWorkerConcurrency = 4
	defaultWorkerLeaseTTL    = 30 * time.Second
)

type OperatorActionType string

const (
	OperatorActionCancel  OperatorActionType = "cancel"
	OperatorActionRestart OperatorActionType = "restart"
)

func NewService(repo Repository) *Service {
	return &Service{repo: repo, locks: map[string]*sync.Mutex{}, workerID: uuid.NewString(), workerBatch: defaultWorkerBatchSize, workerConcurrency: defaultWorkerConcurrency, leaseTTL: defaultWorkerLeaseTTL}
}

func (s *Service) ConfigureWorker(workerID string, batchSize int, concurrency int, leaseTTL time.Duration) {
	if workerID != "" {
		s.workerID = workerID
	}
	if batchSize > 0 {
		s.workerBatch = batchSize
	}
	if concurrency > 0 {
		s.workerConcurrency = concurrency
	}
	if leaseTTL > 0 {
		s.leaseTTL = leaseTTL
	}
}

func (s *Service) BootstrapEmpty(ctx context.Context) error {
	return s.repo.BootstrapEmpty(ctx, RuntimeStatus{
		ObservedAt: time.Now().UTC(),
		Healthy:    true,
		LastError:  ErrNoActiveWorkflow.Error(),
	})
}

func (s *Service) CreateRequest(ctx context.Context, payload map[string]any, correlationID string) (Request, error) {
	return s.CreateRequestWithBusinessKey(ctx, payload, "", correlationID)
}

func (s *Service) CreateRequestWithBusinessKey(ctx context.Context, payload map[string]any, businessKey, correlationID string) (Request, error) {
	snapshot, err := s.repo.ActiveSnapshot(ctx)
	if err != nil {
		return Request{}, err
	}
	if issues := ValidatePayload(snapshot.Definition.Entry.Schema, payload); len(issues) > 0 {
		return Request{}, ValidationErrors{Issues: issues}
	}
	for key := range payload {
		if IsReservedTopLevelKey(key) {
			return Request{}, ValidationErrors{Issues: []ValidationIssue{issue("reserved_key", "payload", key, fmt.Sprintf("payload key %q is reserved", key), "remove top-level keys starting with underscore")}}
		}
	}
	now := time.Now().UTC()
	requestID := uuid.NewString()
	executionID := uuid.NewString()
	start := snapshot.Definition.StartBlock()
	blocks := map[string]BlockState{
		start.ID: {
			BlockID:     start.ID,
			Status:      BlockRuntimeStatusActive,
			ExecutionID: executionID,
			ActivatedAt: ptr(now),
		},
	}
	contextState := maps.Clone(payload)
	SetRequestSystemMetadata(contextState, requestID)
	SetWorkflowSystemMetadata(contextState, snapshot)
	request := Request{
		RequestID:               requestID,
		BusinessKey:             strings.TrimSpace(businessKey),
		WorkflowName:            snapshot.Definition.Name,
		WorkflowSnapshotID:      snapshot.SnapshotID,
		WorkflowCommitHash:      snapshot.CommitHash,
		WorkflowShortCommitHash: snapshot.ShortCommitHash,
		WorkflowSourceRef:       snapshot.SourceRef,
		Status:                  RequestStatusActive,
		Context:                 contextState,
		Blocks:                  blocks,
		ActiveExecutions: []ExecutionState{{
			ExecutionID: executionID,
			BlockID:     start.ID,
			Status:      ExecutionStatusActive,
			StartedAt:   now,
			UpdatedAt:   now,
		}},
		Revision:  initialRequestRevision,
		CreatedAt: now,
		UpdatedAt: now,
	}
	events := []RequestEvent{newTransitionEvent(now, requestID, executionID, workflow.EventTypeRequestCreated, "request created on active workflow", workflow.NewEventPayload(workflow.PayloadWorkflowCommitHash(snapshot.CommitHash)), correlationID)}
	events = append(events, newTransitionEvent(now, requestID, executionID, workflow.EventTypeStepActivated, "start block activated", workflow.NewEventPayload(workflow.PayloadBlockID(start.ID)), correlationID))
	if err := s.repo.CreateRequest(ctx, request, events); err != nil {
		return Request{}, err
	}
	return request, nil
}

func (s *Service) CorrelateMessage(ctx context.Context, requestID, businessKey, topic string, payload map[string]any, correlationID string) (Request, error) {
	executions, err := s.repo.FindWaitingExecutions(ctx, strings.TrimSpace(requestID), strings.TrimSpace(businessKey), strings.TrimSpace(topic))
	if err != nil {
		return Request{}, err
	}
	if len(executions) == 0 {
		return Request{}, ErrNotFound
	}
	if len(executions) != 1 {
		return Request{}, ErrConflict
	}
	return s.HandleReceive(ctx, executions[0].RequestID, executions[0].ExecutionID, topic, payload, correlationID)
}

func (s *Service) UpdateVariables(ctx context.Context, requestID string, input workflow.UpdateVariablesInput, correlationID string) (Request, error) {
	lock := s.lock(requestID)
	request, err := func() (Request, error) {
		lock.Lock()
		defer lock.Unlock()
		request, err := s.repo.GetRequest(ctx, requestID)
		if err != nil {
			return Request{}, err
		}
		if input.ExpectedRevision != 0 && input.ExpectedRevision != request.Revision {
			return Request{}, ErrConflict
		}
		if err := ValidateUserContextMutations(input.Set); err != nil {
			return Request{}, err
		}
		for path, value := range input.Set {
			if err := Set(request.Context, path, value); err != nil {
				return Request{}, err
			}
		}
		for _, path := range input.Delete {
			if _, ok := workflow.Get(request.Context, path); !ok {
				continue
			}
			if err := workflow.Delete(request.Context, path); err != nil {
				return Request{}, err
			}
		}
		now := time.Now().UTC()
		expectedRevision := request.Revision
		request.Revision++
		request.UpdatedAt = now
		event := newTransitionEvent(now, request.RequestID, "", workflow.EventTypeVariablesUpdated, "request variables updated", nil, correlationID)
		if err := s.repo.UpdateRequest(ctx, request, []RequestEvent{event}, expectedRevision); err != nil {
			return Request{}, err
		}
		return request, nil
	}()
	if err != nil {
		return Request{}, err
	}
	if request.Status == RequestStatusActive {
		if err := s.AdvanceRequest(ctx, requestID); err != nil {
			return Request{}, err
		}
	}
	request, err = s.GetRequest(ctx, requestID)
	if err != nil {
		return Request{}, err
	}
	return request, nil
}

func (s *Service) GetRequest(ctx context.Context, requestID string) (Request, error) {
	request, err := s.repo.GetRequest(ctx, requestID)
	if err != nil {
		return Request{}, err
	}
	request.Events, _ = s.repo.ListEvents(ctx, requestID, requestEventHistoryLimit)
	return request, nil
}

func (s *Service) ListRequests(ctx context.Context, includeCompleted bool, limit int) ([]Request, error) {
	return s.repo.ListRequests(ctx, includeCompleted, limit)
}

func (s *Service) SearchRequests(ctx context.Context, input operator.SearchInput) (operator.RequestsPage, error) {
	return s.repo.SearchRequests(ctx, input)
}

func (s *Service) RuntimeSummary(ctx context.Context) (RuntimeSummary, error) {
	activeSnapshot, err := s.repo.ActiveSnapshot(ctx)
	noActiveWorkflow := errors.Is(err, ErrNoActiveWorkflow)
	if err != nil && !noActiveWorkflow {
		return RuntimeSummary{}, err
	}
	counts, err := s.repo.RequestStatusCounts(ctx)
	if err != nil {
		return RuntimeSummary{}, err
	}
	status, _ := s.repo.RuntimeStatus(ctx)
	workflowCommits, _ := s.repo.RequestWorkflowCommitSummaries(ctx)
	deployments, _ := s.repo.ListDeployments(ctx, runtimeDeploymentLimit)
	recentEvents, _ := s.repo.ListRecentEvents(ctx, runtimeRecentEventLimit)
	serviceTopics := []string{}
	definition := activeSnapshot.Definition
	if !noActiveWorkflow {
		seen := map[string]bool{}
		for _, block := range definition.Blocks {
			if block.Kind == BlockKindService && block.Topic != "" && !seen[block.Topic] {
				seen[block.Topic] = true
				serviceTopics = append(serviceTopics, block.Topic)
			}
		}
		sort.Strings(serviceTopics)
	} else {
		definition.Blocks = []BlockSpec{}
	}
	return RuntimeSummary{
		System:             RuntimeSystem{Now: time.Now().UTC()},
		WorkflowStatus:     status,
		Deployments:        deployments,
		WorkflowCommits:    workflowCommits,
		ActiveRequests:     counts.Active,
		CompletedRequests:  counts.Completed,
		IncidentRequests:   counts.Incident,
		ServiceTopics:      serviceTopics,
		RecentEvents:       recentEvents,
		WorkflowDefinition: definition,
		WorkflowValidation: status.ValidationIssues,
	}, nil
}

func (s *Service) HandleReceive(ctx context.Context, requestID, executionID, topic string, payload map[string]any, correlationID string) (Request, error) {
	lock := s.lock(requestID)
	lock.Lock()
	defer lock.Unlock()

	request, err := s.repo.GetRequest(ctx, requestID)
	if err != nil {
		return Request{}, err
	}
	if request.Status == RequestStatusCancelled || request.Status == RequestStatusCompleted || request.Status == RequestStatusFailed {
		return Request{}, ErrInvalidReceiveState
	}
	version, err := s.workflowForRequest(ctx, request)
	if err != nil {
		return Request{}, err
	}
	blockByID := version.Definition.BlockMap()
	events := make([]RequestEvent, 0)
	now := time.Now().UTC()
	found := false
	for idx, execution := range request.ActiveExecutions {
		if execution.ExecutionID != executionID {
			continue
		}
		block := blockByID[execution.BlockID]
		if execution.Status != ExecutionStatusWaiting || !canAcceptMessage(block, execution, topic) {
			return Request{}, ErrInvalidReceiveState
		}
		if err := ValidateUserContextMutations(payload); err != nil {
			return Request{}, ValidationErrors{Issues: []ValidationIssue{issue("invalid_context_mutation", "payload", "", err.Error(), "use only non-system top-level keys")}}
		}
		for key, value := range payload {
			if err := Set(request.Context, key, value); err != nil {
				return Request{}, ValidationErrors{Issues: []ValidationIssue{issue("invalid_context_mutation", key, key, err.Error(), "use only non-system top-level keys")}}
			}
		}
		request.ActiveExecutions[idx].Status = ExecutionStatusActive
		request.ActiveExecutions[idx].WaitingTopic = ""
		request.ActiveExecutions[idx].UpdatedAt = now
		blockState := request.Blocks[execution.BlockID]
		blockState.Status = BlockRuntimeStatusCompleted
		blockState.CompletedAt = ptr(now)
		blockState.WaitingTopic = ""
		request.Blocks[execution.BlockID] = blockState
		var next FlowEdgeSpec
		if block.Kind == BlockKindRace {
			next = FlowEdgeSpec{ID: execution.RaceEdgeID, From: block.ID, To: execution.RaceTarget, ArrivalID: execution.ArrivalID}
			cancelRaceSiblings(&request, execution, now)
		} else {
			var ok bool
			next, ok = firstOutgoing(block)
			if !ok {
				return Request{}, ErrInvalidReceiveState
			}
		}
		activateExecution(&request, idx, next.To, executionID, now)
		request.ActiveExecutions[idx].ArrivalID = next.ArrivalID
		events = append(events, newTransitionEvent(now, requestID, executionID, workflow.EventTypeReceiveMessageAccepted, "receive topic accepted", workflow.NewEventPayload(workflow.PayloadTopic(topic)), correlationID))
		events = append(events, newTransitionEvent(now, requestID, executionID, workflow.EventTypeStepActivated, fmt.Sprintf("block %s activated", next.To), workflow.NewEventPayload(workflow.PayloadBlockID(next.To), workflow.PayloadEdgeID(next.ID)), correlationID))
		found = true
		break
	}
	if !found {
		return Request{}, ErrInvalidReceiveState
	}
	request.Revision++
	request.UpdatedAt = now
	if err := s.repo.UpdateRequest(ctx, request, events, request.Revision-1); err != nil {
		return Request{}, err
	}
	return request, nil
}

func canAcceptMessage(block BlockSpec, execution ExecutionState, topic string) bool {
	if block.Kind == BlockKindReceive {
		return block.Topic == topic
	}
	return block.Kind == BlockKindRace && execution.WaitingTopic == topic && execution.RaceTarget != ""
}

func (s *Service) CompleteTask(ctx context.Context, input TaskCompletionInput, correlationID string) (Request, error) {
	if input.RequestID == "" || input.TaskID == "" {
		return Request{}, ErrInvalidTaskState
	}
	lock := s.lock(input.RequestID)
	lock.Lock()
	defer lock.Unlock()

	request, err := s.repo.GetRequest(ctx, input.RequestID)
	if err != nil {
		return Request{}, err
	}
	if request.Status != RequestStatusActive {
		return Request{}, ErrInvalidTaskState
	}
	version, err := s.workflowForRequest(ctx, request)
	if err != nil {
		return Request{}, err
	}
	blockByID := version.Definition.BlockMap()
	now := time.Now().UTC()
	events := make([]RequestEvent, 0, 2)
	for idx, execution := range request.ActiveExecutions {
		if execution.Status != ExecutionStatusWaiting || execution.TaskID != input.TaskID {
			continue
		}
		block := blockByID[execution.BlockID]
		if block.Kind != BlockKindTask {
			return Request{}, ErrInvalidTaskState
		}
		if input.Topic != "" && execution.TaskTopic != input.Topic {
			return Request{}, ErrInvalidTaskState
		}
		if err := ValidateUserContextMutations(input.Output); err != nil {
			return Request{}, ValidationErrors{Issues: []ValidationIssue{issue("invalid_context_mutation", "output", "", err.Error(), "use only non-system top-level keys")}}
		}
		for key, value := range input.Output {
			if err := Set(request.Context, key, value); err != nil {
				return Request{}, ValidationErrors{Issues: []ValidationIssue{issue("invalid_context_mutation", key, key, err.Error(), "use only non-system top-level keys")}}
			}
		}
		current := request.Blocks[execution.BlockID]
		current.Status = BlockRuntimeStatusCompleted
		current.CompletedAt = ptr(now)
		current.TaskID = ""
		current.TaskTopic = ""
		request.Blocks[execution.BlockID] = current
		next, ok := firstOutgoing(block)
		if !ok {
			return Request{}, ErrInvalidTaskState
		}
		activateExecution(&request, idx, next.To, execution.ExecutionID, now)
		request.ActiveExecutions[idx].ArrivalID = next.ArrivalID
		events = append(events, newTransitionEvent(now, request.RequestID, execution.ExecutionID, workflow.EventTypeTaskCompleted, "task completed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTaskID(input.TaskID), workflow.PayloadTopic(execution.TaskTopic)), correlationID))
		events = append(events, newTransitionEvent(now, request.RequestID, execution.ExecutionID, workflow.EventTypeStepActivated, fmt.Sprintf("block %s activated", next.To), workflow.NewEventPayload(workflow.PayloadBlockID(next.To), workflow.PayloadEdgeID(next.ID)), correlationID))
		request.Revision++
		request.UpdatedAt = now
		if err := s.repo.UpdateRequest(ctx, request, events, request.Revision-1); err != nil {
			return Request{}, err
		}
		return request, nil
	}
	return Request{}, ErrInvalidTaskState
}

func cancelRaceSiblings(request *Request, winner ExecutionState, now time.Time) {
	groupID := winner.RaceGroupID
	if groupID == "" {
		groupID = winner.ParentExecutionID
	}
	for idx := range request.ActiveExecutions {
		execution := request.ActiveExecutions[idx]
		if execution.ExecutionID == winner.ExecutionID {
			continue
		}
		if execution.BlockID == winner.BlockID && execution.RaceGroupID == groupID {
			request.ActiveExecutions[idx].Status = ExecutionStatusCancelled
			request.ActiveExecutions[idx].UpdatedAt = now
		}
	}
}

func (s *Service) ApplyOperatorAction(ctx context.Context, requestID string, action OperatorAction) (Request, error) {
	lock := s.lock(requestID)
	lock.Lock()
	defer lock.Unlock()

	request, err := s.repo.GetRequest(ctx, requestID)
	if err != nil {
		return Request{}, err
	}
	if action.ExpectedRevision != 0 && request.Revision != action.ExpectedRevision {
		return Request{}, ErrConflict
	}
	events := make([]RequestEvent, 0, 1)
	now := time.Now().UTC()
	switch action.Action {
	case string(OperatorActionCancel):
		request.Status = RequestStatusCancelled
		for idx := range request.ActiveExecutions {
			request.ActiveExecutions[idx].Status = ExecutionStatusCancelled
			request.ActiveExecutions[idx].UpdatedAt = now
		}
		cancelLiveBlockStates(request.Blocks, now)
		events = append(events, newTransitionEvent(now, requestID, action.ExecutionID, workflow.EventTypeOperatorCancelled, "operator cancelled request", nil, action.CorrelationID))
	case string(OperatorActionRestart):
		if request.Status != RequestStatusIncidentRestartable || request.Incident == nil {
			return Request{}, ErrInvalidOperator
		}
		for idx := range request.ActiveExecutions {
			if request.ActiveExecutions[idx].ExecutionID == request.Incident.ExecutionID {
				request.ActiveExecutions[idx].Status = ExecutionStatusActive
				request.ActiveExecutions[idx].BlockID = request.Incident.BlockID
				request.ActiveExecutions[idx].UpdatedAt = now
			}
		}
		request.Status = RequestStatusActive
		request.Incident = nil
		events = append(events, newTransitionEvent(now, requestID, action.ExecutionID, workflow.EventTypeOperatorRestarted, "operator restarted incident execution", nil, action.CorrelationID))
	default:
		return Request{}, ErrInvalidOperator
	}
	request.Revision++
	request.UpdatedAt = now
	if err := s.repo.UpdateRequest(ctx, request, events, request.Revision-1); err != nil {
		return Request{}, err
	}
	return request, nil
}

func (s *Service) ActiveWorkflow(ctx context.Context) (WorkflowSnapshot, error) {
	return s.repo.ActiveSnapshot(ctx)
}

func (s *Service) WorkflowByCommitHash(ctx context.Context, commitHash string) (WorkflowSnapshot, error) {
	return s.repo.WorkflowSnapshotByCommitHash(ctx, commitHash)
}

func (s *Service) RuntimeStatus(ctx context.Context) (RuntimeStatus, error) {
	return s.repo.RuntimeStatus(ctx)
}

func (s *Service) publishWorkflowForTest(ctx context.Context, definition WorkflowDefinition, sourceContract string, source SourceMetadata) (WorkflowSnapshot, error) {
	source = ensureSourceMetadata(source, sourceContract)
	if current, err := s.repo.ActiveSnapshot(ctx); err == nil && current.SnapshotID == source.SourceGraphHash {
		return current, nil
	}
	if existing, err := s.repo.WorkflowSnapshot(ctx, source.SourceGraphHash); err == nil {
		status := RuntimeStatus{ObservedAt: time.Now().UTC(), Healthy: true, SnapshotID: existing.SnapshotID, CommitHash: existing.CommitHash, ShortCommitHash: existing.ShortCommitHash, SourceRef: existing.SourceRef, SourceGraphHash: existing.SourceGraphHash}
		if err := s.repo.PublishSnapshot(ctx, existing, status); err != nil {
			return WorkflowSnapshot{}, err
		}
		return existing, nil
	} else if !errors.Is(err, ErrNotFound) {
		return WorkflowSnapshot{}, err
	}
	latestRevision, err := s.repo.LatestSnapshotRevision(ctx, source.SourceGraphHash)
	if err != nil {
		return WorkflowSnapshot{}, err
	}
	published, err := buildSnapshot(definition, sourceContract, source, latestRevision+1, WorkflowSnapshotLifecycleActive)
	if err != nil {
		return WorkflowSnapshot{}, err
	}
	status := RuntimeStatus{ObservedAt: time.Now().UTC(), Healthy: true, SnapshotID: published.SnapshotID, CommitHash: published.CommitHash, ShortCommitHash: published.ShortCommitHash, SourceRef: published.SourceRef, SourceGraphHash: published.SourceGraphHash}
	if err := s.repo.PublishSnapshot(ctx, published, status); err != nil {
		return WorkflowSnapshot{}, err
	}
	return published, nil
}

func (s *Service) MarkWorkflowDeploymentError(ctx context.Context, err error) error {
	status, _ := s.repo.RuntimeStatus(ctx)
	status.ObservedAt = time.Now().UTC()
	status.Healthy = false
	status.LastError = err.Error()
	return s.repo.UpdateRuntimeStatus(ctx, status)
}

func (s *Service) DeployWorkflow(ctx context.Context, input CreateDeploymentInput) (WorkflowDeployment, error) {
	if input.Source.Type == "" {
		input.Source.Type = "git"
	}
	current, currentErr := s.repo.ActiveSnapshot(ctx)
	definition, sourceContract, sourceMeta, err := LoadDefinitionDeploymentSource(ctx, input.Source)
	if err != nil {
		_ = s.MarkWorkflowDeploymentError(ctx, err)
		return WorkflowDeployment{}, err
	}
	sourceMeta = ensureSourceMetadata(sourceMeta, sourceContract)
	status := WorkflowDeploymentStatusActive
	var snapshot WorkflowSnapshot
	if currentErr == nil && current.SnapshotID == sourceMeta.SourceGraphHash {
		snapshot = current
		status = WorkflowDeploymentStatusUnchanged
	} else if existing, err := s.repo.WorkflowSnapshot(ctx, sourceMeta.SourceGraphHash); err == nil {
		snapshot = existing
	} else if !errors.Is(err, ErrNotFound) {
		_ = s.MarkWorkflowDeploymentError(ctx, err)
		return WorkflowDeployment{}, err
	} else {
		latestRevision, err := s.repo.LatestSnapshotRevision(ctx, sourceMeta.SourceGraphHash)
		if err != nil {
			_ = s.MarkWorkflowDeploymentError(ctx, err)
			return WorkflowDeployment{}, err
		}
		snapshot, err = buildSnapshot(definition, sourceContract, sourceMeta, latestRevision+1, WorkflowSnapshotLifecycleActive)
		if err != nil {
			_ = s.MarkWorkflowDeploymentError(ctx, err)
			return WorkflowDeployment{}, err
		}
	}
	deployment := WorkflowDeployment{
		DeploymentID: uuid.NewString(),
		Status:       status,
		SnapshotID:   snapshot.SnapshotID,
		Source:       input.Source,
		CI:           input.CI,
		Actor:        input.Actor,
		Snapshot:     snapshot,
		CreatedAt:    time.Now().UTC(),
	}
	if deployment.Source.CommitHash == "" {
		deployment.Source.CommitHash = snapshot.CommitHash
	}
	deployment.Source.ShortCommitHash = snapshot.ShortCommitHash
	deployment.Source.Content = ""
	runtimeStatus := RuntimeStatus{ObservedAt: time.Now().UTC(), Healthy: true, SnapshotID: snapshot.SnapshotID, CommitHash: snapshot.CommitHash, ShortCommitHash: snapshot.ShortCommitHash, SourceRef: snapshot.SourceRef, SourceGraphHash: snapshot.SourceGraphHash}
	if err := s.repo.PublishDeployment(ctx, snapshot, runtimeStatus, deployment); err != nil {
		return WorkflowDeployment{}, err
	}
	return deployment, nil
}

func buildSnapshot(definition WorkflowDefinition, sourceContract string, source SourceMetadata, revision int, lifecycle WorkflowSnapshotLifecycle) (WorkflowSnapshot, error) {
	source = ensureSourceMetadata(source, sourceContract)
	now := time.Now().UTC()
	return WorkflowSnapshot{
		SnapshotID:            source.SourceGraphHash,
		CommitHash:            source.CommitHash,
		ShortCommitHash:       source.ShortCommitHash,
		SourceRef:             source.SourceRef,
		SourceGraphHash:       source.SourceGraphHash,
		SourceGraph:           source.SourceGraph,
		Revision:              revision,
		Lifecycle:             lifecycle,
		Definition:            definition,
		SourceContract:        sourceContract,
		PublishedAt:           now,
		LastContractUpdatedAt: now,
	}, nil
}

func ensureSourceMetadata(source SourceMetadata, sourceContract string) SourceMetadata {
	if source.CommitHash != "" && source.ShortCommitHash != "" && source.SourceGraphHash != "" {
		return source
	}
	return SourceMetadataForContent([]byte(sourceContract))
}

func serviceCallID(requestID, executionID, blockID string) string {
	return requestID + ":" + executionID + ":" + blockID
}

func (s *Service) lock(requestID string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locks[requestID] == nil {
		s.locks[requestID] = &sync.Mutex{}
	}
	return s.locks[requestID]
}

func ptr[T any](value T) *T {
	return &value
}

func filterActiveExecutions(items []ExecutionState) []ExecutionState {
	filtered := make([]ExecutionState, 0, len(items))
	for _, item := range items {
		if item.Status != ExecutionStatusCompleted && item.Status != ExecutionStatusCancelled && item.Status != ExecutionStatusKilled {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func activateExecution(request *Request, index int, blockID, executionID string, now time.Time) {
	request.ActiveExecutions[index].ExecutionID = executionID
	request.ActiveExecutions[index].BlockID = blockID
	request.ActiveExecutions[index].Status = ExecutionStatusActive
	request.ActiveExecutions[index].WaitingTopic = ""
	request.ActiveExecutions[index].WakeUpAt = nil
	request.ActiveExecutions[index].TaskID = ""
	request.ActiveExecutions[index].TaskTopic = ""
	request.ActiveExecutions[index].ArrivalID = ""
	request.ActiveExecutions[index].DelayedTarget = ""
	request.ActiveExecutions[index].DelayedEdgeID = ""
	request.ActiveExecutions[index].RaceGroupID = ""
	request.ActiveExecutions[index].RaceTarget = ""
	request.ActiveExecutions[index].RaceEdgeID = ""
	request.ActiveExecutions[index].Attempts = 0
	request.ActiveExecutions[index].UpdatedAt = now
	request.Blocks[blockID] = BlockState{BlockID: blockID, Status: BlockRuntimeStatusActive, ExecutionID: executionID, ActivatedAt: ptr(now)}
}

func cancelLiveBlockStates(blocks map[string]BlockState, now time.Time) {
	for blockID, block := range blocks {
		if block.Status != BlockRuntimeStatusActive && block.Status != BlockRuntimeStatusWaiting {
			continue
		}
		block.Status = BlockRuntimeStatusCancelled
		block.CompletedAt = ptr(now)
		block.WakeUpAt = nil
		block.WaitingTopic = ""
		blocks[blockID] = block
	}
}

func (s *Service) workflowForRequest(ctx context.Context, request Request) (WorkflowSnapshot, error) {
	if request.WorkflowSnapshotID != "" {
		snapshot, err := s.repo.WorkflowSnapshot(ctx, request.WorkflowSnapshotID)
		if err == nil || !errors.Is(err, ErrNotFound) {
			return snapshot, err
		}
	}
	return s.repo.WorkflowSnapshotByCommitHash(ctx, request.WorkflowCommitHash)
}

func kebab(name string) string {
	var out strings.Builder
	previousDash := false
	for i, r := range name {
		if r == '_' || r == '-' || r == '.' || r == '/' {
			if out.Len() > 0 && !previousDash {
				out.WriteByte('-')
				previousDash = true
			}
			continue
		}
		if i > 0 && unicode.IsUpper(r) && !previousDash && out.Len() > 0 {
			out.WriteByte('-')
		}
		out.WriteRune(unicode.ToLower(r))
		previousDash = false
	}
	return strings.Trim(out.String(), "-")
}

func issue(kind, path, value, message, fix string) ValidationIssue {
	return ValidationIssue{Type: kind, Path: path, Value: value, Message: message, Fix: fix}
}
