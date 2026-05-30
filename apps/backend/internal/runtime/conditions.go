package runtime

import (
	"fmt"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func firstOutgoing(block BlockSpec) (FlowEdgeSpec, bool) {
	if len(block.Outgoing) == 0 {
		return FlowEdgeSpec{}, false
	}
	return block.Outgoing[0], true
}

func selectConditionalOutgoing(block BlockSpec, context map[string]any) (FlowEdgeSpec, error) {
	defaultRoute, hasDefault := FlowEdgeSpec{}, false
	for _, outgoing := range block.Outgoing {
		if outgoing.IsDefault {
			defaultRoute = outgoing
			hasDefault = true
			continue
		}
		matched, err := EvaluateCondition(outgoing.Condition, context)
		if err != nil {
			return FlowEdgeSpec{}, fmt.Errorf("%s %s route %s: %w", block.Kind, block.ID, outgoing.ID, err)
		}
		if matched {
			return outgoing, nil
		}
	}
	if hasDefault {
		return defaultRoute, nil
	}
	return FlowEdgeSpec{}, fmt.Errorf("%s %s has no default route", block.Kind, block.ID)
}

func selectInclusiveOutgoing(block BlockSpec, context map[string]any) ([]FlowEdgeSpec, error) {
	defaultRoute, hasDefault := FlowEdgeSpec{}, false
	selected := make([]FlowEdgeSpec, 0, len(block.Outgoing))
	for _, outgoing := range block.Outgoing {
		if outgoing.IsDefault {
			defaultRoute = outgoing
			hasDefault = true
			continue
		}
		matched, err := EvaluateCondition(outgoing.Condition, context)
		if err != nil {
			return nil, fmt.Errorf("%s %s route %s: %w", block.Kind, block.ID, outgoing.ID, err)
		}
		if matched {
			selected = append(selected, outgoing)
		}
	}
	if len(selected) > 0 {
		return selected, nil
	}
	if hasDefault {
		return []FlowEdgeSpec{defaultRoute}, nil
	}
	return nil, fmt.Errorf("%s %s has no default route", block.Kind, block.ID)
}

func (step advanceStep) completeAndActivateFirstOutgoing(idx int, execution ExecutionState, block BlockSpec, eventType workflow.EventType, message string, payload func(FlowEdgeSpec) map[string]any) {
	step.completeBlock(block.ID)
	step.completeAndActivateFirstOutgoingFromCompletedBlock(idx, execution, block, eventType, message, payload)
}

func (step advanceStep) completeAndActivateFirstOutgoingFromCompletedBlock(idx int, execution ExecutionState, block BlockSpec, eventType workflow.EventType, message string, payload func(FlowEdgeSpec) map[string]any) {
	next, ok := firstOutgoing(block)
	if !ok {
		step.markIncident(idx, execution, block, "block has no outgoing edge", "", nil)
		return
	}
	step.activateNextBlockFromEdge(idx, next.To, execution.ExecutionID, next.ID, next.ArrivalID)
	step.addEvent(execution.ExecutionID, eventType, message, payload(next))
	step.addActivatedEvent(execution.ExecutionID, next.To, next.ID)
}
