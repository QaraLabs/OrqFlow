package runtime

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func (s *Service) CompleteTask(ctx context.Context, input TaskCompletionInput, correlationID string) (Request, error) {
	if input.TaskID == "" {
		return Request{}, ErrInvalidTaskState
	}
	if input.RequestID == "" {
		var findErr error
		input.RequestID, findErr = s.findTaskRequestID(ctx, input.TaskID)
		if findErr != nil {
			return Request{}, findErr
		}
	}
	lock := s.lock(input.RequestID)
	lock.Lock()
	defer lock.Unlock()

	request, err := s.repo.GetRequest(ctx, input.RequestID)
	if err != nil {
		return Request{}, err
	}
	if request.Status != RequestStatusActive {
		return Request{}, ErrInvalidTaskState
	}
	if input.ExpectedRevision != 0 && input.ExpectedRevision != request.Revision {
		return Request{}, ErrConflict
	}
	version, err := s.workflowForRequest(ctx, request)
	if err != nil {
		return Request{}, err
	}
	blockByID := version.Definition.BlockMap()
	now := s.now()
	events := make([]RequestEvent, 0, 2)
	for idx, execution := range request.ActiveExecutions {
		if execution.Status != ExecutionStatusWaiting || execution.TaskID != input.TaskID {
			continue
		}
		block := blockByID[execution.BlockID]
		if block.Kind != BlockKindTask {
			return Request{}, ErrInvalidTaskState
		}
		if input.Topic != "" && execution.TaskTopic != input.Topic {
			return Request{}, ErrInvalidTaskState
		}
		if version.Definition.Semantics != "bpmn" {
			if err := ValidateUserContextMutations(input.Output); err != nil {
				return Request{}, ValidationErrors{Issues: []ValidationIssue{issue("invalid_context_mutation", "output", "", err.Error(), "use only non-system top-level keys")}}
			}
		}
		if version.Definition.Semantics == "bpmn" {
			if err := applyHandlerOutputs(&request, execution.ExecutionID, block.OutputMappings, input.Output); err != nil {
				return Request{}, ValidationErrors{Issues: []ValidationIssue{issue("invalid_context_mutation", "output", "", err.Error(), "use only non-system top-level keys")}}
			}
		} else {
			for key, value := range input.Output {
				if err := Set(request.Context, key, value); err != nil {
					return Request{}, ValidationErrors{Issues: []ValidationIssue{issue("invalid_context_mutation", key, key, err.Error(), "use only non-system top-level keys")}}
				}
			}
		}
		current := request.Blocks[execution.BlockID]
		current.Status = BlockRuntimeStatusCompleted
		current.CompletedAt = new(now)
		current.TaskID = ""
		current.TaskTopic = ""
		request.Blocks[execution.BlockID] = current
		if version.Definition.Semantics == "bpmn" {
			events = append(events, newTransitionEvent(now, request.RequestID, execution.ExecutionID, workflow.EventTypeTaskCompleted, "task completed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTaskID(input.TaskID), workflow.PayloadTopic(execution.TaskTopic)), correlationID))
			step := advanceStep{service: s, ctx: ctx, version: version, request: &request, events: &events, now: now}
			step.completeAndActivateFirstOutgoingFromCompletedBlock(idx, execution, block, workflow.EventTypeStepActivated, "task continuation activated", func(next FlowEdgeSpec) map[string]any {
				return workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTaskID(input.TaskID), workflow.PayloadTopic(execution.TaskTopic), workflow.PayloadEdgeID(next.ID), workflow.PayloadTo(next.To))
			})
			request.Revision++
			request.UpdatedAt = now
			if err := s.repo.UpdateRequest(ctx, request, events, request.Revision-1); err != nil {
				return Request{}, err
			}
			return request, nil
		}
		next, ok := firstOutgoing(block)
		if !ok {
			return Request{}, ErrInvalidTaskState
		}
		activateExecution(&request, idx, next.To, execution.ExecutionID, now)
		request.ActiveExecutions[idx].ArrivalID = next.ArrivalID
		events = append(events, newTransitionEvent(now, request.RequestID, execution.ExecutionID, workflow.EventTypeTaskCompleted, "task completed", workflow.NewEventPayload(workflow.PayloadBlockID(block.ID), workflow.PayloadTaskID(input.TaskID), workflow.PayloadTopic(execution.TaskTopic)), correlationID))
		events = append(events, newTransitionEvent(now, request.RequestID, execution.ExecutionID, workflow.EventTypeStepActivated, fmt.Sprintf("block %s activated", next.To), workflow.NewEventPayload(workflow.PayloadBlockID(next.To), workflow.PayloadEdgeID(next.ID)), correlationID))
		request.Revision++
		request.UpdatedAt = now
		if err := s.repo.UpdateRequest(ctx, request, events, request.Revision-1); err != nil {
			return Request{}, err
		}
		return request, nil
	}
	return Request{}, ErrInvalidTaskState
}

func (s *Service) ListTasks(ctx context.Context, workflowID string, page, pageSize int) (workflow.TaskListPage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 50
	}
	if pageSize > 200 {
		pageSize = 200
	}
	const scanSize = 500
	all := make([]workflow.TaskListItem, 0)
	for offset := 0; ; offset += scanSize {
		ids, _, err := s.repo.TaskRequestIDs(ctx, workflowID, offset, scanSize)
		if err != nil {
			return workflow.TaskListPage{}, err
		}
		for _, id := range ids {
			request, err := s.repo.GetRequest(ctx, id)
			if err != nil {
				return workflow.TaskListPage{}, err
			}
			if request.Status != RequestStatusActive {
				continue
			}
			snapshot, err := s.workflowForRequest(ctx, request)
			if err != nil {
				return workflow.TaskListPage{}, err
			}
			blocks := snapshot.Definition.BlockMap()
			for _, execution := range request.ActiveExecutions {
				if execution.Status != ExecutionStatusWaiting || execution.TaskID == "" {
					continue
				}
				block := blocks[execution.BlockID]
				item := workflow.TaskListItem{TaskID: execution.TaskID, RequestID: request.RequestID, ExecutionID: execution.ExecutionID, WorkflowID: request.WorkflowName, WorkflowSnapshotID: request.WorkflowSnapshotID, BlockID: execution.BlockID, Topic: execution.TaskTopic, Title: block.Title, Assignee: execution.Assignee, Revision: request.Revision}
				if metadata := execution.HumanTask; metadata != nil {
					item.CandidateUsers = append([]string(nil), metadata.CandidateUsers...)
					item.CandidateGroups = append([]string(nil), metadata.CandidateGroups...)
					item.FormKey = metadata.FormKey
					item.DueAt = metadata.DueAt
					item.FollowUpAt = metadata.FollowUpAt
				}
				all = append(all, item)
			}
		}
		if len(ids) < scanSize {
			break
		}
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].RequestID == all[j].RequestID {
			return all[i].ExecutionID < all[j].ExecutionID
		}
		return all[i].RequestID < all[j].RequestID
	})
	total := len(all)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return workflow.TaskListPage{Items: all[start:end], Total: total, Page: page, PageSize: pageSize}, nil
}

func (s *Service) ClaimTask(ctx context.Context, input workflow.TaskClaimInput, correlationID string) (Request, error) {
	if input.TaskID == "" {
		return Request{}, ErrInvalidTaskState
	}
	requestID, err := s.findTaskRequestID(ctx, input.TaskID)
	if err != nil {
		return Request{}, err
	}
	lock := s.lock(requestID)
	lock.Lock()
	defer lock.Unlock()
	request, err := s.repo.GetRequest(ctx, requestID)
	if err != nil {
		return Request{}, err
	}
	if input.ExpectedRevision == 0 || input.ExpectedRevision != request.Revision {
		return Request{}, ErrConflict
	}
	for i := range request.ActiveExecutions {
		execution := &request.ActiveExecutions[i]
		if execution.Status != ExecutionStatusWaiting || execution.TaskID != input.TaskID {
			continue
		}
		execution.Assignee = input.Assignee
		now := s.now()
		expected := request.Revision
		request.Revision++
		request.UpdatedAt = now
		event := newTransitionEvent(now, request.RequestID, execution.ExecutionID, workflow.EventTypeTaskClaimed, "task assignment updated", map[string]any{"taskId": input.TaskID, "assignee": input.Assignee}, correlationID)
		if err := s.repo.UpdateRequest(ctx, request, []RequestEvent{event}, expected); err != nil {
			return Request{}, err
		}
		return request, nil
	}
	return Request{}, ErrInvalidTaskState
}

func (s *Service) findTaskRequestID(ctx context.Context, taskID string) (string, error) {
	const scanSize = 500
	for offset := 0; ; offset += scanSize {
		ids, _, err := s.repo.TaskRequestIDs(ctx, "", offset, scanSize)
		if err != nil {
			return "", err
		}
		for _, id := range ids {
			request, err := s.repo.GetRequest(ctx, id)
			if err != nil {
				return "", err
			}
			for _, execution := range request.ActiveExecutions {
				if execution.Status == ExecutionStatusWaiting && execution.TaskID == taskID {
					return id, nil
				}
			}
		}
		if len(ids) < scanSize {
			break
		}
	}
	return "", ErrInvalidTaskState
}

func splitTaskCandidates(value string) []string {
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ';' })
	filtered := parts[:0]
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			filtered = append(filtered, part)
		}
	}
	return filtered
}
