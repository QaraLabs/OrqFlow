package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/google/uuid"
)

func (s *Service) CorrelateMessage(ctx context.Context, requestID, businessKey, topic string, payload map[string]any, correlationID string) (Request, error) {
	return s.CorrelateMessageWithID(ctx, uuid.NewString(), requestID, businessKey, topic, payload, correlationID)
}

func (s *Service) CorrelateMessageWithID(ctx context.Context, messageID, requestID, businessKey, topic string, payload map[string]any, correlationID string) (Request, error) {
	messageID = strings.TrimSpace(messageID)
	if messageID == "" {
		return Request{}, ValidationErrors{Issues: []ValidationIssue{issue("missing_message_id", "messageId", "", "messageId is required", "provide a stable messageId")}}
	}
	if existing, lookupErr := s.repo.InboxMessage(ctx, messageID); lookupErr == nil {
		if existing.Topic != strings.TrimSpace(topic) || !payloadEqual(existing.Payload, payload) {
			return Request{}, ErrConflict
		}
		request, getErr := s.repo.GetRequest(ctx, existing.ConsumedRequestIDOr(existing.RequestID))
		if getErr != nil {
			return Request{}, getErr
		}
		if request.WorkflowName != existing.WorkflowID || requestID != "" && request.RequestID != strings.TrimSpace(requestID) || businessKey != "" && request.BusinessKey != strings.TrimSpace(businessKey) {
			return Request{}, ErrConflict
		}
		if existing.ConsumedAt != nil {
			return s.GetRequest(ctx, request.RequestID)
		}
	} else if !errors.Is(lookupErr, ErrNotFound) {
		return Request{}, lookupErr
	}
	executions, err := s.repo.FindWaitingExecutions(ctx, strings.TrimSpace(requestID), strings.TrimSpace(businessKey), strings.TrimSpace(topic))
	if err != nil {
		return Request{}, err
	}
	if len(executions) == 0 {
		return Request{}, ErrNotFound
	}
	if len(executions) != 1 {
		return Request{}, ErrConflict
	}
	request, err := s.repo.GetRequest(ctx, executions[0].RequestID)
	if err != nil {
		return Request{}, err
	}
	now := s.now()
	message := InboxMessage{WorkflowID: request.WorkflowName, MessageID: messageID, RequestID: executions[0].RequestID, Topic: strings.TrimSpace(topic), Payload: maps.Clone(payload), ReceivedAt: now, ExpiresAt: now.Add(defaultInboxMessageTTL)}
	stored, inserted, err := s.repo.StoreInboxMessage(ctx, message)
	if err != nil {
		return Request{}, err
	}
	if !inserted {
		if !sameInboxMessage(stored, message) {
			return Request{}, ErrConflict
		}
		if stored.ConsumedAt != nil {
			return s.GetRequest(ctx, stored.ConsumedRequestIDOr(request.RequestID))
		}
		return s.handleReceive(ctx, executions[0].RequestID, executions[0].ExecutionID, topic, payload, correlationID, messageID)
	}
	return s.handleReceive(ctx, executions[0].RequestID, executions[0].ExecutionID, topic, payload, correlationID, messageID)
}

func (s *Service) PublishMessage(ctx context.Context, input PublishMessageInput) (MessageReceipt, error) {
	input.WorkflowID = strings.TrimSpace(input.WorkflowID)
	input.RequestID = strings.TrimSpace(input.RequestID)
	input.BusinessKey = strings.TrimSpace(input.BusinessKey)
	input.MessageID = strings.TrimSpace(input.MessageID)
	input.Topic = strings.TrimSpace(input.Topic)
	if input.WorkflowID == "" || input.MessageID == "" || input.Topic == "" || (input.RequestID == "") == (input.BusinessKey == "") {
		return MessageReceipt{}, ErrInvalidMessage
	}
	if input.TTL < 0 {
		return MessageReceipt{}, ErrInvalidMessage
	}
	if input.TTL == 0 {
		input.TTL = defaultInboxMessageTTL
	}
	if input.TTL > 30*24*time.Hour {
		return MessageReceipt{}, ErrInvalidMessage
	}
	if input.RequestID != "" {
		request, err := s.repo.GetRequest(ctx, input.RequestID)
		if err != nil {
			return MessageReceipt{}, err
		}
		if request.WorkflowName != input.WorkflowID {
			return MessageReceipt{}, ErrNotFound
		}
	}
	now := s.now()
	wanted := InboxMessage{WorkflowID: input.WorkflowID, MessageID: input.MessageID, RequestID: input.RequestID, BusinessKey: input.BusinessKey, Topic: input.Topic, Payload: maps.Clone(input.Payload), ReceivedAt: now, ExpiresAt: now.Add(input.TTL)}
	stored, inserted, err := s.repo.StoreInboxMessage(ctx, wanted)
	if err != nil {
		return MessageReceipt{}, err
	}
	if !inserted {
		if !sameInboxMessage(stored, wanted) {
			return MessageReceipt{}, ErrConflict
		}
		return inboxReceipt(stored), nil
	}
	executions, err := s.repo.FindWaitingExecutions(ctx, input.RequestID, input.BusinessKey, input.Topic)
	if err != nil {
		return MessageReceipt{}, err
	}
	matching := executions[:0]
	for _, execution := range executions {
		request, getErr := s.repo.GetRequest(ctx, execution.RequestID)
		if getErr != nil {
			return MessageReceipt{}, getErr
		}
		if request.WorkflowName == input.WorkflowID {
			matching = append(matching, execution)
		}
	}
	if len(matching) > 1 {
		return MessageReceipt{}, ErrConflict
	}
	if len(matching) == 1 {
		if _, err := s.handleReceive(ctx, matching[0].RequestID, matching[0].ExecutionID, input.Topic, input.Payload, "message:"+input.MessageID, input.MessageID); err != nil {
			return MessageReceipt{}, err
		}
		consumer := &MessageConsumer{RequestID: matching[0].RequestID, ExecutionID: matching[0].ExecutionID}
		return MessageReceipt{MessageID: input.MessageID, Status: "consumed", ExpiresAt: wanted.ExpiresAt, ConsumedBy: consumer}, nil
	}
	return inboxReceipt(stored), nil
}

func (message InboxMessage) ConsumedRequestIDOr(fallback string) string {
	if message.ConsumedRequestID != "" {
		return message.ConsumedRequestID
	}
	return fallback
}

func sameInboxMessage(existing, wanted InboxMessage) bool {
	return payloadEqual(existing.Payload, wanted.Payload) && existing.WorkflowID == wanted.WorkflowID && existing.RequestID == wanted.RequestID && existing.BusinessKey == wanted.BusinessKey && existing.Topic == wanted.Topic && existing.ExpiresAt.Sub(existing.ReceivedAt) == wanted.ExpiresAt.Sub(wanted.ReceivedAt)
}

func payloadEqual(left, right map[string]any) bool {
	if left == nil {
		left = map[string]any{}
	}
	if right == nil {
		right = map[string]any{}
	}
	leftJSON, leftErr := json.Marshal(left)
	rightJSON, rightErr := json.Marshal(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftJSON, rightJSON)
}

func inboxReceipt(message InboxMessage) MessageReceipt {
	receipt := MessageReceipt{MessageID: message.MessageID, Status: "pending", ExpiresAt: message.ExpiresAt}
	if message.ConsumedAt != nil {
		receipt.Status = "consumed"
		receipt.ConsumedBy = &MessageConsumer{RequestID: message.ConsumedRequestID, ExecutionID: message.ConsumedExecutionID}
	}
	return receipt
}

func (s *Service) HandleReceive(ctx context.Context, requestID, executionID, topic string, payload map[string]any, correlationID string) (Request, error) {
	return s.handleReceive(ctx, requestID, executionID, topic, payload, correlationID, "")
}

func (s *Service) HandleReceiveWithID(ctx context.Context, messageID, requestID, executionID, topic string, payload map[string]any, correlationID string) (Request, error) {
	messageID = strings.TrimSpace(messageID)
	if messageID == "" {
		return Request{}, ValidationErrors{Issues: []ValidationIssue{issue("missing_message_id", "messageId", "", "messageId is required", "provide a stable messageId")}}
	}
	request, err := s.repo.GetRequest(ctx, requestID)
	if err != nil {
		return Request{}, err
	}
	now := s.now()
	wanted := InboxMessage{WorkflowID: request.WorkflowName, MessageID: messageID, RequestID: requestID, Topic: topic, Payload: maps.Clone(payload), ReceivedAt: now, ExpiresAt: now.Add(defaultInboxMessageTTL)}
	stored, inserted, err := s.repo.StoreInboxMessage(ctx, wanted)
	if err != nil {
		return Request{}, err
	}
	if !inserted {
		if !sameInboxMessage(stored, wanted) {
			return Request{}, ErrConflict
		}
		return s.GetRequest(ctx, stored.ConsumedRequestIDOr(requestID))
	}
	return s.handleReceive(ctx, requestID, executionID, topic, payload, correlationID, messageID)
}

func (s *Service) handleReceive(ctx context.Context, requestID, executionID, topic string, payload map[string]any, correlationID, messageID string) (Request, error) {
	lock := s.lock(requestID)
	lock.Lock()
	defer lock.Unlock()

	request, err := s.repo.GetRequest(ctx, requestID)
	if err != nil {
		return Request{}, err
	}
	if request.Status == RequestStatusCancelled || request.Status == RequestStatusCompleted || request.Status == RequestStatusFailed {
		return Request{}, ErrInvalidReceiveState
	}
	version, err := s.workflowForRequest(ctx, request)
	if err != nil {
		return Request{}, err
	}
	events := make([]RequestEvent, 0)
	now := s.now()
	if err := s.applyReceive(ctx, &request, version, executionID, topic, payload, correlationID, now, &events); err != nil {
		return Request{}, err
	}
	request.Revision++
	request.UpdatedAt = now
	jobWrites := []ServiceJobWrite{}
	if messageID != "" {
		jobWrites = append(jobWrites, ServiceJobWrite{Kind: ServiceJobConsumeInbox, MessageID: messageID, ExecutionID: executionID, Now: now})
	}
	if err := s.repo.CommitRequestTransition(ctx, request, events, request.Revision-1, jobWrites); err != nil {
		return Request{}, err
	}
	return request, nil
}

func (s *Service) applyReceive(ctx context.Context, request *Request, version WorkflowSnapshot, executionID, topic string, payload map[string]any, correlationID string, now time.Time, events *[]RequestEvent) error {
	blockByID := version.Definition.BlockMap()
	for idx, execution := range request.ActiveExecutions {
		if execution.ExecutionID != executionID {
			continue
		}
		block := blockByID[execution.BlockID]
		if execution.Status != ExecutionStatusWaiting || !canAcceptMessage(block, execution, topic) {
			return ErrInvalidReceiveState
		}
		if err := ValidateUserContextMutations(payload); err != nil {
			return ValidationErrors{Issues: []ValidationIssue{issue("invalid_context_mutation", "payload", "", err.Error(), "use only non-system top-level keys")}}
		}
		if version.Definition.Semantics == "bpmn" {
			if err := applyHandlerOutputs(request, execution.ExecutionID, block.OutputMappings, payload); err != nil {
				return ValidationErrors{Issues: []ValidationIssue{issue("invalid_context_mutation", "payload", "", err.Error(), "use only non-system top-level keys")}}
			}
		} else {
			for key, value := range payload {
				if err := Set(request.Context, key, value); err != nil {
					return ValidationErrors{Issues: []ValidationIssue{issue("invalid_context_mutation", key, key, err.Error(), "use only non-system top-level keys")}}
				}
			}
		}
		request.ActiveExecutions[idx].Status = ExecutionStatusActive
		request.ActiveExecutions[idx].WaitingTopic = ""
		request.ActiveExecutions[idx].UpdatedAt = now
		blockState := request.Blocks[execution.BlockID]
		blockState.Status = BlockRuntimeStatusCompleted
		blockState.CompletedAt = new(now)
		blockState.WaitingTopic = ""
		request.Blocks[execution.BlockID] = blockState
		var next FlowEdgeSpec
		if block.Kind == BlockKindRace {
			next = FlowEdgeSpec{ID: execution.RaceEdgeID, From: block.ID, To: execution.RaceTarget, ArrivalID: execution.ArrivalID}
			cancelRaceSiblings(request, execution, now)
		} else if version.Definition.Semantics == "bpmn" {
			step := advanceStep{service: s, ctx: ctx, version: version, request: request, events: events, now: now}
			step.completeAndActivateFirstOutgoingFromCompletedBlock(idx, execution, block, workflow.EventTypeReceiveMessageAccepted, "receive topic accepted", func(edge FlowEdgeSpec) map[string]any {
				return workflow.NewEventPayload(workflow.PayloadTopic(topic), workflow.PayloadBlockID(block.ID), workflow.PayloadEdgeID(edge.ID), workflow.PayloadTo(edge.To))
			})
			return nil
		} else {
			var ok bool
			next, ok = firstOutgoing(block)
			if !ok {
				return ErrInvalidReceiveState
			}
		}
		activateExecution(request, idx, next.To, executionID, now)
		request.ActiveExecutions[idx].ArrivalID = next.ArrivalID
		*events = append(*events, newTransitionEvent(now, request.RequestID, executionID, workflow.EventTypeReceiveMessageAccepted, "receive topic accepted", workflow.NewEventPayload(workflow.PayloadTopic(topic)), correlationID))
		*events = append(*events, newTransitionEvent(now, request.RequestID, executionID, workflow.EventTypeStepActivated, fmt.Sprintf("block %s activated", next.To), workflow.NewEventPayload(workflow.PayloadBlockID(next.To), workflow.PayloadEdgeID(next.ID)), correlationID))
		return nil
	}
	return ErrInvalidReceiveState
}

func canAcceptMessage(block BlockSpec, execution ExecutionState, topic string) bool {
	if block.Kind == BlockKindReceive {
		return block.Topic == topic
	}
	return block.Kind == BlockKindRace && execution.WaitingTopic == topic && execution.RaceTarget != ""
}

func cancelRaceSiblings(request *Request, winner ExecutionState, now time.Time) {
	groupID := winner.RaceGroupID
	if groupID == "" {
		groupID = winner.ParentExecutionID
	}
	for idx := range request.ActiveExecutions {
		execution := request.ActiveExecutions[idx]
		if execution.ExecutionID == winner.ExecutionID {
			continue
		}
		if execution.BlockID == winner.BlockID && execution.RaceGroupID == groupID {
			request.ActiveExecutions[idx].Status = ExecutionStatusCancelled
			request.ActiveExecutions[idx].UpdatedAt = now
		}
	}
}
