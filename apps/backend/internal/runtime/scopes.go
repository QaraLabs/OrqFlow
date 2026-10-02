package runtime

import (
	"fmt"
	"sort"
	"strings"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqexpr"
	"github.com/google/uuid"
)

func (step advanceStep) reconcileScopes() bool {
	// Error and escalation throws can be visible to more than one enclosing
	// activity boundary. Resolve them before iterating declarations so the
	// nearest matching attachment wins, independent of scope serialization order.
	if step.reconcileActivityThrows() {
		return true
	}

	changed := false
	scopes := append([]workflow.ScopeSpec(nil), step.version.Definition.Scopes...)
	sort.Slice(scopes, func(i, j int) bool { return scopes[i].ID < scopes[j].ID })
	for _, scope := range scopes {
		if scope.ActivityID != "" {
			if step.reconcileActivityScope(scope) {
				changed = true
			}
			continue
		}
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

func (step advanceStep) reconcileActivityScope(scope workflow.ScopeSpec) bool {
	attachments := make([]ExecutionState, 0)
	attachmentIDs := make(map[string]bool)
	for _, execution := range step.request.ActiveExecutions {
		if execution.BlockID == scope.ActivityID && execution.ScopeInterruptID == "" && isLiveExecution(execution) {
			attachments = append(attachments, execution)
			attachmentIDs[execution.ExecutionID] = true
		}
	}
	sort.Slice(attachments, func(i, j int) bool { return attachments[i].ExecutionID < attachments[j].ExecutionID })
	changed := false
	for index, execution := range step.request.ActiveExecutions {
		if execution.ScopeID == scope.ID && execution.ScopeInterruptID != "" && isLiveExecution(execution) && !attachmentIDs[execution.ParentExecutionID] {
			step.cancelExecution(index)
			changed = true
		}
	}
	interrupts := append([]workflow.ScopeInterruptSpec(nil), scope.Interrupts...)
	sort.Slice(interrupts, func(i, j int) bool { return interrupts[i].ID < interrupts[j].ID })
	for _, attachment := range attachments {
		watchers := make(map[string]int)
		for index, execution := range step.request.ActiveExecutions {
			if execution.ScopeID == scope.ID && execution.ParentExecutionID == attachment.ExecutionID && execution.ScopeInterruptID != "" && isLiveExecution(execution) {
				watchers[execution.ScopeInterruptID] = index
			}
		}
		for _, interrupt := range interrupts {
			index, ok := watchers[interrupt.ID]
			if !ok {
				var err error
				index, err = step.armActivityScopeInterrupt(scope, interrupt, attachment)
				if err != nil {
					step.markIncidentByID(attachment.ExecutionID, attachment.BlockID, err.Error(), "boundary timer duration is invalid", workflow.NewEventPayload(workflow.PayloadBlockID(attachment.BlockID), workflow.PayloadError(err.Error())))
					return true
				}
				step.request.ActiveExecutions[index].ParentExecutionID = attachment.ExecutionID
				step.request.ActiveExecutions[index].ScopeExecutionID = attachment.ScopeExecutionID
				changed = true
			}
			watcher := step.request.ActiveExecutions[index]
			triggered := watcher.WakeUpAt != nil && !step.now.Before(*watcher.WakeUpAt)
			if interrupt.Condition != "" {
				matched, err := orqexpr.EvaluateConditionEL(interrupt.Condition, effectiveVariables(step.request, attachment))
				if err != nil {
					if strings.HasPrefix(err.Error(), "unknown path ") {
						continue
					}
					step.markIncidentByID(attachment.ExecutionID, attachment.BlockID, err.Error(), "boundary condition failed", workflow.NewEventPayload(workflow.PayloadBlockID(attachment.BlockID), workflow.PayloadError(err.Error())))
					return true
				}
				triggered = matched
			}
			if triggered {
				step.interruptActivityScope(scope, interrupt, watcher, attachment)
				return true
			}
		}
	}
	return changed
}

type activityThrowBoundary struct {
	scope      workflow.ScopeSpec
	interrupt  workflow.ScopeInterruptSpec
	attachment ExecutionState
	throw      ExecutionState
	distance   int
}

func (step advanceStep) reconcileActivityThrows() bool {
	byID := make(map[string]ExecutionState, len(step.request.ActiveExecutions))
	for _, execution := range step.request.ActiveExecutions {
		byID[execution.ExecutionID] = execution
	}
	candidates := make([]activityThrowBoundary, 0)
	for _, thrown := range step.request.ActiveExecutions {
		if thrown.Status == ExecutionStatusCancelled || (thrown.ThrowKind != "error" && thrown.ThrowKind != "escalation") {
			continue
		}
		currentID, distance := thrown.ExecutionID, 0
		seen := map[string]bool{}
		for currentID != "" && !seen[currentID] {
			seen[currentID] = true
			attachment, ok := byID[currentID]
			if !ok {
				break
			}
			if isLiveExecution(attachment) || (attachment.ExecutionID == thrown.ExecutionID && attachment.Status == ExecutionStatusCompleted) {
				for _, scope := range step.version.Definition.Scopes {
					if scope.ActivityID != attachment.BlockID {
						continue
					}
					for _, interrupt := range scope.Interrupts {
						matches := thrown.ThrowKind == "error" && (interrupt.ErrorCode == "*" || interrupt.ErrorCode == thrown.ThrowCode) ||
							thrown.ThrowKind == "escalation" && (interrupt.EscalationCode == "*" || interrupt.EscalationCode == thrown.ThrowCode)
						if !matches {
							continue
						}
						if interrupt.Condition != "" {
							matched, err := orqexpr.EvaluateConditionEL(interrupt.Condition, effectiveVariables(step.request, attachment))
							if err != nil || !matched {
								continue
							}
						}
						candidates = append(candidates, activityThrowBoundary{scope: scope, interrupt: interrupt, attachment: attachment, throw: thrown, distance: distance})
					}
				}
			}
			parentID := attachment.ParentExecutionID
			if _, exists := byID[parentID]; !exists {
				parentID = attachment.ScopeExecutionID
			}
			currentID = parentID
			distance++
		}
	}
	if len(candidates) == 0 {
		return false
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].distance != candidates[j].distance {
			return candidates[i].distance < candidates[j].distance
		}
		if candidates[i].scope.ID != candidates[j].scope.ID {
			return candidates[i].scope.ID < candidates[j].scope.ID
		}
		if candidates[i].interrupt.ID != candidates[j].interrupt.ID {
			return candidates[i].interrupt.ID < candidates[j].interrupt.ID
		}
		return candidates[i].attachment.ExecutionID < candidates[j].attachment.ExecutionID
	})
	winner := candidates[0]
	watcher := ExecutionState{}
	for _, execution := range step.request.ActiveExecutions {
		if execution.ScopeID == winner.scope.ID && execution.ScopeInterruptID == winner.interrupt.ID && execution.ParentExecutionID == winner.attachment.ExecutionID && isLiveExecution(execution) {
			watcher = execution
			break
		}
	}
	if watcher.ExecutionID == "" {
		index, err := step.armActivityScopeInterrupt(winner.scope, winner.interrupt, winner.attachment)
		if err != nil {
			step.markIncidentByID(winner.attachment.ExecutionID, winner.attachment.BlockID, err.Error(), "boundary timer duration is invalid", workflow.NewEventPayload(workflow.PayloadBlockID(winner.attachment.BlockID), workflow.PayloadError(err.Error())))
			return true
		}
		step.request.ActiveExecutions[index].ParentExecutionID = winner.attachment.ExecutionID
		step.request.ActiveExecutions[index].ScopeExecutionID = winner.attachment.ScopeExecutionID
		watcher = step.request.ActiveExecutions[index]
	}
	if winner.interrupt.NonInterrupting {
		for index := range step.request.ActiveExecutions {
			if step.request.ActiveExecutions[index].ExecutionID == winner.throw.ExecutionID {
				step.request.ActiveExecutions[index].ThrowKind = ""
				step.request.ActiveExecutions[index].ThrowCode = ""
			}
		}
	}
	step.interruptActivityScope(winner.scope, winner.interrupt, watcher, winner.attachment)
	return true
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
	return step.armScopeInterruptWithVariables(scope, interrupt, blockID, step.request.Context)
}

func (step advanceStep) armActivityScopeInterrupt(scope workflow.ScopeSpec, interrupt workflow.ScopeInterruptSpec, attachment ExecutionState) (int, error) {
	return step.armScopeInterruptWithVariables(scope, interrupt, interrupt.Target, effectiveVariables(step.request, attachment))
}

func (step advanceStep) armScopeInterruptWithVariables(scope workflow.ScopeSpec, interrupt workflow.ScopeInterruptSpec, blockID string, variables map[string]any) (int, error) {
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
		duration, err := resolveDuration(interrupt.Duration, variables)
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

func (step advanceStep) interruptActivityScope(scope workflow.ScopeSpec, interrupt workflow.ScopeInterruptSpec, watcher, attachment ExecutionState) {
	rootIDs := map[string]bool{attachment.ExecutionID: true}
	scopeIDs := map[string]bool{}
	if block := step.version.Definition.BlockMap()[attachment.BlockID]; block.Kind == BlockKindSubprocess {
		scopeIDs[attachment.ExecutionID] = true
	}
	for changed := true; changed; {
		changed = false
		for _, execution := range step.request.ActiveExecutions {
			if (rootIDs[execution.ParentExecutionID] || scopeIDs[execution.ScopeExecutionID]) && !rootIDs[execution.ExecutionID] {
				rootIDs[execution.ExecutionID] = true
				if childBlock := step.version.Definition.BlockMap()[execution.BlockID]; childBlock.Kind == BlockKindSubprocess {
					scopeIDs[execution.ExecutionID] = true
				}
				changed = true
			}
		}
	}
	if !interrupt.NonInterrupting {
		for index, execution := range step.request.ActiveExecutions {
			if rootIDs[execution.ExecutionID] && execution.ExecutionID != watcher.ExecutionID && isLiveExecution(execution) {
				step.cancelExecution(index)
			}
		}
		for id := range rootIDs {
			if block, ok := step.request.Blocks[step.blockForExecution(id)]; ok && (block.Status == BlockRuntimeStatusActive || block.Status == BlockRuntimeStatusWaiting) {
				block.Status = BlockRuntimeStatusCancelled
				block.CompletedAt = new(step.now)
				block.WakeUpAt = nil
				block.WaitingTopic = ""
				block.TaskID = ""
				block.TaskTopic = ""
				step.request.Blocks[block.BlockID] = block
			}
		}
		step.cancelExecutionByID(attachment.ExecutionID)
	}
	step.cancelExecutionByID(watcher.ExecutionID)
	childID := uuid.NewString()
	step.request.ActiveExecutions = append(step.request.ActiveExecutions, ExecutionState{
		ExecutionID: childID, ParentExecutionID: attachment.ParentExecutionID, BlockID: interrupt.Target,
		Status: ExecutionStatusActive, ArrivalID: interrupt.ArrivalID, ScopeExecutionID: attachment.ScopeExecutionID,
		StartedAt: step.now, UpdatedAt: step.now,
	})
	step.request.Blocks[interrupt.Target] = BlockState{BlockID: interrupt.Target, Status: BlockRuntimeStatusActive, ExecutionID: childID, ActivatedAt: new(step.now)}
	step.addEvent(watcher.ExecutionID, workflow.EventTypeScopeInterrupted, "boundary event triggered", workflow.NewEventPayload(workflow.PayloadBlockID(scope.ActivityID), workflow.PayloadTo(interrupt.Target)))
	step.addActivatedEvent(childID, interrupt.Target, "")
}

func (step advanceStep) blockForExecution(executionID string) string {
	for _, execution := range step.request.ActiveExecutions {
		if execution.ExecutionID == executionID {
			return execution.BlockID
		}
	}
	return ""
}

func (step advanceStep) cancelExecutionByID(executionID string) {
	for index, execution := range step.request.ActiveExecutions {
		if execution.ExecutionID == executionID {
			step.cancelExecution(index)
			return
		}
	}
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
