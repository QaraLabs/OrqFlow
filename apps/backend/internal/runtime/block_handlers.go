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
		if step.version.Definition.Semantics == "bpmn" && block.Kind == BlockKindParallelGateway && step.isGatewayJoin(block) {
			if step.handleBPMNGatewayJoin(idx, execution, block, false) {
				break
			}
		}
		step.handleParallelGatewayBlock(idx, execution, block)
	case BlockKindInclusiveGateway:
		if step.version.Definition.Semantics == "bpmn" && step.isGatewayJoin(block) {
			step.handleBPMNInclusiveJoin(idx, execution, block)
		} else {
			step.handleInclusiveGatewayBlock(idx, execution, block)
		}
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
		step.handleEndBlock(idx, execution, block)
	case BlockKindSubprocess:
		step.handleSubprocessBlock(idx, execution, block)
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

func (step advanceStep) handleEndBlock(idx int, execution ExecutionState, block BlockSpec) {
	step.completeBlock(block.ID)
	if step.version.Definition.Semantics == "bpmn" && (block.EndStatus == "token" || block.EndStatus == "terminate") {
		step.request.ActiveExecutions[idx].Status = ExecutionStatusCompleted
		step.request.ActiveExecutions[idx].UpdatedAt = step.now
		step.request.ActiveExecutions[idx].ThrowKind = block.ThrowKind
		step.request.ActiveExecutions[idx].ThrowCode = block.ThrowCode
		if block.EndStatus == "terminate" {
			step.terminateScope(execution)
		}
		step.addEvent(execution.ExecutionID, workflow.EventTypeStepCompleted, "BPMN token reached end event", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
		return
	}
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
		if step.version.Definition.Semantics == "bpmn" && (len(block.InputMappings) > 0 || len(block.OutputMappings) > 0) {
			if err := applyHandlerInputs(step.request, execution.ExecutionID, block.InputMappings); err != nil {
				step.markIncident(idx, execution, block, err.Error(), "task input mapping failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
				return
			}
			if err := applyHandlerOutputs(step.request, execution.ExecutionID, block.OutputMappings, nil); err != nil {
				step.markIncident(idx, execution, block, err.Error(), "task output mapping failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
				return
			}
		}
		step.handleLinearBlock(idx, execution, block)
		return
	}
	if execution.Status == ExecutionStatusWaiting && execution.WakeUpAt != nil && !step.now.Before(*execution.WakeUpAt) {
		step.markIncident(idx, execution, block, "task timed out", "task timed out", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTaskID(execution.TaskID)))
		return
	}
	switch block.Mode {
	case "", "manual":
		if step.version.Definition.Semantics == "bpmn" && execution.ActivityVariables == nil {
			if err := applyHandlerInputs(step.request, execution.ExecutionID, block.InputMappings); err != nil {
				step.markIncident(idx, execution, block, err.Error(), "task input mapping failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
				return
			}
		}
		if err := initializeHumanTask(step.request, idx, block.HumanTask, step.now); err != nil {
			step.markIncident(idx, execution, block, err.Error(), "task metadata is invalid", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
			return
		}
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
	if step.version.Definition.Semantics == "bpmn" && execution.ActivityVariables == nil {
		if err := applyHandlerInputs(step.request, execution.ExecutionID, block.InputMappings); err != nil {
			step.markIncident(idx, execution, block, err.Error(), "service input mapping failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
			return
		}
	}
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
		if step.version.Definition.Semantics == "bpmn" && job.ErrorCode != "" {
			if hasBPMNErrorBoundary(step.version.Definition, block.ID, job.ErrorCode) {
				step.request.ActiveExecutions[idx].ThrowKind = "error"
				step.request.ActiveExecutions[idx].ThrowCode = job.ErrorCode
				step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
				step.request.ActiveExecutions[idx].UpdatedAt = step.now
				current := step.request.Blocks[block.ID]
				current.Status = BlockRuntimeStatusWaiting
				current.LastError = job.Error
				step.request.Blocks[block.ID] = current
				return
			}
			if _, declared := MatchBlockError(block, job.ErrorCode); !declared && block.FailTarget == "" {
				reason := job.Error
				if reason == "" {
					reason = job.ErrorCode
				}
				step.markIncident(idx, execution, block, reason, "unhandled BPMN business error", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(job.ErrorCode)))
				return
			}
		}
		execErr := errors.New(job.Error)
		if job.ErrorCode != "" {
			execErr = errors.New(job.ErrorCode)
		}
		step.routeServiceFailure(idx, execution, block, execErr)
		return
	}
	mutations := job.Response
	if step.version.Definition.Semantics == "bpmn" {
		if err := applyHandlerOutputs(step.request, execution.ExecutionID, block.OutputMappings, mutations); err != nil {
			step.markIncident(idx, execution, block, err.Error(), "service output mapping failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
			return
		}
	} else if err := validateServiceMutations(mutations); err != nil {
		step.markIncident(idx, execution, block, err.Error(), "service mutations failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
		return
	}
	if step.version.Definition.Semantics != "bpmn" {
		for path, value := range mutations {
			if err := Set(step.request.Context, path, value); err != nil {
				step.markIncident(idx, execution, block, err.Error(), "service mutations failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
				return
			}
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
	idempotencyKey := serviceCallID(step.request.RequestID, execution.ExecutionID, block.ID, execution.ActivationSequence)
	if existing, err := step.service.repo.ServiceCall(step.ctx, idempotencyKey); err == nil {
		return existing, nil
	} else if !errors.Is(err, ErrNotFound) {
		return ServiceCallResult{}, err
	}
	result := ServiceCallResult{
		IdempotencyKey: idempotencyKey,
		RequestID:      step.request.RequestID,
		ExecutionID:    execution.ExecutionID,
		BlockID:        block.ID,
		Topic:          block.Topic,
		Input:          maps.Clone(handlerInput(step.request, execution.ExecutionID)),
		Status:         ServiceCallStatusAvailable,
		Response:       map[string]any{},
		AvailableAt:    step.now,
		CreatedAt:      step.now,
		UpdatedAt:      step.now,
	}
	*step.jobWrites = append(*step.jobWrites, ServiceJobWrite{Kind: ServiceJobReserve, Result: result, Now: step.now})
	return result, nil
}

func (step advanceStep) handleGatewayBlock(idx int, execution ExecutionState, block BlockSpec) {
	step.completeBlock(block.ID)
	var next FlowEdgeSpec
	var err error
	if step.version.Definition.Semantics == "bpmn" {
		selected, selectErr := step.selectBPMNConditionalOutgoing(execution, block, false)
		err = selectErr
		if len(selected) > 0 {
			next = selected[0]
		}
	} else {
		next, err = selectConditionalOutgoing(block, step.request.Context)
	}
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
	var selected []FlowEdgeSpec
	var err error
	if step.version.Definition.Semantics == "bpmn" {
		selected, err = step.selectBPMNConditionalOutgoing(execution, block, true)
	} else {
		selected, err = selectInclusiveOutgoing(block, step.request.Context)
	}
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
			ScopeExecutionID:  execution.ScopeExecutionID,
			BlockID:           next.To,
			Status:            ExecutionStatusActive,
			ArrivalID:         next.ArrivalID,
			StartedAt:         step.now,
			UpdatedAt:         step.now,
		})
		step.request.Blocks[next.To] = BlockState{BlockID: next.To, Status: BlockRuntimeStatusActive, ExecutionID: childExecutionID, ActivatedAt: new(step.now)}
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
	groupID = joinScopeGroup(groupID, execution.ScopeExecutionID)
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
		if joinScopeGroup(otherGroup, other.ScopeExecutionID) == groupID {
			step.request.ActiveExecutions[executionIndex].Status = ExecutionStatusCompleted
			step.request.ActiveExecutions[executionIndex].UpdatedAt = step.now
		}
	}
	step.completeAndActivateFirstOutgoingFromCompletedBlock(idx, execution, block, workflow.EventTypeJoinCompleted, "join completed", func(next FlowEdgeSpec) map[string]any {
		return workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadEdgeID(next.ID), workflow.PayloadTo(next.To))
	})
}

func (step advanceStep) handleBPMNInclusiveJoin(idx int, execution ExecutionState, block BlockSpec) {
	groupID := bpmnJoinGroup(execution.ScopeExecutionID)
	arrived := step.joinArrivals(block.ID, groupID)
	arrival := execution.ArrivalID
	if arrival == "" {
		arrival = execution.BlockID
	}
	arrived[arrival] = true
	step.setJoinArrivals(block.ID, groupID, arrived)
	step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
	step.request.ActiveExecutions[idx].UpdatedAt = step.now
}

func (step advanceStep) handleBPMNGatewayJoin(idx int, execution ExecutionState, block BlockSpec, inclusive bool) bool {
	groupID := bpmnJoinGroup(execution.ScopeExecutionID)
	arrivals := step.joinArrivals(block.ID, groupID)
	arrivalID := execution.ArrivalID
	if arrivalID == "" {
		arrivalID = execution.BlockID
	}
	arrivals[arrivalID] = true
	step.setJoinArrivals(block.ID, groupID, arrivals)
	if !inclusive && !step.allBPMNIncomingArrived(block, arrivals) {
		step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
		step.request.ActiveExecutions[idx].UpdatedAt = step.now
		return true
	}
	if inclusive {
		step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
		step.request.ActiveExecutions[idx].UpdatedAt = step.now
		return true
	}
	step.clearJoinArrivals(block.ID, groupID)
	step.completeGatewayArrivals(block.ID, groupID, execution.ExecutionID)
	step.completeBlock(block.ID)
	step.addEvent(execution.ExecutionID, workflow.EventTypeJoinCompleted, "parallel gateway join completed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
	step.advanceBPMNGateway(idx, execution, block)
	return true
}

func (step advanceStep) allBPMNIncomingArrived(block BlockSpec, arrived map[string]bool) bool {
	count := 0
	for _, source := range step.version.Definition.Blocks {
		for _, edge := range source.Outgoing {
			if edge.To != block.ID {
				continue
			}
			count++
			arrivalID := edge.ArrivalID
			if arrivalID == "" {
				arrivalID = edge.ID
			}
			if !arrived[arrivalID] {
				return false
			}
		}
	}
	return count > 0
}

func (step advanceStep) completeGatewayArrivals(blockID, groupedScopeID, keepExecutionID string) {
	for idx, candidate := range step.request.ActiveExecutions {
		if candidate.ExecutionID == keepExecutionID || candidate.BlockID != blockID || !isLiveExecution(candidate) {
			continue
		}
		group := candidate.ParentExecutionID
		if group == "" {
			group = candidate.ExecutionID
		}
		matches := joinScopeGroup(group, candidate.ScopeExecutionID) == groupedScopeID
		if step.version.Definition.Semantics == "bpmn" {
			matches = bpmnJoinGroup(candidate.ScopeExecutionID) == groupedScopeID
		}
		if matches {
			step.request.ActiveExecutions[idx].Status = ExecutionStatusCompleted
			step.request.ActiveExecutions[idx].UpdatedAt = step.now
		}
	}
}

func (step advanceStep) advanceBPMNGateway(idx int, execution ExecutionState, block BlockSpec) {
	if len(block.Outgoing) == 0 {
		step.request.ActiveExecutions[idx].Status = ExecutionStatusCompleted
		return
	}
	outgoing := block.Outgoing
	if block.Kind == BlockKindInclusiveGateway {
		var err error
		outgoing, err = step.selectBPMNConditionalOutgoing(execution, block, true)
		if err != nil {
			step.markIncident(idx, execution, block, err.Error(), "inclusive gateway condition failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
			return
		}
	}
	if len(outgoing) == 1 {
		next := outgoing[0]
		step.activateNextBlockFromEdge(idx, next.To, execution.ExecutionID, next.ID, next.ArrivalID)
		step.addActivatedEvent(execution.ExecutionID, next.To, next.ID)
		return
	}
	step.request.ActiveExecutions[idx].Status = ExecutionStatusActive
	eventType := workflow.EventTypeParallelRouted
	if block.Kind == BlockKindInclusiveGateway {
		eventType = workflow.EventTypeInclusiveRouted
	}
	step.fanOutGateway(idx, execution, block, outgoing, eventType)
}

func joinScopeGroup(groupID, scopeExecutionID string) string {
	if scopeExecutionID == "" {
		return groupID
	}
	return scopeExecutionID + "/" + groupID
}

func (step advanceStep) isGatewayJoin(block BlockSpec) bool {
	incoming := 0
	for _, candidate := range step.version.Definition.Blocks {
		for _, edge := range candidate.Outgoing {
			if edge.To == block.ID {
				incoming++
			}
		}
	}
	return incoming > 1
}

func (step advanceStep) canReach(from, target string) bool {
	blocks := step.version.Definition.BlockMap()
	seen := map[string]bool{}
	var walk func(string) bool
	walk = func(id string) bool {
		if id == target {
			return true
		}
		if seen[id] {
			return false
		}
		seen[id] = true
		for _, edge := range blocks[id].Outgoing {
			if walk(edge.To) {
				return true
			}
		}
		return false
	}
	return walk(from)
}

func (step advanceStep) reconcileBPMNJoins() bool {
	if step.version.Definition.Semantics != "bpmn" {
		return false
	}
	changed := false
	blocks := step.version.Definition.BlockMap()
	for idx := range step.request.ActiveExecutions {
		execution := step.request.ActiveExecutions[idx]
		if execution.Status != ExecutionStatusWaiting {
			continue
		}
		block, ok := blocks[execution.BlockID]
		if !ok || block.Kind != BlockKindInclusiveGateway || !step.isGatewayJoin(block) {
			continue
		}
		pending := false
		for _, other := range step.request.ActiveExecutions {
			if !isLiveExecution(other) || other.ExecutionID == execution.ExecutionID || other.ScopeExecutionID != execution.ScopeExecutionID || other.BlockID == block.ID {
				continue
			}
			if step.canReach(other.BlockID, block.ID) {
				pending = true
				break
			}
		}
		if pending {
			continue
		}
		groupID := bpmnJoinGroup(execution.ScopeExecutionID)
		for otherIndex, other := range step.request.ActiveExecutions {
			if otherIndex != idx && other.BlockID == block.ID && other.ScopeExecutionID == execution.ScopeExecutionID && isLiveExecution(other) {
				step.request.ActiveExecutions[otherIndex].Status = ExecutionStatusCompleted
				step.request.ActiveExecutions[otherIndex].UpdatedAt = step.now
			}
		}
		step.clearJoinArrivals(block.ID, groupID)
		step.completeBlock(block.ID)
		step.addEvent(execution.ExecutionID, workflow.EventTypeJoinCompleted, "inclusive gateway join completed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
		if len(block.Outgoing) == 0 {
			step.request.ActiveExecutions[idx].Status = ExecutionStatusCompleted
		} else {
			step.advanceBPMNGateway(idx, execution, block)
		}
		changed = true
	}
	return changed
}

func (step advanceStep) handleSubprocessBlock(idx int, execution ExecutionState, block BlockSpec) {
	if execution.Status == ExecutionStatusWaiting {
		return
	}
	if block.ChildStart == "" {
		step.handleUnsupportedBlock(idx, execution, block)
		return
	}
	if err := applySubprocessInputMappings(step.request, execution.ExecutionID, block.InputMappings); err != nil {
		step.markIncident(idx, execution, block, err.Error(), "subprocess input mapping failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
		return
	}
	step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
	step.request.ActiveExecutions[idx].UpdatedAt = step.now
	childID := uuid.NewString()
	step.request.ActiveExecutions = append(step.request.ActiveExecutions, ExecutionState{
		ExecutionID: childID, ParentExecutionID: execution.ExecutionID, BlockID: block.ChildStart,
		Status: ExecutionStatusActive, ScopeExecutionID: execution.ExecutionID, StartedAt: step.now, UpdatedAt: step.now,
	})
	step.request.Blocks[block.ID] = BlockState{BlockID: block.ID, Status: BlockRuntimeStatusWaiting, ExecutionID: execution.ExecutionID}
	step.request.Blocks[block.ChildStart] = BlockState{BlockID: block.ChildStart, Status: BlockRuntimeStatusActive, ExecutionID: childID, ActivatedAt: new(step.now)}
	step.addEvent(execution.ExecutionID, workflow.EventTypeStepActivated, "subprocess started", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTo(block.ChildStart)))
	step.addActivatedEvent(childID, block.ChildStart, "")
}

func hasBPMNErrorBoundary(definition WorkflowDefinition, activityID, code string) bool {
	blocks := definition.BlockMap()
	activityIDs := map[string]bool{}
	for current := activityID; current != ""; current = blocks[current].ParentID {
		activityIDs[current] = true
	}
	for _, scope := range definition.Scopes {
		if !activityIDs[scope.ActivityID] {
			continue
		}
		for _, interrupt := range scope.Interrupts {
			if interrupt.ErrorCode == "*" || interrupt.ErrorCode == code {
				return true
			}
		}
	}
	return false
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
			ScopeExecutionID:  execution.ScopeExecutionID,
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
	if step.version.Definition.Semantics == "bpmn" && block.ThrowKind == "conditionCatch" {
		step.handleConditionCatchBlock(idx, execution, block)
		return
	}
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

func (step advanceStep) handleConditionCatchBlock(idx int, execution ExecutionState, block BlockSpec) {
	matched, err := workflow.EvaluateCondition(block.ThrowCode, step.request.Context)
	if err != nil {
		step.markIncident(idx, execution, block, err.Error(), "conditional catch expression failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
		return
	}
	if !matched {
		step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
		step.request.ActiveExecutions[idx].WakeUpAt = nil
		step.request.ActiveExecutions[idx].UpdatedAt = step.now
		current := step.request.Blocks[block.ID]
		current.Status = BlockRuntimeStatusWaiting
		current.WakeUpAt = nil
		step.request.Blocks[block.ID] = current
		if execution.Status != ExecutionStatusWaiting {
			step.addEvent(execution.ExecutionID, workflow.EventTypeStepWaiting, "execution is waiting for condition", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
		}
		return
	}
	current := step.completeBlock(block.ID)
	current.WakeUpAt = nil
	step.request.Blocks[block.ID] = current
	step.completeAndActivateFirstOutgoingFromCompletedBlock(idx, execution, block, workflow.EventTypeConditionMatched, "conditional catch condition matched", func(edge FlowEdgeSpec) map[string]any {
		return workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadEdgeID(edge.ID), workflow.PayloadTo(edge.To))
	})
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
	if step.version.Definition.Semantics == "bpmn" && block.EndStatus == "terminate" {
		step.terminateScope(execution)
		step.request.ActiveExecutions[idx].ThrowKind = block.ThrowKind
		step.request.ActiveExecutions[idx].ThrowCode = block.ThrowCode
	}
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
	current.CompletedAt = new(step.now)
	step.request.Blocks[blockID] = current
	return current
}

func (step advanceStep) activateNextBlock(idx int, blockID, executionID string) {
	step.activateNextBlockFromEdge(idx, blockID, executionID, "", "")
}

func (step advanceStep) activateNextBlockFromEdge(idx int, blockID, executionID, edgeID, arrivalID string) {
	activateExecution(step.request, idx, blockID, executionID, step.now)
	if arrivalID == "" && edgeID != "" && step.version.Definition.Semantics == "bpmn" {
		arrivalID = edgeID
	}
	step.request.ActiveExecutions[idx].ArrivalID = arrivalID
	// The containing subprocess instance is carried through every ordinary edge.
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

func (step advanceStep) terminateScope(execution ExecutionState) {
	processScope := execution.ScopeExecutionID
	if processScope == "" {
		for index, candidate := range step.request.ActiveExecutions {
			if candidate.ExecutionID != execution.ExecutionID && isLiveExecution(candidate) {
				step.cancelExecution(index)
			}
		}
		return
	}
	scopeIDs := map[string]bool{processScope: true}
	ids := map[string]bool{execution.ExecutionID: true}
	blocks := step.version.Definition.BlockMap()
	for changed := true; changed; {
		changed = false
		for _, candidate := range step.request.ActiveExecutions {
			if candidate.ExecutionID == execution.ExecutionID || (!scopeIDs[candidate.ScopeExecutionID] && !ids[candidate.ParentExecutionID]) {
				continue
			}
			if !ids[candidate.ExecutionID] {
				ids[candidate.ExecutionID] = true
				if blocks[candidate.BlockID].Kind == BlockKindSubprocess {
					scopeIDs[candidate.ExecutionID] = true
				}
				changed = true
			}
		}
	}
	for index, candidate := range step.request.ActiveExecutions {
		if candidate.ExecutionID != execution.ExecutionID && ids[candidate.ExecutionID] && isLiveExecution(candidate) {
			step.cancelExecution(index)
		}
	}
}

func (step advanceStep) reconcileSubprocesses() bool {
	changed := false
	blocks := step.version.Definition.BlockMap()
	for idx := range step.request.ActiveExecutions {
		parent := step.request.ActiveExecutions[idx]
		if parent.Status != ExecutionStatusWaiting {
			continue
		}
		block, ok := blocks[parent.BlockID]
		if !ok || block.Kind != BlockKindSubprocess {
			continue
		}
		activeChild := false
		for _, child := range step.request.ActiveExecutions {
			if child.ScopeExecutionID == parent.ExecutionID && isLiveExecution(child) {
				activeChild = true
				break
			}
		}
		if activeChild {
			continue
		}
		if err := applySubprocessOutputMappings(step.request, parent.ExecutionID, block.OutputMappings); err != nil {
			step.markIncident(idx, parent, block, err.Error(), "subprocess output mapping failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
			changed = true
			continue
		}
		step.completeBlock(block.ID)
		step.request.ActiveExecutions[idx].Status = ExecutionStatusActive
		step.request.ActiveExecutions[idx].UpdatedAt = step.now
		if len(block.Outgoing) == 0 {
			step.request.ActiveExecutions[idx].Status = ExecutionStatusCompleted
		} else {
			step.completeAndActivateFirstOutgoingFromCompletedBlock(idx, parent, block, workflow.EventTypeStepCompleted, "subprocess completed", func(next FlowEdgeSpec) map[string]any {
				return workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadEdgeID(next.ID), workflow.PayloadTo(next.To))
			})
		}
		if len(block.Outgoing) == 0 {
			step.addEvent(parent.ExecutionID, workflow.EventTypeStepCompleted, "subprocess completed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
		}
		changed = true
	}
	return changed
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
