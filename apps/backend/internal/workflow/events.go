package workflow

import (
	"time"

	"github.com/google/uuid"
)

type EventType string

const (
	EventTypeRequestCreated             EventType = "request_created"
	EventTypeStepActivated              EventType = "step_activated"
	EventTypeStepCompleted              EventType = "step_completed"
	EventTypeStepWaiting                EventType = "step_waiting"
	EventTypeIncidentCreated            EventType = "incident_created"
	EventTypeServiceTopicDispatch       EventType = "service_topic_dispatch"
	EventTypeServiceTopicResult         EventType = "service_topic_result"
	EventTypeServiceTopicRetryScheduled EventType = "service_topic_retry_scheduled"
	EventTypeServiceTopicFailed         EventType = "service_topic_failed"
	EventTypeServiceTopicErrorRouted    EventType = "service_topic_error_routed"
	EventTypeGatewayRouted              EventType = "gateway_routed"
	EventTypeLoopRouted                 EventType = "loop_routed"
	EventTypeRequestFailed              EventType = "request_failed"
	EventTypeRequestCompleted           EventType = "request_completed"
	EventTypeTokenKilled                EventType = "token_killed"
	EventTypeRequestTeleported          EventType = "request_teleported"
	EventTypeOperatorCancelled          EventType = "operator_cancelled"
	EventTypeOperatorRestarted          EventType = "operator_restarted"
	EventTypeReceiveMessageAccepted     EventType = "receive_message_accepted"
	EventTypeTimerFired                 EventType = "timer_fired"
	EventTypeTimerScheduled             EventType = "timer_scheduled"
	EventTypeExecutionCancelledByFinish EventType = "execution_cancelled_by_finish"
)

const (
	EventPayloadBlockID                  = "blockId"
	EventPayloadEdgeID                   = "edgeId"
	EventPayloadTopic                    = "topic"
	EventPayloadError                    = "error"
	EventPayloadTo                       = "to"
	EventPayloadAttempt                  = "attempt"
	EventPayloadRetryAt                  = "retryAt"
	EventPayloadWakeUpAt                 = "wakeUpAt"
	EventPayloadLoopRole                 = "loopRole"
	EventPayloadFinishBlockID            = "finishBlockId"
	EventPayloadWorkflowCommitHash       = "workflowCommitHash"
	EventPayloadTargetWorkflowCommitHash = "targetWorkflowCommitHash"
	EventPayloadTargetBlockID            = "targetBlockId"
	EventPayloadKind                     = "kind"
)

func NewEvent(requestID, executionID string, eventType EventType, message string, payload map[string]any, correlationID string) RequestEvent {
	return NewEventAt(requestID, executionID, eventType, message, payload, correlationID, time.Now().UTC())
}

func NewEventAt(requestID, executionID string, eventType EventType, message string, payload map[string]any, correlationID string, occurredAt time.Time) RequestEvent {
	return RequestEvent{
		EventID:     uuid.NewString(),
		RequestID:   requestID,
		ExecutionID: executionID,
		Type:        string(eventType),
		Message:     message,
		Payload:     payload,
		Correlation: correlationID,
		OccurredAt:  occurredAt,
	}
}
