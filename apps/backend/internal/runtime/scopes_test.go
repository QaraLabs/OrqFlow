package runtime

import (
	"context"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestScopeTimerInterruptCancelsMembersAndIgnoresStaleJob(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{
		Name:  "ScopedWork",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "fork")}},
			{ID: "fork", Kind: workflow.BlockKindFork, Outgoing: []workflow.FlowEdgeSpec{edge("fork", "remote"), edge("fork", "review")}},
			{ID: "remote", Kind: workflow.BlockKindService, Topic: "remote", Outgoing: []workflow.FlowEdgeSpec{edge("remote", "done")}},
			{ID: "review", Kind: workflow.BlockKindTask, Task: "Review", Outgoing: []workflow.FlowEdgeSpec{edge("review", "done")}},
			{ID: "timeout-handler", Kind: workflow.BlockKindTask, Task: "HandleTimeout", Outgoing: []workflow.FlowEdgeSpec{edge("timeout-handler", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
		Scopes: []workflow.ScopeSpec{{ID: "work", Blocks: []string{"remote", "review"}, Interrupts: []workflow.ScopeInterruptSpec{{ID: "expired", Target: "timeout-handler", Duration: "${scope_timeout}"}}}},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{"scope_timeout": "P10D"}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 3)
	job := activateJob(t, service, "remote")

	repo.mu.Lock()
	stored := repo.requests[request.RequestID]
	for index := range stored.ActiveExecutions {
		if stored.ActiveExecutions[index].ScopeInterruptID == "expired" {
			past := time.Now().Add(-time.Second)
			stored.ActiveExecutions[index].WakeUpAt = &past
		}
	}
	repo.requests[request.RequestID] = stored
	repo.syncExecutions(stored)
	repo.mu.Unlock()

	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	interrupted, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if len(interrupted.ActiveExecutions) != 1 || interrupted.ActiveExecutions[0].BlockID != "timeout-handler" {
		t.Fatalf("expected exactly one interrupt target, got %+v", interrupted.ActiveExecutions)
	}
	if interrupted.Blocks["remote"].Status != workflow.BlockRuntimeStatusCancelled || interrupted.Blocks["review"].Status != workflow.BlockRuntimeStatusCancelled {
		t.Fatalf("scope members were not cancelled: %+v", interrupted.Blocks)
	}
	if _, err := service.CompleteJob(ctx, job.IdempotencyKey, workflow.CompleteJobInput{LeaseToken: job.LeaseToken, Output: map[string]any{"stale": true}}); err != workflow.ErrConflict {
		t.Fatalf("stale scoped job completion must be fenced, got %v", err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	afterStale, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := afterStale.Context["stale"]; ok {
		t.Fatalf("cancelled scope job mutated context: %+v", afterStale.Context)
	}
}

func TestScopeConditionInterruptsAfterVariablesAdvance(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{
		Name:  "ConditionalScope",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "review")}},
			{ID: "review", Kind: workflow.BlockKindTask, Task: "Review", Outgoing: []workflow.FlowEdgeSpec{edge("review", "done")}},
			{ID: "cancelled", Kind: workflow.BlockKindEnd, EndStatus: "cancel"},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
		Scopes: []workflow.ScopeSpec{{ID: "approval", Blocks: []string{"review"}, Interrupts: []workflow.ScopeInterruptSpec{{ID: "cancel", Target: "cancelled", Condition: "cancel_requested == true"}}}},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{"cancel_requested": false}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateVariables(ctx, request.RequestID, workflow.UpdateVariablesInput{ExpectedRevision: waiting.Revision, Set: map[string]any{"cancel_requested": true}}, "update"); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	interrupted, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if interrupted.Status != workflow.RequestStatusCancelled {
		t.Fatalf("condition did not interrupt scope: %+v", interrupted)
	}
	interrupts := 0
	for _, event := range repo.events {
		if event.Type == string(workflow.EventTypeScopeInterrupted) {
			interrupts++
		}
	}
	if interrupts != 1 {
		t.Fatalf("expected one interrupt event, got %d", interrupts)
	}
}

func TestScopeCompletionDisarmsTimer(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{
		Name:  "CompletedScope",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "inside")}},
			{ID: "inside", Kind: workflow.BlockKindDefault, Set: []workflow.SetValue{{Path: "passed", Value: true}}, Outgoing: []workflow.FlowEdgeSpec{edge("inside", "outside")}},
			{ID: "outside", Kind: workflow.BlockKindTask, Task: "Outside", Outgoing: []workflow.FlowEdgeSpec{edge("outside", "done")}},
			{ID: "expired", Kind: workflow.BlockKindEnd, EndStatus: "cancel"},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
		Scopes: []workflow.ScopeSpec{{ID: "short", Blocks: []string{"inside"}, Interrupts: []workflow.ScopeInterruptSpec{{ID: "timer", Target: "expired", Duration: "1h"}}}},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	completed, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if len(completed.ActiveExecutions) != 1 || completed.ActiveExecutions[0].BlockID != "outside" || completed.ActiveExecutions[0].ScopeInterruptID != "" {
		t.Fatalf("scope timer was not disarmed: %+v", completed.ActiveExecutions)
	}
}
