package workflow

import (
	"time"

	"github.com/google/uuid"
)

func NewEvent(requestID, executionID, eventType, message string, payload map[string]any, correlationID string) RequestEvent {
	return RequestEvent{
		EventID:     uuid.NewString(),
		RequestID:   requestID,
		ExecutionID: executionID,
		Type:        eventType,
		Message:     message,
		Payload:     payload,
		Correlation: correlationID,
		OccurredAt:  time.Now().UTC(),
	}
}
