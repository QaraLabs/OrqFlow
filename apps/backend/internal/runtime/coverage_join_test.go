package runtime

import (
	"testing"
	"time"
)

func TestCoverageParallelJoinClearsArrivalsBetweenLoopActivations(t *testing.T) {
	join := BlockSpec{ID: "merge", Kind: BlockKindParallelGateway}
	definition := WorkflowDefinition{Semantics: "bpmn", Blocks: []BlockSpec{
		{ID: "left", Outgoing: []FlowEdgeSpec{{ID: "left-merge", From: "left", To: "merge"}}},
		{ID: "right", Outgoing: []FlowEdgeSpec{{ID: "right-merge", From: "right", To: "merge"}}},
		join,
	}}
	request := Request{Context: map[string]any{}, Status: RequestStatusActive, Blocks: map[string]BlockState{"merge": {BlockID: "merge"}}}
	request.ActiveExecutions = []ExecutionState{{ExecutionID: "left-1", BlockID: "merge", ArrivalID: "left-merge", Status: ExecutionStatusActive}}
	events := []RequestEvent{}
	step := advanceStep{version: WorkflowSnapshot{Definition: definition}, request: &request, events: &events, now: time.Now().UTC()}
	if !step.handleBPMNGatewayJoin(0, request.ActiveExecutions[0], join, false) {
		t.Fatal("parallel join should consume the first branch arrival")
	}
	request.ActiveExecutions = append(request.ActiveExecutions, ExecutionState{ExecutionID: "right-1", BlockID: "merge", ArrivalID: "right-merge", Status: ExecutionStatusActive})
	if !step.handleBPMNGatewayJoin(1, request.ActiveExecutions[1], join, false) {
		t.Fatal("parallel join should consume the second branch arrival")
	}
	group := bpmnJoinGroup("")
	if arrived := step.joinArrivals(join.ID, group); len(arrived) != 0 {
		t.Fatalf("completed join kept arrivals from its old activation: %v", arrived)
	}
	request.ActiveExecutions = append(request.ActiveExecutions, ExecutionState{ExecutionID: "left-2", BlockID: "merge", ArrivalID: "left-merge", Status: ExecutionStatusActive})
	if !step.handleBPMNGatewayJoin(2, request.ActiveExecutions[2], join, false) {
		t.Fatal("second loop activation should be accepted")
	}
	if got := request.ActiveExecutions[2].Status; got != ExecutionStatusWaiting {
		t.Fatalf("new activation incorrectly reused prior round's right arrival: status=%s", got)
	}
	if arrived := step.joinArrivals(join.ID, group); len(arrived) != 1 || !arrived["left-merge"] {
		t.Fatalf("new activation arrivals = %v, want only left branch", arrived)
	}
}
