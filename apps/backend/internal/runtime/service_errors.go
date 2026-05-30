package runtime

import (
	"errors"
	"fmt"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func (step advanceStep) routeServiceFailure(idx int, execution ExecutionState, block BlockSpec, execErr error) {
	current := step.request.Blocks[block.ID]
	failMessage, isFail := failReason(execErr)
	if errors.Is(execErr, workflow.ErrBackendNotConfigured) {
		current.LastError = execErr.Error()
		step.request.Blocks[block.ID] = current
		step.markIncident(idx, execution, block, execErr.Error(), "service backend is not configured", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTopic(block.Topic), workflow.PayloadBackend(block.Backend), workflow.PayloadError(execErr.Error())))
		return
	}
	if declared, ok := MatchBlockError(block, execErr.Error()); ok {
		errorName := declared.Name
		current.LastError = block.Title + "." + errorName
		step.request.Blocks[block.ID] = current
		if target := ErrorRouteTarget(block, errorName); target != "" {
			step.completeBlock(block.ID)
			step.activateNextBlock(idx, target, execution.ExecutionID)
			step.addEvent(execution.ExecutionID, workflow.EventTypeServiceTopicErrorRouted, "declared service error routed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTopic(block.Topic), workflow.PayloadBackend(block.Backend), workflow.PayloadError(errorName), workflow.PayloadTo(target)))
			step.addEvent(execution.ExecutionID, workflow.EventTypeStepActivated, fmt.Sprintf("block %s activated", target), workflow.NewEventPayload(workflow.PayloadBlockID(target)))
			return
		}
		if block.FailTarget != "" {
			step.completeBlock(block.ID)
			step.activateNextBlock(idx, block.FailTarget, execution.ExecutionID)
			step.addEvent(execution.ExecutionID, workflow.EventTypeServiceTopicFailed, "declared service error routed to on_fail target", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTopic(block.Topic), workflow.PayloadBackend(block.Backend), workflow.PayloadError(errorName), workflow.PayloadTo(block.FailTarget)))
			step.addEvent(execution.ExecutionID, workflow.EventTypeStepActivated, fmt.Sprintf("block %s activated", block.FailTarget), workflow.NewEventPayload(workflow.PayloadBlockID(block.FailTarget)))
			return
		}
		step.failRequest(idx, execution.ExecutionID, workflow.EventTypeRequestFailed, "declared service error failed request", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTopic(block.Topic), workflow.PayloadBackend(block.Backend), workflow.PayloadError(errorName)))
		return
	}
	if retryAt, ok := nextRetryAt(block, step.request.ActiveExecutions[idx].Attempts, step.now); ok {
		current.Status = BlockRuntimeStatusWaiting
		current.LastError = execErr.Error()
		current.WakeUpAt = &retryAt
		step.request.Blocks[block.ID] = current
		step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
		step.request.ActiveExecutions[idx].WakeUpAt = &retryAt
		step.request.ActiveExecutions[idx].UpdatedAt = step.now
		step.addEvent(execution.ExecutionID, workflow.EventTypeServiceTopicRetryScheduled, "service topic retry scheduled", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTopic(block.Topic), workflow.PayloadBackend(block.Backend), workflow.PayloadAttempt(step.request.ActiveExecutions[idx].Attempts), workflow.PayloadRetryAt(retryAt)))
		return
	}
	if isFail {
		current.LastError = failMessage
		step.request.Blocks[block.ID] = current
		if block.FailTarget != "" {
			step.completeBlock(block.ID)
			step.activateNextBlock(idx, block.FailTarget, execution.ExecutionID)
			step.addEvent(execution.ExecutionID, workflow.EventTypeServiceTopicFailed, "service topic failed and routed to on_fail target", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTopic(block.Topic), workflow.PayloadBackend(block.Backend), workflow.PayloadError(failMessage), workflow.PayloadTo(block.FailTarget)))
			step.addEvent(execution.ExecutionID, workflow.EventTypeStepActivated, fmt.Sprintf("block %s activated", block.FailTarget), workflow.NewEventPayload(workflow.PayloadBlockID(block.FailTarget)))
			return
		}
		step.failRequest(idx, execution.ExecutionID, workflow.EventTypeRequestFailed, "service topic failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTopic(block.Topic), workflow.PayloadBackend(block.Backend), workflow.PayloadError(failMessage)))
		return
	}
	current.LastError = execErr.Error()
	step.request.Blocks[block.ID] = current
	step.markIncident(idx, execution, block, execErr.Error(), "service topic execution failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(execErr.Error())))
}

func (step advanceStep) markIncident(idx int, execution ExecutionState, block BlockSpec, reason, eventMessage string, payload map[string]any) {
	step.request.ActiveExecutions[idx].Status = ExecutionStatusIncident
	step.request.ActiveExecutions[idx].UpdatedAt = step.now
	step.request.Status = RequestStatusIncidentRestartable
	step.request.Incident = &Incident{ExecutionID: execution.ExecutionID, BlockID: block.ID, Reason: reason, CreatedAt: step.now}
	if eventMessage != "" {
		step.addEvent(execution.ExecutionID, workflow.EventTypeIncidentCreated, eventMessage, payload)
	}
}

func (step advanceStep) markIncidentByID(executionID, blockID, reason, eventMessage string, payload map[string]any) {
	for idx := range step.request.ActiveExecutions {
		if step.request.ActiveExecutions[idx].ExecutionID == executionID {
			step.request.ActiveExecutions[idx].Status = ExecutionStatusIncident
			step.request.ActiveExecutions[idx].UpdatedAt = step.now
			break
		}
	}
	step.request.Status = RequestStatusIncidentRestartable
	step.request.Incident = &Incident{ExecutionID: executionID, BlockID: blockID, Reason: reason, CreatedAt: step.now}
	if eventMessage != "" {
		step.addEvent(executionID, workflow.EventTypeIncidentCreated, eventMessage, payload)
	}
}

func (step advanceStep) failRequest(idx int, executionID string, eventType workflow.EventType, message string, payload map[string]any) {
	step.request.ActiveExecutions[idx].Status = ExecutionStatusCompleted
	step.request.Status = RequestStatusFailed
	step.addEvent(executionID, eventType, message, payload)
}

func nextRetryAt(block BlockSpec, attempts int, now time.Time) (time.Time, bool) {
	if block.Retry == nil || block.Retry.MaxAttempts < 2 || attempts >= block.Retry.MaxAttempts {
		return time.Time{}, false
	}
	backoff := time.Duration(0)
	if block.Retry.Backoff != "" {
		parsed, err := time.ParseDuration(block.Retry.Backoff)
		if err == nil {
			backoff = parsed
		}
	}
	return now.Add(backoff), true
}
