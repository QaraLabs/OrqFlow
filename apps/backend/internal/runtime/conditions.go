package runtime

import (
	"fmt"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqexpr"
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
	if step.version.Definition.Semantics == "bpmn" && len(block.Outgoing) > 0 {
		selected, err := step.selectBPMNOutgoing(execution, block)
		if err != nil {
			step.markIncident(idx, execution, block, err.Error(), "sequence flow selection failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadError(err.Error())))
			return
		}
		if len(selected) > 1 {
			step.fanOutGateway(idx, execution, block, selected, workflow.EventTypeParallelRouted)
			return
		}
		if len(selected) == 1 {
			next := selected[0]
			step.activateNextBlockFromEdge(idx, next.To, execution.ExecutionID, next.ID, next.ArrivalID)
			step.addEvent(execution.ExecutionID, eventType, message, payload(next))
			step.addActivatedEvent(execution.ExecutionID, next.To, next.ID)
			return
		}
		step.markIncident(idx, execution, block, "BPMN activity has no selected outgoing sequence flow", "sequence flow selection failed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID)))
		return
	}
	next, ok := firstOutgoing(block)
	if !ok {
		step.markIncident(idx, execution, block, "block has no outgoing edge", "", nil)
		return
	}
	step.activateNextBlockFromEdge(idx, next.To, execution.ExecutionID, next.ID, next.ArrivalID)
	step.addEvent(execution.ExecutionID, eventType, message, payload(next))
	step.addActivatedEvent(execution.ExecutionID, next.To, next.ID)
}

func (step advanceStep) selectBPMNOutgoing(execution ExecutionState, block BlockSpec) ([]FlowEdgeSpec, error) {
	variables := effectiveVariables(step.request, execution)
	selected := make([]FlowEdgeSpec, 0, len(block.Outgoing))
	var defaultRoute *FlowEdgeSpec
	for index := range block.Outgoing {
		outgoing := block.Outgoing[index]
		if outgoing.IsDefault {
			defaultRoute = &outgoing
			continue
		}
		if outgoing.Condition == "" {
			selected = append(selected, outgoing)
			continue
		}
		matched, err := orqexpr.EvaluateConditionEL(outgoing.Condition, variables)
		if err != nil {
			return nil, fmt.Errorf("%s %s sequence flow %s: %w", block.Kind, block.ID, outgoing.ID, err)
		}
		if matched {
			selected = append(selected, outgoing)
		}
	}
	if len(selected) == 0 && defaultRoute != nil {
		selected = append(selected, *defaultRoute)
	}
	return selected, nil
}

func (step advanceStep) selectBPMNConditionalOutgoing(execution ExecutionState, block BlockSpec, inclusive bool) ([]FlowEdgeSpec, error) {
	variables := effectiveVariables(step.request, execution)
	if inclusive {
		defaultRoute, hasDefault := FlowEdgeSpec{}, false
		selected := make([]FlowEdgeSpec, 0, len(block.Outgoing))
		for _, outgoing := range block.Outgoing {
			if outgoing.IsDefault {
				defaultRoute, hasDefault = outgoing, true
				continue
			}
			if outgoing.Condition == "" {
				selected = append(selected, outgoing)
				continue
			}
			matched, err := orqexpr.EvaluateConditionEL(outgoing.Condition, variables)
			if err != nil {
				return nil, fmt.Errorf("%s %s route %s: %w", block.Kind, block.ID, outgoing.ID, err)
			}
			if matched {
				selected = append(selected, outgoing)
			}
		}
		if len(selected) == 0 && hasDefault {
			return []FlowEdgeSpec{defaultRoute}, nil
		}
		if len(selected) == 0 {
			return nil, fmt.Errorf("%s %s has no selected/default route", block.Kind, block.ID)
		}
		return selected, nil
	}
	defaultRoute, hasDefault := FlowEdgeSpec{}, false
	for _, outgoing := range block.Outgoing {
		if outgoing.IsDefault {
			defaultRoute, hasDefault = outgoing, true
			continue
		}
		if outgoing.Condition == "" {
			return []FlowEdgeSpec{outgoing}, nil
		}
		matched, err := orqexpr.EvaluateConditionEL(outgoing.Condition, variables)
		if err != nil {
			return nil, fmt.Errorf("%s %s route %s: %w", block.Kind, block.ID, outgoing.ID, err)
		}
		if matched {
			return []FlowEdgeSpec{outgoing}, nil
		}
	}
	if hasDefault {
		return []FlowEdgeSpec{defaultRoute}, nil
	}
	return nil, fmt.Errorf("%s %s has no default route", block.Kind, block.ID)
}
