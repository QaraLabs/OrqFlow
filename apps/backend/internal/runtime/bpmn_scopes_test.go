package runtime

import (
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

func TestBPMNNonInterruptingBoundaryPreservesAttachedExecution(t *testing.T) {
	now := time.Now().UTC()
	definition := WorkflowDefinition{Semantics: "bpmn", Blocks: []BlockSpec{{ID: "worker", Kind: BlockKindService}}}
	attachment := ExecutionState{ExecutionID: "worker-run", BlockID: "worker", Status: ExecutionStatusWaiting, WaitingTopic: "work"}
	watcher := ExecutionState{ExecutionID: "watcher", ParentExecutionID: attachment.ExecutionID, ScopeID: "worker-scope", ScopeInterruptID: "boundary", Status: ExecutionStatusWaiting}
	request := Request{
		RequestID:        "request",
		ActiveExecutions: []ExecutionState{attachment, watcher},
		Blocks:           map[string]BlockState{"worker": {BlockID: "worker", Status: BlockRuntimeStatusWaiting, ExecutionID: attachment.ExecutionID, WaitingTopic: "work"}},
	}
	events := []RequestEvent{}
	step := advanceStep{version: WorkflowSnapshot{Definition: definition}, request: &request, events: &events, now: now}
	scope := workflow.ScopeSpec{ID: "worker-scope", ActivityID: "worker"}
	interrupt := workflow.ScopeInterruptSpec{ID: "boundary", Target: "handler", NonInterrupting: true}
	step.interruptActivityScope(scope, interrupt, watcher, attachment)

	if got := request.ActiveExecutions[0]; got.Status != ExecutionStatusWaiting || got.WaitingTopic != "work" {
		t.Fatalf("non-interrupting boundary changed attached execution: %+v", got)
	}
	if got := request.Blocks["worker"]; got.Status != BlockRuntimeStatusWaiting || got.WaitingTopic != "work" {
		t.Fatalf("non-interrupting boundary changed attached block state: %+v", got)
	}
	if request.ActiveExecutions[1].Status != ExecutionStatusCancelled {
		t.Fatalf("boundary watcher remains live after triggering: %+v", request.ActiveExecutions[1])
	}
	if len(request.ActiveExecutions) != 3 || request.ActiveExecutions[2].BlockID != "handler" || !isLiveExecution(request.ActiveExecutions[2]) {
		t.Fatalf("boundary path was not activated alongside attached execution: %+v", request.ActiveExecutions)
	}
}

func TestBPMNActivityThrowUsesNearestBoundaryRegardlessOfScopeOrder(t *testing.T) {
	definition := nestedBoundaryDefinition()
	reordered := definition
	reordered.Scopes = append([]workflow.ScopeSpec(nil), definition.Scopes...)
	reordered.Scopes[0], reordered.Scopes[1] = reordered.Scopes[1], reordered.Scopes[0]
	hash, err := orqgraph.Hash(definition)
	if err != nil {
		t.Fatalf("Hash(definition): %v", err)
	}
	reorderedHash, err := orqgraph.Hash(reordered)
	if err != nil {
		t.Fatalf("Hash(reordered): %v", err)
	}
	if hash != reorderedHash {
		t.Fatalf("scope order changed semantic graph hash: %s != %s", hash, reorderedHash)
	}

	for _, current := range []WorkflowDefinition{definition, reordered} {
		request := Request{RequestID: "request", ActiveExecutions: []ExecutionState{
			{ExecutionID: "outer-run", BlockID: "outer", Status: ExecutionStatusWaiting},
			{ExecutionID: "worker-run", ParentExecutionID: "outer-run", ScopeExecutionID: "outer-run", BlockID: "worker", Status: ExecutionStatusCompleted, ThrowKind: "error", ThrowCode: "DECLINED"},
		}, Blocks: map[string]BlockState{}}
		events := []RequestEvent{}
		step := advanceStep{version: WorkflowSnapshot{Definition: current}, request: &request, events: &events, now: time.Now().UTC()}
		if !step.reconcileActivityThrows() {
			t.Fatal("expected matching error boundary to fire")
		}
		if request.ActiveExecutions[0].Status != ExecutionStatusWaiting {
			t.Fatalf("outer subprocess was interrupted before the closer boundary: %+v", request.ActiveExecutions[0])
		}
		foundInner := false
		foundOuter := false
		for _, execution := range request.ActiveExecutions {
			foundInner = foundInner || execution.BlockID == "inner-boundary" && isLiveExecution(execution)
			foundOuter = foundOuter || execution.BlockID == "outer-boundary" && isLiveExecution(execution)
		}
		if !foundInner || foundOuter {
			t.Fatalf("scope order changed closest-boundary selection: %+v", request.ActiveExecutions)
		}
	}
}

func TestBPMNActivityBoundaryWatchersArePerActivation(t *testing.T) {
	now := time.Now().UTC()
	definition := WorkflowDefinition{Semantics: "bpmn", Blocks: []BlockSpec{{ID: "worker", Kind: BlockKindService}}}
	scope := workflow.ScopeSpec{ID: "worker-scope", ActivityID: "worker", Interrupts: []workflow.ScopeInterruptSpec{{ID: "timer", Target: "handler", Duration: "1h"}}}
	request := Request{RequestID: "request", Context: map[string]any{}, ActiveExecutions: []ExecutionState{
		{ExecutionID: "first", BlockID: "worker", Status: ExecutionStatusWaiting},
		{ExecutionID: "second", BlockID: "worker", Status: ExecutionStatusWaiting},
	}}
	events := []RequestEvent{}
	step := advanceStep{version: WorkflowSnapshot{Definition: definition}, request: &request, events: &events, now: now}
	if !step.reconcileActivityScope(scope) {
		t.Fatal("expected boundary watchers to be armed")
	}
	if step.reconcileActivityScope(scope) {
		t.Fatal("existing boundary watchers should not be duplicated or changed")
	}
	watchers := map[string]int{}
	for _, execution := range request.ActiveExecutions {
		if execution.ScopeID == scope.ID && execution.ScopeInterruptID == "timer" && isLiveExecution(execution) {
			watchers[execution.ParentExecutionID]++
		}
	}
	if len(watchers) != 2 || watchers["first"] != 1 || watchers["second"] != 1 {
		t.Fatalf("boundary watchers were not independently keyed by activation: %+v", watchers)
	}
}

func TestBPMNActivityBoundaryConditionUsesActivityVariableView(t *testing.T) {
	now := time.Now().UTC()
	definition := WorkflowDefinition{Semantics: "bpmn", Blocks: []BlockSpec{{ID: "worker", Kind: BlockKindService}}}
	scope := workflow.ScopeSpec{ID: "worker-scope", ActivityID: "worker", Interrupts: []workflow.ScopeInterruptSpec{{ID: "boundary", Target: "handler", Condition: "approved == true"}}}
	request := Request{
		RequestID:        "request",
		Context:          map[string]any{"approved": false},
		ActiveExecutions: []ExecutionState{{ExecutionID: "worker-run", BlockID: "worker", Status: ExecutionStatusWaiting, ActivityVariables: map[string]any{"approved": true}}},
		Blocks:           map[string]BlockState{"worker": {BlockID: "worker", Status: BlockRuntimeStatusWaiting, ExecutionID: "worker-run"}},
	}
	events := []RequestEvent{}
	step := advanceStep{version: WorkflowSnapshot{Definition: definition}, request: &request, events: &events, now: now}
	if !step.reconcileActivityScope(scope) {
		t.Fatal("expected boundary condition to trigger from activity-local variable")
	}
	if request.ActiveExecutions[0].Status != ExecutionStatusCancelled {
		t.Fatalf("condition boundary did not interrupt the activity: %+v", request.ActiveExecutions[0])
	}
	foundTarget := false
	for _, execution := range request.ActiveExecutions {
		foundTarget = foundTarget || execution.BlockID == "handler" && isLiveExecution(execution)
	}
	if !foundTarget {
		t.Fatalf("condition boundary target was not activated: %+v", request.ActiveExecutions)
	}
}

func nestedBoundaryDefinition() WorkflowDefinition {
	return WorkflowDefinition{
		SchemaVersion: orqgraph.SchemaVersion,
		Semantics:     "bpmn",
		Name:          "NestedBoundary",
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{{ID: "e1", From: "start", To: "outer"}}},
			{ID: "outer", Kind: BlockKindSubprocess, ChildStart: "outer-start", Outgoing: []FlowEdgeSpec{{ID: "e2", From: "outer", To: "done"}}},
			{ID: "outer-start", ParentID: "outer", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{{ID: "e3", From: "outer-start", To: "worker"}}},
			{ID: "worker", ParentID: "outer", Kind: BlockKindService, Topic: "work", Outgoing: []FlowEdgeSpec{{ID: "e4", From: "worker", To: "inner-end"}}},
			{ID: "inner-end", ParentID: "outer", Kind: BlockKindEnd, EndStatus: "token"},
			{ID: "done", Kind: BlockKindFinish},
			{ID: "outer-boundary", SourceKind: "boundaryEvent", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{{ID: "e5", From: "outer-boundary", To: "outer-handled"}}},
			{ID: "outer-handled", Kind: BlockKindFinish},
			{ID: "inner-boundary", ParentID: "outer", SourceKind: "boundaryEvent", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{{ID: "e6", From: "inner-boundary", To: "inner-handled"}}},
			{ID: "inner-handled", ParentID: "outer", Kind: BlockKindEnd, EndStatus: "token"},
		},
		Scopes: []workflow.ScopeSpec{
			{ID: "z-outer", ActivityID: "outer", Interrupts: []workflow.ScopeInterruptSpec{{ID: "outer-boundary", Target: "outer-boundary", ErrorCode: "DECLINED"}}},
			{ID: "a-inner", ActivityID: "worker", Interrupts: []workflow.ScopeInterruptSpec{{ID: "inner-boundary", Target: "inner-boundary", ErrorCode: "DECLINED"}}},
		},
	}
}
