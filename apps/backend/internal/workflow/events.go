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
	EventTypeParallelRouted             EventType = "parallel_routed"
	EventTypeInclusiveRouted            EventType = "inclusive_routed"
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
	EventTypeTaskCreated                EventType = "task_created"
	EventTypeTaskCompleted              EventType = "task_completed"
	EventTypeJoinWaiting                EventType = "join_waiting"
	EventTypeJoinCompleted              EventType = "join_completed"
	EventTypeRaceStarted                EventType = "race_started"
	EventTypeRaceWon                    EventType = "race_won"
	EventTypeRaceCancelled              EventType = "race_cancelled"
	EventTypeRollbackStarted            EventType = "rollback_started"
	EventTypeRollbackStepCompleted      EventType = "rollback_step_completed"
)

const (
	EventPayloadBlockID                  = "blockId"
	EventPayloadEdgeID                   = "edgeId"
	EventPayloadTopic                    = "topic"
	EventPayloadBackend                  = "backend"
	EventPayloadError                    = "error"
	EventPayloadTo                       = "to"
	EventPayloadAttempt                  = "attempt"
	EventPayloadRetryAt                  = "retryAt"
	EventPayloadWakeUpAt                 = "wakeUpAt"
	EventPayloadLoopRole                 = "loopRole"
	EventPayloadEdgeIDs                  = "edgeIds"
	EventPayloadTargets                  = "targets"
	EventPayloadFinishBlockID            = "finishBlockId"
	EventPayloadWorkflowCommitHash       = "workflowCommitHash"
	EventPayloadTargetWorkflowCommitHash = "targetWorkflowCommitHash"
	EventPayloadTargetBlockID            = "targetBlockId"
	EventPayloadKind                     = "kind"
	EventPayloadTaskID                   = "taskId"
	EventPayloadArrivalID                = "arrivalId"
)

type EventPayloadField struct {
	key   string
	value any
}

func NewEventPayload(fields ...EventPayloadField) map[string]any {
	if len(fields) == 0 {
		return nil
	}
	payload := make(map[string]any, len(fields))
	for _, field := range fields {
		payload[field.key] = field.value
	}
	return payload
}

func PayloadBlockID(blockID string) EventPayloadField {
	return EventPayloadField{key: EventPayloadBlockID, value: blockID}
}

func PayloadEdgeID(edgeID string) EventPayloadField {
	return EventPayloadField{key: EventPayloadEdgeID, value: edgeID}
}

func PayloadEdgeIDs(edgeIDs []string) EventPayloadField {
	return EventPayloadField{key: EventPayloadEdgeIDs, value: edgeIDs}
}

func PayloadTopic(topic string) EventPayloadField {
	return EventPayloadField{key: EventPayloadTopic, value: topic}
}

func PayloadBackend(backend string) EventPayloadField {
	if backend == "" {
		backend = "default"
	}
	return EventPayloadField{key: EventPayloadBackend, value: backend}
}

func PayloadError(err string) EventPayloadField {
	return EventPayloadField{key: EventPayloadError, value: err}
}

func PayloadTo(to string) EventPayloadField {
	return EventPayloadField{key: EventPayloadTo, value: to}
}

func PayloadTargets(targets []string) EventPayloadField {
	return EventPayloadField{key: EventPayloadTargets, value: targets}
}

func PayloadAttempt(attempt int) EventPayloadField {
	return EventPayloadField{key: EventPayloadAttempt, value: attempt}
}

func PayloadRetryAt(retryAt time.Time) EventPayloadField {
	return EventPayloadField{key: EventPayloadRetryAt, value: retryAt}
}

func PayloadWakeUpAt(wakeUpAt time.Time) EventPayloadField {
	return EventPayloadField{key: EventPayloadWakeUpAt, value: wakeUpAt}
}

func PayloadLoopRole(loopRole LoopRole) EventPayloadField {
	return EventPayloadField{key: EventPayloadLoopRole, value: loopRole}
}

func PayloadFinishBlockID(blockID string) EventPayloadField {
	return EventPayloadField{key: EventPayloadFinishBlockID, value: blockID}
}

func PayloadWorkflowCommitHash(commitHash string) EventPayloadField {
	return EventPayloadField{key: EventPayloadWorkflowCommitHash, value: commitHash}
}

func PayloadTargetWorkflowCommitHash(commitHash string) EventPayloadField {
	return EventPayloadField{key: EventPayloadTargetWorkflowCommitHash, value: commitHash}
}

func PayloadTargetBlockID(blockID string) EventPayloadField {
	return EventPayloadField{key: EventPayloadTargetBlockID, value: blockID}
}

func PayloadKind(kind string) EventPayloadField {
	return EventPayloadField{key: EventPayloadKind, value: kind}
}

func PayloadTaskID(taskID string) EventPayloadField {
	return EventPayloadField{key: EventPayloadTaskID, value: taskID}
}

func PayloadArrivalID(arrivalID string) EventPayloadField {
	return EventPayloadField{key: EventPayloadArrivalID, value: arrivalID}
}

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
