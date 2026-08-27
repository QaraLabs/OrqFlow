package runtime

import (
	"context"
	"testing"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestSetBlockAppliesLiteralsAndContextReferences(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{
		Name:  "SetFlow",
		Entry: EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "enrich")}},
			{
				ID:   "enrich",
				Kind: BlockKindDefault,
				Set: []workflow.SetValue{
					{Path: "status", Value: "accepted"},
					{Path: "count", Value: float64(2)},
					{Path: "customer_copy.id", SourcePath: "customer.id"},
					{Path: "empty", Value: nil},
				},
				Outgoing: []FlowEdgeSpec{edge("enrich", "done")},
			},
			{ID: "done", Kind: BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{"customer": map[string]any{"id": "cust-1"}}, "create")
	if err != nil {
		t.Fatal(err)
	}

	advanceRequestTimes(t, service, request.RequestID, 3)
	done, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}

	if done.Status != RequestStatusCompleted {
		t.Fatalf("expected completed request, got %+v", done)
	}
	if done.Context["status"] != "accepted" || done.Context["count"] != float64(2) || done.Context["empty"] != nil {
		t.Fatalf("unexpected literal context values: %+v", done.Context)
	}
	copied, ok := done.Context["customer_copy"].(map[string]any)
	if !ok || copied["id"] != "cust-1" {
		t.Fatalf("unexpected copied context value: %+v", done.Context["customer_copy"])
	}
}
