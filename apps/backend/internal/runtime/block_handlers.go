package runtime

import (
	"errors"
	"fmt"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/google/uuid"
)

func (step advanceStep) handleExecution(idx int, execution ExecutionState, block BlockSpec) {
	switch block.Kind {
	case BlockKindStart, BlockKindTask:
		step.handleLinearBlock(idx, execution, block)
	case BlockKindService:
		step.handleServiceBlock(idx, execution, block)
	case BlockKindExclusiveGateway, BlockKindLoopGateway:
		step.handleGatewayBlock(idx, execution, block)
	case BlockKindParallelGateway:
		step.handleParallelGatewayBlock(idx, execution, block)
	case BlockKindInclusiveGateway:
		step.handleInclusiveGatewayBlock(idx, execution, block)
	case BlockKindReceive:
		step.handleReceiveBlock(idx, execution, block)
	case BlockKindTimer:
		step.handleTimerBlock(idx, execution, block)
	case BlockKindFinish:
		step.handleFinishBlock(execution, block)
	case BlockKindKill:
		step.handleKillBlock(idx, execution, block)
	default:
		step.handleUnsupportedBlock(idx, execution, block)
	}
}

func (step advanceStep) handleLinearBlock(idx int, execution ExecutionState, block BlockSpec) {
	step.completeAndActivateFirstOutgoing(idx, execution, block, workflow.EventTypeStepCompleted, fmt.Sprintf("block %s completed", block.ID), func(next FlowEdgeSpec) map[string]any {
		return workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadEdgeID(next.ID), workflow.PayloadTo(next.To))
	})
}

func (step advanceStep) handleServiceBlock(idx int, execution ExecutionState, block BlockSpec) {
	step.addEvent(execution.ExecutionID, workflow.EventTypeServiceTopicDispatch, "service topic dispatched", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTopic(block.Topic), workflow.PayloadBackend(block.Backend)))
	step.request.ActiveExecutions[idx].Status = ExecutionStatusActive
	step.request.ActiveExecutions[idx].WakeUpAt = nil
	step.request.ActiveExecutions[idx].Attempts++
	mutations, execErr := step.executeService(execution, block)
	if execErr != nil {
		var invalidMutation invalidMutationError
		if errors.As(execErr, &invalidMutation) {
			step.markIncident(idx, execution, block, execErr.Error(), "service mutations failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
			return
		}
		step.routeServiceFailure(idx, execution, block, execErr)
		return
	}
	for path, value := range mutations {
		if err := Set(step.request.Context, path, value); err != nil {
			step.markIncident(idx, execution, block, err.Error(), "service mutations failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
			return
		}
	}
	current := step.completeBlock(block.ID)
	current.WakeUpAt = nil
	current.LastError = ""
	step.request.Blocks[block.ID] = current
	step.completeAndActivateFirstOutgoingFromCompletedBlock(idx, execution, block, workflow.EventTypeServiceTopicResult, "service topic completed", func(FlowEdgeSpec) map[string]any {
		return workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTopic(block.Topic), workflow.PayloadBackend(block.Backend))
	})
}

func (step advanceStep) executeService(execution ExecutionState, block BlockSpec) (map[string]any, error) {
	idempotencyKey := serviceCallID(step.request.RequestID, execution.ExecutionID, block.ID)
	reserved, _, err := step.service.repo.ReserveServiceCall(step.ctx, ServiceCallResult{
		IdempotencyKey: idempotencyKey,
		RequestID:      step.request.RequestID,
		ExecutionID:    execution.ExecutionID,
		BlockID:        block.ID,
		Status:         ServiceCallStatusInFlight,
		Response:       map[string]any{},
		CreatedAt:      step.now,
		UpdatedAt:      step.now,
	})
	if err != nil {
		return nil, err
	}
	if reserved.Status == ServiceCallStatusCompleted {
		if err := validateServiceMutations(reserved.Response); err != nil {
			return nil, err
		}
		return reserved.Response, nil
	}
	mutations, execErr := step.service.executor.Execute(step.ctx, step.version, *step.request, execution, block)
	result := ServiceCallResult{
		IdempotencyKey: idempotencyKey,
		RequestID:      step.request.RequestID,
		ExecutionID:    execution.ExecutionID,
		BlockID:        block.ID,
		Status:         ServiceCallStatusCompleted,
		Response:       mutations,
		CreatedAt:      reserved.CreatedAt,
		UpdatedAt:      step.now,
	}
	if execErr == nil {
		execErr = validateServiceMutations(mutations)
	}
	if execErr != nil {
		result.Status = ServiceCallStatusFailed
		result.Error = execErr.Error()
		result.Response = nil
	}
	if err := step.service.repo.CompleteServiceCall(step.ctx, result); err != nil {
		return nil, err
	}
	return mutations, execErr
}

func (step advanceStep) handleGatewayBlock(idx int, execution ExecutionState, block BlockSpec) {
	step.completeBlock(block.ID)
	next, err := selectConditionalOutgoing(block, step.request.Context)
	if err != nil {
		step.markIncident(idx, execution, block, err.Error(), "gateway condition failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
		return
	}
	step.activateNextBlock(idx, next.To, execution.ExecutionID)
	eventType := workflow.EventTypeGatewayRouted
	fields := []workflow.EventPayloadField{workflow.PayloadBlockID(block.ID), workflow.PayloadEdgeID(next.ID), workflow.PayloadTo(next.To)}
	if block.Kind == BlockKindLoopGateway {
		eventType = workflow.EventTypeLoopRouted
		fields = append(fields, workflow.PayloadLoopRole(next.LoopRole))
	}
	step.addEvent(execution.ExecutionID, eventType, fmt.Sprintf("%s %s selected %s", block.Kind, block.ID, next.To), workflow.NewEventPayload(fields...))
	step.addActivatedEvent(execution.ExecutionID, next.To, next.ID)
}

func (step advanceStep) handleParallelGatewayBlock(idx int, execution ExecutionState, block BlockSpec) {
	step.completeBlock(block.ID)
	step.fanOutGateway(idx, execution, block, block.Outgoing, workflow.EventTypeParallelRouted)
}

func (step advanceStep) handleInclusiveGatewayBlock(idx int, execution ExecutionState, block BlockSpec) {
	selected, err := selectInclusiveOutgoing(block, step.request.Context)
	if err != nil {
		step.markIncident(idx, execution, block, err.Error(), "inclusive gateway condition failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
		return
	}
	step.completeBlock(block.ID)
	step.fanOutGateway(idx, execution, block, selected, workflow.EventTypeInclusiveRouted)
}

func (step advanceStep) fanOutGateway(idx int, execution ExecutionState, block BlockSpec, outgoing []FlowEdgeSpec, eventType workflow.EventType) {
	if len(outgoing) == 0 {
		step.markIncident(idx, execution, block, "gateway has no outgoing edge", "", nil)
		return
	}
	step.request.ActiveExecutions[idx].Status = ExecutionStatusCompleted
	step.request.ActiveExecutions[idx].UpdatedAt = step.now

	edgeIDs := make([]string, 0, len(outgoing))
	targets := make([]string, 0, len(outgoing))
	for _, next := range outgoing {
		childExecutionID := uuid.NewString()
		step.request.ActiveExecutions = append(step.request.ActiveExecutions, ExecutionState{
			ExecutionID:       childExecutionID,
			ParentExecutionID: execution.ExecutionID,
			BlockID:           next.To,
			Status:            ExecutionStatusActive,
			StartedAt:         step.now,
			UpdatedAt:         step.now,
		})
		step.request.Blocks[next.To] = BlockState{BlockID: next.To, Status: BlockRuntimeStatusActive, ExecutionID: childExecutionID, ActivatedAt: ptr(step.now)}
		edgeIDs = append(edgeIDs, next.ID)
		targets = append(targets, next.To)
		step.addActivatedEvent(childExecutionID, next.To, next.ID)
	}

	step.addEvent(execution.ExecutionID, eventType, fmt.Sprintf("%s %s activated %d branch(es)", block.Kind, block.ID, len(outgoing)), workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadEdgeIDs(edgeIDs), workflow.PayloadTargets(targets)))
}

func (step advanceStep) handleReceiveBlock(idx int, execution ExecutionState, block BlockSpec) {
	current := step.request.Blocks[block.ID]
	current.Status = BlockRuntimeStatusWaiting
	current.WaitingTopic = block.Topic
	step.request.Blocks[block.ID] = current
	step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
	step.request.ActiveExecutions[idx].WaitingTopic = block.Topic
	step.request.ActiveExecutions[idx].UpdatedAt = step.now
	step.addEvent(execution.ExecutionID, workflow.EventTypeStepWaiting, "execution is waiting on receive topic", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTopic(block.Topic), workflow.PayloadBackend(block.Backend)))
}

func (step advanceStep) handleTimerBlock(idx int, execution ExecutionState, block BlockSpec) {
	if execution.Status == ExecutionStatusWaiting {
		current := step.completeBlock(block.ID)
		current.WakeUpAt = nil
		step.request.Blocks[block.ID] = current
		step.completeAndActivateFirstOutgoingFromCompletedBlock(idx, execution, block, workflow.EventTypeTimerFired, "timer fired", func(FlowEdgeSpec) map[string]any {
			return workflow.NewEventPayload(workflow.PayloadBlockID(block.ID))
		})
		return
	}
	duration, err := time.ParseDuration(block.Duration)
	if err != nil {
		current := step.request.Blocks[block.ID]
		current.LastError = err.Error()
		step.request.Blocks[block.ID] = current
		step.markIncident(idx, execution, block, err.Error(), "timer duration is invalid", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
		return
	}
	wakeUpAt := step.now.Add(duration)
	current := step.request.Blocks[block.ID]
	current.Status = BlockRuntimeStatusWaiting
	current.WakeUpAt = &wakeUpAt
	step.request.Blocks[block.ID] = current
	step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
	step.request.ActiveExecutions[idx].WakeUpAt = &wakeUpAt
	step.request.ActiveExecutions[idx].UpdatedAt = step.now
	step.addEvent(execution.ExecutionID, workflow.EventTypeTimerScheduled, "timer scheduled", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadWakeUpAt(wakeUpAt)))
}

func (step advanceStep) handleFinishBlock(execution ExecutionState, block BlockSpec) {
	step.completeBlock(block.ID)
	for executionIndex := range step.request.ActiveExecutions {
		if step.request.ActiveExecutions[executionIndex].ExecutionID == execution.ExecutionID {
			step.request.ActiveExecutions[executionIndex].Status = ExecutionStatusCompleted
		} else {
			step.request.ActiveExecutions[executionIndex].Status = ExecutionStatusCancelled
			step.addEvent(step.request.ActiveExecutions[executionIndex].ExecutionID, workflow.EventTypeExecutionCancelledByFinish, "execution cancelled because request reached finish", workflow.NewEventPayload(workflow.PayloadFinishBlockID(block.ID)))
		}
		step.request.ActiveExecutions[executionIndex].UpdatedAt = step.now
	}
	step.request.Status = RequestStatusCompleted
	step.addEvent(execution.ExecutionID, workflow.EventTypeRequestCompleted, "request reached finish block", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
}

func (step advanceStep) handleKillBlock(idx int, execution ExecutionState, block BlockSpec) {
	step.completeBlock(block.ID)
	step.request.ActiveExecutions[idx].Status = ExecutionStatusKilled
	step.request.ActiveExecutions[idx].UpdatedAt = step.now
	step.addEvent(execution.ExecutionID, workflow.EventTypeTokenKilled, "execution token reached kill block", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
}

func (step advanceStep) handleUnsupportedBlock(idx int, execution ExecutionState, block BlockSpec) {
	reason := fmt.Sprintf("block kind %s has no runtime implementation", block.Kind)
	current := step.request.Blocks[block.ID]
	current.LastError = reason
	step.request.Blocks[block.ID] = current
	step.markIncident(idx, execution, block, reason, "block kind is not executable", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadKind(string(block.Kind))))
}

func (step advanceStep) completeBlock(blockID string) BlockState {
	current := step.request.Blocks[blockID]
	current.Status = BlockRuntimeStatusCompleted
	current.CompletedAt = ptr(step.now)
	step.request.Blocks[blockID] = current
	return current
}

func (step advanceStep) activateNextBlock(idx int, blockID, executionID string) {
	activateExecution(step.request, idx, blockID, executionID, step.now)
}
