package runtime

import (
	"fmt"
	"strings"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/google/uuid"
)

func (step advanceStep) reconcileScopes() bool {
	changed := false
	for _, scope := range step.version.Definition.Scopes {
		members := make(map[string]bool, len(scope.Blocks))
		for _, blockID := range scope.Blocks {
			members[blockID] = true
		}

		member, active := step.activeScopeMember(members)
		watchers := map[string]int{}
		for index, execution := range step.request.ActiveExecutions {
			if execution.ScopeID == scope.ID && execution.ScopeInterruptID != "" && isLiveExecution(execution) {
				watchers[execution.ScopeInterruptID] = index
			}
		}
		if !active {
			for _, index := range watchers {
				step.cancelExecution(index)
				changed = true
			}
			continue
		}

		for _, interrupt := range scope.Interrupts {
			index, ok := watchers[interrupt.ID]
			if !ok {
				var err error
				index, err = step.armScopeInterrupt(scope, interrupt, member.BlockID)
				if err != nil {
					reason := fmt.Sprintf("scope %s interrupt %s: %v", scope.ID, interrupt.ID, err)
					step.markIncidentByID(member.ExecutionID, member.BlockID, reason, "scope timer duration is invalid", workflow.NewEventPayload(workflow.PayloadBlockID(member.BlockID), workflow.PayloadError(err.Error())))
					return true
				}
				watchers[interrupt.ID] = index
				changed = true
			}
			watcher := step.request.ActiveExecutions[index]
			triggered := watcher.WakeUpAt != nil && !step.now.Before(*watcher.WakeUpAt)
			if interrupt.Condition != "" {
				matched, err := EvaluateCondition(interrupt.Condition, step.request.Context)
				if err != nil {
					if strings.HasPrefix(err.Error(), "unknown path ") {
						continue
					}
					reason := fmt.Sprintf("scope %s interrupt %s: %v", scope.ID, interrupt.ID, err)
					step.markIncidentByID(member.ExecutionID, member.BlockID, reason, "scope condition failed", workflow.NewEventPayload(workflow.PayloadBlockID(member.BlockID), workflow.PayloadError(err.Error())))
					return true
				}
				triggered = matched
			}
			if triggered {
				step.interruptScope(scope, interrupt, watcher, members)
				changed = true
				break
			}
		}
	}
	return changed
}

func (step advanceStep) activeScopeMember(members map[string]bool) (ExecutionState, bool) {
	for _, execution := range step.request.ActiveExecutions {
		if execution.ScopeInterruptID == "" && members[execution.BlockID] && isLiveExecution(execution) {
			return execution, true
		}
	}
	return ExecutionState{}, false
}

func isLiveExecution(execution ExecutionState) bool {
	return execution.Status == ExecutionStatusActive || execution.Status == ExecutionStatusWaiting
}

func (step advanceStep) armScopeInterrupt(scope workflow.ScopeSpec, interrupt workflow.ScopeInterruptSpec, blockID string) (int, error) {
	execution := ExecutionState{
		ExecutionID:      uuid.NewString(),
		BlockID:          blockID,
		Status:           ExecutionStatusWaiting,
		ScopeID:          scope.ID,
		ScopeInterruptID: interrupt.ID,
		StartedAt:        step.now,
		UpdatedAt:        step.now,
	}
	if interrupt.Duration != "" {
		duration, err := resolveDuration(interrupt.Duration, step.request.Context)
		if err != nil {
			return 0, err
		}
		wakeUpAt := step.now.Add(duration)
		execution.WakeUpAt = &wakeUpAt
	}
	step.request.ActiveExecutions = append(step.request.ActiveExecutions, execution)
	step.addEvent(execution.ExecutionID, workflow.EventTypeScopeArmed, "scope interrupt armed", workflow.NewEventPayload(workflow.PayloadBlockID(scope.ID)))
	return len(step.request.ActiveExecutions) - 1, nil
}

func (step advanceStep) interruptScope(scope workflow.ScopeSpec, interrupt workflow.ScopeInterruptSpec, watcher ExecutionState, members map[string]bool) {
	for index, execution := range step.request.ActiveExecutions {
		if !isLiveExecution(execution) {
			continue
		}
		if execution.ScopeID == scope.ID || (execution.ScopeInterruptID == "" && members[execution.BlockID]) {
			step.cancelExecution(index)
		}
	}
	for blockID := range members {
		block := step.request.Blocks[blockID]
		if block.Status != BlockRuntimeStatusActive && block.Status != BlockRuntimeStatusWaiting {
			continue
		}
		block.Status = BlockRuntimeStatusCancelled
		block.CompletedAt = new(step.now)
		block.WakeUpAt = nil
		block.WaitingTopic = ""
		block.TaskID = ""
		block.TaskTopic = ""
		step.request.Blocks[blockID] = block
	}

	executionID := uuid.NewString()
	step.request.ActiveExecutions = append(step.request.ActiveExecutions, ExecutionState{
		ExecutionID: executionID,
		BlockID:     interrupt.Target,
		Status:      ExecutionStatusActive,
		ArrivalID:   interrupt.ArrivalID,
		StartedAt:   step.now,
		UpdatedAt:   step.now,
	})
	step.request.Blocks[interrupt.Target] = BlockState{BlockID: interrupt.Target, Status: BlockRuntimeStatusActive, ExecutionID: executionID, ActivatedAt: new(step.now)}
	step.addEvent(watcher.ExecutionID, workflow.EventTypeScopeInterrupted, "scope interrupted", workflow.NewEventPayload(workflow.PayloadBlockID(scope.ID), workflow.PayloadTo(interrupt.Target)))
	step.addActivatedEvent(executionID, interrupt.Target, "")
}

func (step advanceStep) cancelExecution(index int) {
	step.request.ActiveExecutions[index].Status = ExecutionStatusCancelled
	step.request.ActiveExecutions[index].UpdatedAt = step.now
}
