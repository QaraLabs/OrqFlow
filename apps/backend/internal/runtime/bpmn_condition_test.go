package runtime

import (
	"context"
	"testing"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func conditionalCatchDefinition(expression string) WorkflowDefinition {
	return WorkflowDefinition{
		Name:      "ConditionCatchFlow",
		Semantics: "bpmn",
		Entry:     EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "catch")}},
			{ID: "catch", Kind: BlockKindTimer, ThrowKind: "conditionCatch", ThrowCode: expression, Outgoing: []FlowEdgeSpec{edge("catch", "done")}},
			{ID: "done", Kind: BlockKindFinish},
		},
	}
}

func TestBPMNConditionalCatchWaitsForVariableUpdateThenResumes(t *testing.T) {
	ctx := context.Background()
	definition := conditionalCatchDefinition("ready == true")
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{"ready": false}, "create")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil || waiting.ActiveExecutions[0].Status != ExecutionStatusWaiting || waiting.ActiveExecutions[0].WakeUpAt != nil {
		t.Fatalf("false condition should wait without a timer: request=%+v err=%v", waiting, err)
	}
	claimed, err := service.AdvanceAllWithCount(ctx)
	if err != nil || claimed != 0 {
		t.Fatalf("conditional catch should not busy-loop in the worker queue: claimed=%d err=%v", claimed, err)
	}
	updated, err := service.UpdateVariables(ctx, request.RequestID, workflow.UpdateVariablesInput{Set: map[string]any{"ready": true}}, "update")
	if err != nil || updated.ActiveExecutions[0].BlockID != "done" || updated.ActiveExecutions[0].Status != ExecutionStatusActive {
		t.Fatalf("true condition did not resume catch: request=%+v err=%v", updated, err)
	}
	if !hasEvent(repo.events, workflow.EventTypeConditionMatched) {
		t.Fatalf("expected condition matched event, got %+v", repo.events)
	}
}

func TestBPMNConditionalCatchInitiallyTrueCompletesImmediately(t *testing.T) {
	ctx := context.Background()
	definition := conditionalCatchDefinition("ready == true")
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{"ready": true}, "create")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	got, err := service.GetRequest(ctx, request.RequestID)
	if err != nil || got.ActiveExecutions[0].BlockID != "done" {
		t.Fatalf("initially true catch did not pass: request=%+v err=%v", got, err)
	}
}

func TestBPMNConditionalCatchExpressionErrorCreatesIncident(t *testing.T) {
	ctx := context.Background()
	definition := conditionalCatchDefinition("ready ==")
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{"ready": false}, "create")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	got, err := service.GetRequest(ctx, request.RequestID)
	if err != nil || got.Status != RequestStatusIncidentRestartable || got.Incident == nil || got.Incident.BlockID != "catch" {
		t.Fatalf("invalid expression should create a controlled incident: request=%+v err=%v", got, err)
	}
}
