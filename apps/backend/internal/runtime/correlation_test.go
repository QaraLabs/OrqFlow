package runtime

import (
	"context"
	"testing"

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
