package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestCorrelateMessageByBusinessKey(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{Name: "Correlation", Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}}, Blocks: []workflow.BlockSpec{
		{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "callback")}},
		{ID: "callback", Kind: workflow.BlockKindReceive, Topic: "decision", Outgoing: []workflow.FlowEdgeSpec{edge("callback", "done")}},
		{ID: "done", Kind: workflow.BlockKindFinish},
	}}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequestWithBusinessKey(ctx, definition.Name, map[string]any{}, "application-42", "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	correlated, err := service.CorrelateMessage(ctx, "", "application-42", "decision", map[string]any{"approved": true}, "callback")
	if err != nil {
		t.Fatal(err)
	}
	if correlated.Context["approved"] != true || correlated.ActiveExecutions[0].BlockID != "done" {
		t.Fatalf("unexpected correlated request: %+v", correlated)
	}
}

func TestPublishMessagePersistsBeforeWaitAndConsumesExactlyOnce(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{Name: "InboxFlow", Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}}, Blocks: []workflow.BlockSpec{
		{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "callback")}},
		{ID: "callback", Kind: workflow.BlockKindReceive, Topic: "decision", Outgoing: []workflow.FlowEdgeSpec{edge("callback", "done")}},
		{ID: "done", Kind: workflow.BlockKindFinish},
	}}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequestWithBusinessKey(ctx, definition.Name, map[string]any{}, "application-42", "create")
	if err != nil {
		t.Fatal(err)
	}
	input := PublishMessageInput{WorkflowID: definition.Name, BusinessKey: request.BusinessKey, MessageID: "message-1", Topic: "decision", Payload: map[string]any{"approved": true}, TTL: time.Hour}
	receipt, err := service.PublishMessage(ctx, input)
	if err != nil || receipt.Status != "pending" {
		t.Fatalf("message should be durably pending before wait: receipt=%+v err=%v", receipt, err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	for i := 0; i < 2; i++ {
		if err := service.AdvanceAll(ctx); err != nil {
			t.Fatal(err)
		}
	}
	completed, err := service.GetRequest(ctx, request.RequestID)
	if err != nil || completed.Status != workflow.RequestStatusCompleted || completed.Context["approved"] != true {
		t.Fatalf("pending inbox message did not resume and complete request: request=%+v err=%v", completed, err)
	}
	duplicate, err := service.PublishMessage(ctx, input)
	if err != nil || duplicate.Status != "consumed" || duplicate.ConsumedBy == nil || duplicate.ConsumedBy.RequestID != request.RequestID {
		t.Fatalf("identical delivery should return original consumed receipt: receipt=%+v err=%v", duplicate, err)
	}
	input.Payload = map[string]any{"approved": false}
	if _, err := service.PublishMessage(ctx, input); !errors.Is(err, ErrConflict) {
		t.Fatalf("reused messageId with different payload should conflict, got %v", err)
	}
}

func TestInboxMessageExpiresUsingServiceClock(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{Name: "InboxExpiry", Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}}, Blocks: []workflow.BlockSpec{{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "done")}}, {ID: "done", Kind: workflow.BlockKindFinish}}}
	repo := newBenchmarkRepo(t, definition)
	now := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
	service := NewServiceWithClock(repo, func() time.Time { return now })
	if _, err := service.PublishMessage(ctx, PublishMessageInput{WorkflowID: definition.Name, BusinessKey: "key", MessageID: "expires", Topic: "later", Payload: map[string]any{}, TTL: time.Second}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Second)
	if _, err := repo.PendingInboxMessage(ctx, definition.Name, "", "key", "later", now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired message remained pending: err=%v", err)
	}
}

func TestReceiverIdempotencyKeyBecomesBusinessKeyAndDeduplicates(t *testing.T) {
	ctx := context.Background()
	definition := benchmarkDefinition()
	definition.Entry.IdempotencyKey = "customer_id"
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)

	first, err := service.CreateWorkflowRequest(ctx, definition.Name, benchmarkPayload("customer-1"), "first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.CreateWorkflowRequest(ctx, definition.Name, benchmarkPayload("customer-1"), "retry")
	if err != nil {
		t.Fatal(err)
	}
	if first.BusinessKey != "customer-1" || second.RequestID != first.RequestID {
		t.Fatalf("first=%+v second=%+v", first, second)
	}
	if _, err := service.CreateWorkflowRequestWithBusinessKey(ctx, definition.Name, benchmarkPayload("customer-2"), "different", "mismatch"); err == nil {
		t.Fatal("expected mismatched explicit business key to fail")
	}
}

func TestUpdateVariablesChecksRevision(t *testing.T) {
	ctx := context.Background()
	repo := newBenchmarkRepo(t, benchmarkDefinition())
	service := NewService(repo)
	payload := benchmarkPayload("customer-1")
	payload["state"] = "new"
	request, err := service.CreateWorkflowRequest(ctx, "BenchmarkFlow", payload, "create")
	if err != nil {
		t.Fatal(err)
	}
	updated, err := service.UpdateVariables(ctx, request.RequestID, workflow.UpdateVariablesInput{ExpectedRevision: request.Revision, Set: map[string]any{"state": "rejected"}}, "update")
	if err != nil || updated.Context["state"] != "rejected" {
		t.Fatalf("update variables: request=%+v err=%v", updated, err)
	}
	if _, err := service.UpdateVariables(ctx, request.RequestID, workflow.UpdateVariablesInput{ExpectedRevision: request.Revision, Set: map[string]any{"state": "stale"}}, "stale"); err != ErrConflict {
		t.Fatalf("expected conflict, got %v", err)
	}
}
