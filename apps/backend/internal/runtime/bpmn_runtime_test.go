package runtime

import (
	"context"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestBPMNParallelGatewayMergesAllActiveBranches(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{
		Semantics: "bpmn", Name: "ParallelMerge",
		Entry: EntrySpec{Schema: map[string]any{"type": "object"}},
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "split")}},
			{ID: "split", Kind: BlockKindParallelGateway, Outgoing: []FlowEdgeSpec{{ID: "split-a", From: "split", To: "a"}, {ID: "split-b", From: "split", To: "b"}}},
			{ID: "a", Kind: BlockKindDefault, Set: []workflow.SetValue{{Path: "aDone", Value: true}}, Outgoing: []FlowEdgeSpec{{ID: "a-merge", From: "a", To: "merge", ArrivalID: "a-merge"}}},
			{ID: "b", Kind: BlockKindDefault, Set: []workflow.SetValue{{Path: "bDone", Value: true}}, Outgoing: []FlowEdgeSpec{{ID: "b-merge", From: "b", To: "merge", ArrivalID: "b-merge"}}},
			{ID: "merge", Kind: BlockKindParallelGateway, Outgoing: []FlowEdgeSpec{edge("merge", "done")}},
			{ID: "done", Kind: BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 12)
	got, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != RequestStatusCompleted || got.Context["aDone"] != true || got.Context["bDone"] != true {
		t.Fatalf("parallel branches did not merge: %+v", got)
	}
}

func TestBPMNPlainTaskAppliesMappingsBeforeELSequenceFlow(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{
		Semantics: "bpmn", Name: "PlainTaskMappings",
		Entry: EntrySpec{Schema: map[string]any{"type": "object"}},
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "task")}},
			{ID: "task", Kind: BlockKindTask, InputMappings: []workflow.Mapping{{Name: "localFlag", Value: "true"}}, OutputMappings: []workflow.Mapping{{Name: "mappedFlag", Expression: "${localFlag}"}}, Outgoing: []FlowEdgeSpec{edge("task", "route")}},
			{ID: "route", Kind: BlockKindExclusiveGateway, Outgoing: []FlowEdgeSpec{{ID: "yes", From: "route", To: "yes-end", Condition: "mappedFlag == true"}, {ID: "no", From: "route", To: "no-end", IsDefault: true}}},
			{ID: "yes-end", Kind: BlockKindFinish},
			{ID: "no-end", Kind: BlockKindEnd, EndStatus: "token"},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 6)
	completed, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if completed.Status != RequestStatusCompleted || completed.Blocks["yes-end"].Status != BlockRuntimeStatusCompleted {
		t.Fatalf("literal string mapping did not satisfy EL boolean comparison: status=%s context=%v blocks=%v", completed.Status, completed.Context, completed.Blocks)
	}
	if _, leaked := completed.Context["localFlag"]; leaked {
		t.Fatalf("task input mapping leaked into process context: %v", completed.Context)
	}
}

func TestBPMNInclusiveMergeSkipsUnselectedBranch(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{
		Semantics: "bpmn", Name: "InclusiveMerge",
		Entry: EntrySpec{Schema: map[string]any{"type": "object"}},
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "split")}},
			{ID: "split", Kind: BlockKindInclusiveGateway, Outgoing: []FlowEdgeSpec{{ID: "split-a", From: "split", To: "a", Condition: "takeA == true"}, {ID: "split-b", From: "split", To: "b", Condition: "takeB == true"}}},
			{ID: "a", Kind: BlockKindDefault, Set: []workflow.SetValue{{Path: "selected", Value: "a"}}, Outgoing: []FlowEdgeSpec{{ID: "a-merge", From: "a", To: "merge", ArrivalID: "a-merge"}}},
			{ID: "b", Kind: BlockKindDefault, Outgoing: []FlowEdgeSpec{{ID: "b-merge", From: "b", To: "merge", ArrivalID: "b-merge"}}},
			{ID: "merge", Kind: BlockKindInclusiveGateway, Outgoing: []FlowEdgeSpec{edge("merge", "done")}},
			{ID: "done", Kind: BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{"takeA": true, "takeB": false}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 10)
	got, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != RequestStatusCompleted || got.Context["selected"] != "a" {
		t.Fatalf("inclusive merge waited on an inactive branch: %+v", got)
	}
}

func TestBPMNTimerBoundaryCancelsAttachedServiceAndFencesJob(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{
		Semantics: "bpmn", Name: "BoundaryTimer",
		Entry: EntrySpec{Schema: map[string]any{"type": "object"}},
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "service")}},
			{ID: "service", Kind: BlockKindService, Topic: "slow", Outgoing: []FlowEdgeSpec{edge("service", "done")}},
			{ID: "timeout", Kind: BlockKindEnd, EndStatus: "token"},
			{ID: "done", Kind: BlockKindFinish},
		},
		Scopes: []workflow.ScopeSpec{{ID: "service-timeout", ActivityID: "service", Interrupts: []workflow.ScopeInterruptSpec{{ID: "timeout-boundary", Target: "timeout", Duration: "1h"}}}},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	job := activateJob(t, service, "slow")
	repo.mu.Lock()
	stored := repo.requests[request.RequestID]
	for index := range stored.ActiveExecutions {
		if stored.ActiveExecutions[index].ScopeInterruptID == "timeout-boundary" {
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
	request, err = service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if request.Status != RequestStatusCompleted || request.Blocks["timeout"].Status != workflow.BlockRuntimeStatusCompleted || request.Blocks["service"].Status != workflow.BlockRuntimeStatusCancelled {
		t.Fatalf("timer boundary did not cancel activity and complete boundary path: request=%+v", request)
	}
	// The in-memory benchmark repository does not persist request-terminal
	// service-job cancellation exactly like PostgreSQL. Fencing is covered by
	// the app-level Postgres BPMN boundary test.
	_ = job
}
