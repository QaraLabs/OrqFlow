package runtime

import (
	"fmt"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func newTransitionEvent(occurredAt time.Time, requestID, executionID string, eventType workflow.EventType, message string, payload map[string]any, correlationID string) RequestEvent {
	return workflow.NewEventAt(requestID, executionID, eventType, message, payload, correlationID, occurredAt)
}

func (step advanceStep) addActivatedEvent(executionID, blockID, edgeID string) {
	step.addEvent(executionID, workflow.EventTypeStepActivated, fmt.Sprintf("block %s activated", blockID), workflow.NewEventPayload(workflow.PayloadBlockID(blockID), workflow.PayloadEdgeID(edgeID)))
}

func (step advanceStep) addEvent(executionID string, eventType workflow.EventType, message string, payload map[string]any) {
	*step.events = append(*step.events, newTransitionEvent(step.now, step.request.RequestID, executionID, eventType, message, payload, ""))
}
