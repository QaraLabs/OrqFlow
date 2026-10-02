package orqcontract

import (
	"strings"
	"testing"
)

// This AST fixture intentionally spans every public flow-step shape. Besides
// checking deterministic formatting it keeps the rarely used route renderers
// exercised as the contract evolves.
func TestFormatDocumentAllFlowStepKinds(t *testing.T) {
	routes := []FlowRoute{
		{Target: "plain"},
		{Target: "condition", Condition: "ready"},
		{Target: "fallback", IsDefault: true},
		{Target: "failed", Role: FlowRouteRole("error"), Source: "Oops"},
		{Target: "rejected", Role: FlowRouteRole("fail")},
		{Target: "timer", Role: FlowRouteRoleOnTime, Delay: "5s"},
		{Target: "message", Role: FlowRouteRoleOnWait, Source: "Approved"},
		{Target: "again", Role: FlowRouteRoleAgain, Condition: "pending", Delay: "1s"},
		{Target: "exit", Role: FlowRouteRoleExit, IsDefault: true},
		{Target: "optional", Optional: true},
	}
	steps := []FlowStep{
		{Kind: FlowStepKindStart, Receiver: "Created", Next: "call", Deprecated: "old"},
		{Kind: FlowStepKindService, Name: "call", Cube: "Check", Routes: routes, Deprecated: "legacy"},
		{Kind: FlowStepKindSet, Name: "assign", Set: []SetValue{{Path: "one", Value: 1}, {Path: "copy", SourcePath: "user.id"}, {Path: "bad", Value: make(chan int)}}, Next: "receive", Deprecated: "old"},
		{Kind: FlowStepKindReceive, Receiver: "Approval"},
		{Kind: FlowStepKindReceive, Name: "approval", Receiver: "Approval", Next: "task"},
		{Kind: FlowStepKindTask, Name: "review", Task: "Review", Next: "timer"},
		{Kind: FlowStepKindTask, Name: "review2"},
		{Kind: FlowStepKindTimer, Name: "delay", Duration: "2s", Next: "wait"},
		{Kind: FlowStepKindWait, Name: "signal", Receiver: "Approved", Timeout: "1h"},
		{Kind: FlowStepKindWait, Name: "pause", Duration: "1m"},
		{Kind: FlowStepKindKill, Name: "stop", Deprecated: "old"},
		{Kind: FlowStepKindFinish, Name: "finish", Deprecated: "old"},
		{Kind: FlowStepKindEnd, Name: "done", Next: "value", Deprecated: "old"},
		{Kind: FlowStepKindEnd, Name: "failure", Status: "failed"},
		{Kind: FlowStepKindChoose, Name: "choose", Mode: "many", Routes: routes},
		{Kind: FlowStepKindFork, Name: "fork", Routes: routes},
		{Kind: FlowStepKindJoin, Name: "join", JoinMode: "quorum", JoinQuorum: 2, Routes: routes, Next: "next"},
		{Kind: FlowStepKindJoin, Name: "join_all", Routes: routes},
		{Kind: FlowStepKindRace, Name: "race", Routes: routes},
		{Kind: FlowStepKindRepeat, Name: "repeat", Timeout: "5m", Next: "loop", Routes: routes},
		{Kind: FlowStepKindExclusiveGateway, Name: "exclusive", Routes: routes, Deprecated: "old"},
		{Kind: FlowStepKindLoopGateway, Name: "loop", Routes: routes, Deprecated: "old"},
		{Kind: FlowStepKindParallelGateway, Name: "parallel", Routes: routes},
		{Kind: FlowStepKindInclusiveGateway, Name: "inclusive", Routes: routes},
		{Kind: "unsupported", Name: "future"},
	}
	doc := &Document{
		Syntax: "orq/v1", Package: "coverage.fixture", Options: map[string]string{"z": "last", "a": "first"},
		Imports: []Import{{Path: "shared.orq", Alias: "shared"}},
		Aliases: []Alias{{Name: "Names", TargetType: TypeRef{Name: "string", Repeated: true}}},
		Structs: []Struct{{Kind: StructType, Name: "Record", Deprecated: "old", Fields: []Field{
			{Name: "id", Type: TypeRef{Name: "int"}, Tag: 1, Attributes: []string{"required", "deprecated=first", "deprecated=second", "deprecatedLegacy", ""}, Deprecated: "later"},
		}}},
		Enums:     []Enum{{Name: "State", Deprecated: "old", Values: []EnumValue{{Name: "Ready", Value: 1, Deprecated: "old"}}}},
		Receivers: []Receiver{{Name: "Receive", Accepts: "Input", Returns: "Output", Emits: []string{"Event"}, IdempotencyKey: "id", Timeout: "3s", Deprecated: "old"}, {Name: "Empty"}},
		Cubes:     []Cube{{Name: "Cube", Input: "Input", Output: "Output", Errors: []string{"Oops"}, OnErrors: []ErrorRoute{{Error: "Oops", Target: "bad"}}, OnFail: "bad", Retry: &RetryPolicy{MaxAttempts: 3, Backoff: "1s"}, Deprecated: "old"}},
		Tasks:     []Task{{Name: "Task", Input: "Input", Output: "Output", Timeout: "5s", Deprecated: "old"}},
		Flows:     []Flow{{Name: "Full", Receiver: "Receive", Steps: steps, Scopes: []FlowScope{{Name: "scope", Blocks: []string{"call"}, Interrupts: []FlowRoute{{Target: "cancel", Delay: "1s"}, {Target: "fail", Condition: "bad"}}}}, Returns: "done.output", Deprecated: "old"}, {Name: "implicit", Receiver: "Receive"}},
	}
	got, err := FormatDocument(doc)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	for _, want := range []string{"enum State", "task Task", "on time 5s -> timer", "on wait Approved -> message", "unsupported step kind unsupported", "@deprecated(reason=\"old\")"} {
		if !strings.Contains(text, want) {
			t.Errorf("formatted document missing %q", want)
		}
	}
	got2, err := FormatDocument(doc)
	if err != nil || string(got2) != text {
		t.Fatalf("format not repeatable: %v", err)
	}
	if _, err := FormatDocument(nil); err == nil {
		t.Fatal("nil document should fail")
	}
	if empty, err := FormatDocument(&Document{}); err != nil || len(empty) != 0 {
		t.Fatalf("empty document: %q, %v", empty, err)
	}
}
