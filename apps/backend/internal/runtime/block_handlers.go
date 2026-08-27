package runtime

import (
	"errors"
	"fmt"
	"maps"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/google/uuid"
)

func (step advanceStep) handleExecution(idx int, execution ExecutionState, block BlockSpec) {
	switch block.Kind {
	case BlockKindStart:
		step.handleLinearBlock(idx, execution, block)
	case BlockKindDefault:
		step.handleSetBlock(idx, execution, block)
	case BlockKindTask:
		step.handleTaskBlock(idx, execution, block)
	case BlockKindJoin:
		step.handleJoinBlock(idx, execution, block)
	case BlockKindService:
		step.handleServiceBlock(idx, execution, block)
	case BlockKindExclusiveGateway, BlockKindLoopGateway, BlockKindChoose:
		step.handleGatewayBlock(idx, execution, block)
	case BlockKindParallelGateway, BlockKindFork:
		step.handleParallelGatewayBlock(idx, execution, block)
	case BlockKindInclusiveGateway:
		step.handleInclusiveGatewayBlock(idx, execution, block)
	case BlockKindRace:
		step.handleRaceBlock(idx, execution, block)
	case BlockKindReceive:
		step.handleReceiveBlock(idx, execution, block)
	case BlockKindTimer:
		step.handleTimerBlock(idx, execution, block)
	case BlockKindFinish:
		step.handleFinishBlock(execution, block)
	case BlockKindKill:
		step.handleKillBlock(idx, execution, block)
	case BlockKindEnd:
		step.handleEndBlock(execution, block)
	default:
		step.handleUnsupportedBlock(idx, execution, block)
	}
}

func (step advanceStep) handleSetBlock(idx int, execution ExecutionState, block BlockSpec) {
	for _, item := range block.Set {
		value := item.Value
		if item.SourcePath != "" {
			source, ok := workflow.Get(step.request.Context, item.SourcePath)
			if !ok {
				reason := fmt.Sprintf("context path %q does not exist", item.SourcePath)
				step.markIncident(idx, execution, block, reason, "set source path is missing", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(reason)))
				return
			}
			value = source
		}
		if err := Set(step.request.Context, item.Path, value); err != nil {
			step.markIncident(idx, execution, block, err.Error(), "set assignment failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
			return
		}
	}
	step.handleLinearBlock(idx, execution, block)
}

func (step advanceStep) handleEndBlock(execution ExecutionState, block BlockSpec) {
	step.completeBlock(block.ID)
	for executionIndex := range step.request.ActiveExecutions {
		if step.request.ActiveExecutions[executionIndex].ExecutionID == execution.ExecutionID {
			step.request.ActiveExecutions[executionIndex].Status = ExecutionStatusCompleted
		} else {
			step.request.ActiveExecutions[executionIndex].Status = ExecutionStatusCancelled
			step.addEvent(step.request.ActiveExecutions[executionIndex].ExecutionID, workflow.EventTypeExecutionCancelledByFinish, "execution cancelled because request reached end", workflow.NewEventPayload(workflow.PayloadFinishBlockID(block.ID)))
		}
		step.request.ActiveExecutions[executionIndex].UpdatedAt = step.now
	}
	switch block.EndStatus {
	case "failure":
		step.request.Status = RequestStatusFailed
	case "cancel":
		step.request.Status = RequestStatusCancelled
	default:
		step.request.Status = RequestStatusCompleted
	}
	step.addEvent(execution.ExecutionID, workflow.EventTypeRequestCompleted, "request reached end block", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
}

func (step advanceStep) handleTaskBlock(idx int, execution ExecutionState, block BlockSpec) {
	if block.Task == "" {
		step.handleLinearBlock(idx, execution, block)
		return
	}
	if execution.Status == ExecutionStatusWaiting && execution.WakeUpAt != nil && !step.now.Before(*execution.WakeUpAt) {
		step.markIncident(idx, execution, block, "task timed out", "task timed out", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTaskID(execution.TaskID)))
		return
	}
	switch block.Mode {
	case "", "manual":
		taskID := execution.TaskID
		if taskID == "" {
			taskID = uuid.NewString()
		}
		topic := block.Task
		if topic == "" {
			topic = block.Title
		}
		topic = kebab(topic)
		current := step.request.Blocks[block.ID]
		current.Status = BlockRuntimeStatusWaiting
		current.TaskID = taskID
		current.TaskTopic = topic
		if block.Duration != "" {
			duration, err := resolveDuration(block.Duration, step.request.Context)
			if err != nil {
				step.markIncident(idx, execution, block, err.Error(), "task timeout is invalid", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
				return
			}
			wakeUpAt := step.now.Add(duration)
			current.WakeUpAt = &wakeUpAt
			step.request.ActiveExecutions[idx].WakeUpAt = &wakeUpAt
		}
		step.request.Blocks[block.ID] = current
		step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
		step.request.ActiveExecutions[idx].TaskID = taskID
		step.request.ActiveExecutions[idx].TaskTopic = topic
		step.request.ActiveExecutions[idx].WaitingTopic = "task:" + topic
		step.request.ActiveExecutions[idx].UpdatedAt = step.now
		step.addEvent(execution.ExecutionID, workflow.EventTypeTaskCreated, "task created and waiting for completion", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTopic(topic), workflow.PayloadTaskID(taskID)))
	default:
		step.handleLinearBlock(idx, execution, block)
	}
}

func (step advanceStep) handleLinearBlock(idx int, execution ExecutionState, block BlockSpec) {
	step.completeAndActivateFirstOutgoing(idx, execution, block, workflow.EventTypeStepCompleted, fmt.Sprintf("block %s completed", block.ID), func(next FlowEdgeSpec) map[string]any {
		return workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadEdgeID(next.ID), workflow.PayloadTo(next.To))
	})
}

func (step advanceStep) handleServiceBlock(idx int, execution ExecutionState, block BlockSpec) {
	if execution.Attempts == 0 || execution.WakeUpAt != nil {
		step.request.ActiveExecutions[idx].Attempts++
		step.addEvent(execution.ExecutionID, workflow.EventTypeServiceTopicDispatch, "service job created", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTopic(block.Topic)))
	}
	step.request.ActiveExecutions[idx].WakeUpAt = nil
	job, err := step.serviceJob(execution, block)
	if err != nil {
		step.markIncident(idx, execution, block, err.Error(), "service job persistence failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
		return
	}
	if job.Status == ServiceCallStatusAvailable || job.Status == workflow.ServiceCallStatusLeased {
		step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
		step.request.ActiveExecutions[idx].UpdatedAt = step.now
		current := step.request.Blocks[block.ID]
		current.Status = BlockRuntimeStatusWaiting
		step.request.Blocks[block.ID] = current
		return
	}
	if job.Status == ServiceCallStatusFailed {
		execErr := errors.New(job.Error)
		var invalidMutation invalidMutationError
		if errors.As(execErr, &invalidMutation) {
			step.markIncident(idx, execution, block, execErr.Error(), "service mutations failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
			return
		}
		step.routeServiceFailure(idx, execution, block, execErr)
		return
	}
	mutations := job.Response
	if err := validateServiceMutations(mutations); err != nil {
		step.markIncident(idx, execution, block, err.Error(), "service mutations failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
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
		return workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTopic(block.Topic))
	})
}

func (step advanceStep) serviceJob(execution ExecutionState, block BlockSpec) (ServiceCallResult, error) {
	idempotencyKey := serviceCallID(step.request.RequestID, execution.ExecutionID, block.ID)
	reserved, _, err := step.service.repo.ReserveServiceCall(step.ctx, ServiceCallResult{
		IdempotencyKey: idempotencyKey,
		RequestID:      step.request.RequestID,
		ExecutionID:    execution.ExecutionID,
		BlockID:        block.ID,
		Topic:          block.Topic,
		Input:          maps.Clone(step.request.Context),
		Status:         ServiceCallStatusAvailable,
		Response:       map[string]any{},
		AvailableAt:    step.now,
		CreatedAt:      step.now,
		UpdatedAt:      step.now,
	})
	if err != nil {
		return ServiceCallResult{}, err
	}
	return reserved, nil
}

func (step advanceStep) handleGatewayBlock(idx int, execution ExecutionState, block BlockSpec) {
	step.completeBlock(block.ID)
	next, err := selectConditionalOutgoing(block, step.request.Context)
	if err != nil {
		step.markIncident(idx, execution, block, err.Error(), "gateway condition failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
		return
	}
	if next.LoopRole == workflow.LoopRoleRepeat && next.Duration != "" {
		step.scheduleDelayedRoute(idx, execution, block, next)
		return
	}
	step.activateNextBlockFromEdge(idx, next.To, execution.ExecutionID, next.ID, next.ArrivalID)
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
			ArrivalID:         next.ArrivalID,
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

func (step advanceStep) handleJoinBlock(idx int, execution ExecutionState, block BlockSpec) {
	arrivalID := execution.ArrivalID
	if arrivalID == "" {
		arrivalID = execution.BlockID
	}
	groupID := execution.ParentExecutionID
	if groupID == "" {
		groupID = execution.ExecutionID
	}
	arrived := step.joinArrivals(block.ID, groupID)
	arrived[arrivalID] = true
	step.setJoinArrivals(block.ID, groupID, arrived)

	if !step.joinReady(block, arrived) {
		current := step.request.Blocks[block.ID]
		current.Status = BlockRuntimeStatusWaiting
		current.ExecutionID = execution.ExecutionID
		step.request.Blocks[block.ID] = current
		step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
		step.request.ActiveExecutions[idx].UpdatedAt = step.now
		step.addEvent(execution.ExecutionID, workflow.EventTypeJoinWaiting, "join is waiting for more arrivals", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadArrivalID(arrivalID)))
		return
	}

	step.completeBlock(block.ID)
	for executionIndex := range step.request.ActiveExecutions {
		other := step.request.ActiveExecutions[executionIndex]
		if executionIndex == idx || other.BlockID != block.ID {
			continue
		}
		otherGroup := other.ParentExecutionID
		if otherGroup == "" {
			otherGroup = other.ExecutionID
		}
		if otherGroup == groupID {
			step.request.ActiveExecutions[executionIndex].Status = ExecutionStatusCompleted
			step.request.ActiveExecutions[executionIndex].UpdatedAt = step.now
		}
	}
	step.completeAndActivateFirstOutgoingFromCompletedBlock(idx, execution, block, workflow.EventTypeJoinCompleted, "join completed", func(next FlowEdgeSpec) map[string]any {
		return workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadEdgeID(next.ID), workflow.PayloadTo(next.To))
	})
}

func (step advanceStep) handleRaceBlock(idx int, execution ExecutionState, block BlockSpec) {
	if execution.Status == ExecutionStatusWaiting {
		step.completeRaceCase(idx, execution, block)
		return
	}
	if len(block.Outgoing) < 2 {
		step.markIncident(idx, execution, block, "race requires at least two cases", "race has invalid case count", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
		return
	}
	step.completeBlock(block.ID)
	step.request.ActiveExecutions[idx].Status = ExecutionStatusCompleted
	step.request.ActiveExecutions[idx].UpdatedAt = step.now
	groupID := execution.ExecutionID
	for _, next := range block.Outgoing {
		childExecutionID := uuid.NewString()
		child := ExecutionState{
			ExecutionID:       childExecutionID,
			ParentExecutionID: groupID,
			BlockID:           block.ID,
			Status:            ExecutionStatusWaiting,
			WaitingTopic:      next.WaitTopic,
			RaceGroupID:       groupID,
			RaceTarget:        next.To,
			RaceEdgeID:        next.ID,
			ArrivalID:         next.ArrivalID,
			StartedAt:         step.now,
			UpdatedAt:         step.now,
		}
		if next.Duration != "" {
			duration, err := resolveDuration(next.Duration, step.request.Context)
			if err != nil {
				step.markIncident(idx, execution, block, err.Error(), "race timer duration is invalid", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
				return
			}
			wakeUpAt := step.now.Add(duration)
			child.WakeUpAt = &wakeUpAt
		}
		step.request.ActiveExecutions = append(step.request.ActiveExecutions, child)
	}
	current := step.request.Blocks[block.ID]
	current.Status = BlockRuntimeStatusWaiting
	current.ExecutionID = groupID
	step.request.Blocks[block.ID] = current
	step.addEvent(execution.ExecutionID, workflow.EventTypeRaceStarted, "race cases are waiting", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
}

func (step advanceStep) completeRaceCase(idx int, execution ExecutionState, block BlockSpec) {
	step.completeBlock(block.ID)
	groupID := execution.RaceGroupID
	if groupID == "" {
		groupID = execution.ParentExecutionID
	}
	for executionIndex := range step.request.ActiveExecutions {
		if executionIndex == idx {
			continue
		}
		other := step.request.ActiveExecutions[executionIndex]
		if other.BlockID == block.ID && other.RaceGroupID == groupID {
			step.request.ActiveExecutions[executionIndex].Status = ExecutionStatusCancelled
			step.request.ActiveExecutions[executionIndex].UpdatedAt = step.now
			step.addEvent(other.ExecutionID, workflow.EventTypeRaceCancelled, "race case cancelled after another case won", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
		}
	}
	target := execution.RaceTarget
	if target == "" {
		step.markIncident(idx, execution, block, "race case has no target", "race case is invalid", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
		return
	}
	step.activateNextBlockFromEdge(idx, target, execution.ExecutionID, execution.RaceEdgeID, execution.ArrivalID)
	step.addEvent(execution.ExecutionID, workflow.EventTypeRaceWon, "race case won", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTo(target), workflow.PayloadEdgeID(execution.RaceEdgeID)))
	step.addActivatedEvent(execution.ExecutionID, target, execution.RaceEdgeID)
}

func (step advanceStep) handleReceiveBlock(idx int, execution ExecutionState, block BlockSpec) {
	if execution.Status == ExecutionStatusWaiting && execution.WakeUpAt != nil && !step.now.Before(*execution.WakeUpAt) {
		current := step.completeBlock(block.ID)
		current.WakeUpAt = nil
		current.WaitingTopic = ""
		step.request.Blocks[block.ID] = current
		step.completeAndActivateFirstOutgoingFromCompletedBlock(idx, execution, block, workflow.EventTypeTimerFired, "receive timeout fired", func(FlowEdgeSpec) map[string]any {
			return workflow.NewEventPayload(workflow.PayloadBlockID(block.ID))
		})
		return
	}
	current := step.request.Blocks[block.ID]
	current.Status = BlockRuntimeStatusWaiting
	current.WaitingTopic = block.Topic
	if block.Duration != "" {
		duration, err := resolveDuration(block.Duration, step.request.Context)
		if err != nil {
			step.markIncident(idx, execution, block, err.Error(), "receive timeout is invalid", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
			return
		}
		wakeUpAt := step.now.Add(duration)
		current.WakeUpAt = &wakeUpAt
		step.request.ActiveExecutions[idx].WakeUpAt = &wakeUpAt
	}
	step.request.Blocks[block.ID] = current
	step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
	step.request.ActiveExecutions[idx].WaitingTopic = block.Topic
	step.request.ActiveExecutions[idx].UpdatedAt = step.now
	step.addEvent(execution.ExecutionID, workflow.EventTypeStepWaiting, "execution is waiting on receive topic", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTopic(block.Topic)))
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
	duration, err := resolveDuration(block.Duration, step.request.Context)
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
	step.activateNextBlockFromEdge(idx, blockID, executionID, "", "")
}

func (step advanceStep) activateNextBlockFromEdge(idx int, blockID, executionID, edgeID, arrivalID string) {
	activateExecution(step.request, idx, blockID, executionID, step.now)
	step.request.ActiveExecutions[idx].ArrivalID = arrivalID
	step.request.ActiveExecutions[idx].DelayedTarget = ""
	step.request.ActiveExecutions[idx].DelayedEdgeID = ""
	step.request.ActiveExecutions[idx].RaceGroupID = ""
	step.request.ActiveExecutions[idx].RaceTarget = ""
	step.request.ActiveExecutions[idx].RaceEdgeID = ""
	if block := step.request.Blocks[blockID]; block.BlockID != "" {
		block.ExecutionID = executionID
		step.request.Blocks[blockID] = block
	}
}

func (step advanceStep) scheduleDelayedRoute(idx int, execution ExecutionState, block BlockSpec, next FlowEdgeSpec) {
	duration, err := resolveDuration(next.Duration, step.request.Context)
	if err != nil {
		step.markIncident(idx, execution, block, err.Error(), "repeat delay is invalid", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
		return
	}
	wakeUpAt := step.now.Add(duration)
	step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
	step.request.ActiveExecutions[idx].WakeUpAt = &wakeUpAt
	step.request.ActiveExecutions[idx].DelayedTarget = next.To
	step.request.ActiveExecutions[idx].DelayedEdgeID = next.ID
	step.request.ActiveExecutions[idx].ArrivalID = next.ArrivalID
	step.request.ActiveExecutions[idx].UpdatedAt = step.now
	current := step.request.Blocks[block.ID]
	current.Status = BlockRuntimeStatusWaiting
	current.WakeUpAt = &wakeUpAt
	step.request.Blocks[block.ID] = current
	step.addEvent(execution.ExecutionID, workflow.EventTypeTimerScheduled, "repeat route delay scheduled", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadWakeUpAt(wakeUpAt), workflow.PayloadEdgeID(next.ID), workflow.PayloadTo(next.To)))
}
