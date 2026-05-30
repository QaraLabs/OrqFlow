package runtime

import (
	"fmt"
	"slices"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

const (
	systemPathRollbackStack = "rollback.stack"
	systemPathJoins         = "joins"
)

func (step advanceStep) recordRollback(block BlockSpec, response map[string]any) {
	entry := map[string]any{
		"blockId":  block.ID,
		"topic":    block.UndoTopic,
		"response": response,
	}
	if block.Backend != "" {
		entry["backend"] = block.Backend
	}
	stack := step.rollbackStack()
	stack = append(stack, entry)
	workflow.SetSystemValue(step.request.Context, systemPathRollbackStack, stack)
}

func (step advanceStep) rollbackStack() []any {
	value, ok := workflow.Get(step.request.Context, workflow.SystemContextKey+"."+systemPathRollbackStack)
	if !ok {
		return nil
	}
	stack, _ := value.([]any)
	return stack
}

func (step advanceStep) runRollback(executionID string, endBlock BlockSpec) bool {
	stack := step.rollbackStack()
	if len(stack) == 0 {
		return true
	}
	step.addEvent(executionID, workflow.EventTypeRollbackStarted, "rollback started", workflow.NewEventPayload(workflow.PayloadBlockID(endBlock.ID)))
	for index := len(stack) - 1; index >= 0; index-- {
		entryMap, _ := stack[index].(map[string]any)
		topic, _ := entryMap["topic"].(string)
		blockID, _ := entryMap["blockId"].(string)
		if topic == "" {
			step.markIncidentByID(executionID, endBlock.ID, fmt.Sprintf("rollback entry for block %s has no undo topic", blockID), "rollback failed", workflow.NewEventPayload(workflow.PayloadBlockID(endBlock.ID)))
			return false
		}
		undoBlock := BlockSpec{ID: fmt.Sprintf("%s-rollback-%d-%s", endBlock.ID, index, blockID), Title: topic, Kind: BlockKindService, Topic: topic, Backend: stringValue(entryMap["backend"])}
		mutations, err := step.executeService(ExecutionState{ExecutionID: executionID, BlockID: undoBlock.ID}, undoBlock)
		if err != nil {
			step.markIncidentByID(executionID, endBlock.ID, err.Error(), "rollback undo failed", workflow.NewEventPayload(workflow.PayloadBlockID(endBlock.ID), workflow.PayloadTopic(topic), workflow.PayloadError(err.Error())))
			return false
		}
		for path, value := range mutations {
			if err := Set(step.request.Context, path, value); err != nil {
				step.markIncidentByID(executionID, endBlock.ID, err.Error(), "rollback mutations failed", workflow.NewEventPayload(workflow.PayloadBlockID(endBlock.ID), workflow.PayloadTopic(topic), workflow.PayloadError(err.Error())))
				return false
			}
		}
		step.addEvent(executionID, workflow.EventTypeRollbackStepCompleted, "rollback undo completed", workflow.NewEventPayload(workflow.PayloadBlockID(blockID), workflow.PayloadTopic(topic)))
	}
	workflow.SetSystemValue(step.request.Context, systemPathRollbackStack, []any{})
	return true
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}

func (step advanceStep) joinArrivals(joinID, groupID string) map[string]bool {
	value, ok := workflow.Get(step.request.Context, workflow.SystemContextKey+"."+systemPathJoins+"."+joinID+"."+groupID)
	if !ok {
		return map[string]bool{}
	}
	raw, _ := value.([]any)
	out := make(map[string]bool, len(raw))
	for _, item := range raw {
		if text, ok := item.(string); ok {
			out[text] = true
		}
	}
	return out
}

func (step advanceStep) setJoinArrivals(joinID, groupID string, arrived map[string]bool) {
	items := make([]string, 0, len(arrived))
	for arrivalID := range arrived {
		items = append(items, arrivalID)
	}
	slices.Sort(items)
	values := make([]any, 0, len(items))
	for _, item := range items {
		values = append(values, item)
	}
	workflow.SetSystemValue(step.request.Context, systemPathJoins+"."+joinID+"."+groupID, values)
}

func (step advanceStep) joinReady(block BlockSpec, arrived map[string]bool) bool {
	required := 0
	matched := 0
	for _, arrival := range block.JoinArrivals {
		if !arrival.Optional {
			required++
		}
		if arrived[arrival.ID] {
			matched++
		}
	}
	switch block.JoinMode {
	case "any":
		return matched >= 1
	case "quorum":
		return matched >= block.JoinQuorum
	default:
		return matched >= required
	}
}
