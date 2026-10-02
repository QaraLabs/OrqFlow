package workflow

import (
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

func TestCoverageDefinitionFromContractCoversRuntimeStepMappings(t *testing.T) {
	input := orqcontract.Struct{Kind: orqcontract.StructCommand, Name: "Input", Fields: []orqcontract.Field{{Name: "id", Type: orqcontract.TypeRef{Name: "string"}}}}
	accepted := orqcontract.Struct{Kind: orqcontract.StructCommand, Name: "Accepted", Fields: []orqcontract.Field{{Name: "ok", Type: orqcontract.TypeRef{Name: "bool"}}}}
	doc := &orqcontract.Document{
		Package: "coverage.test",
		Structs: []orqcontract.Struct{input, accepted, {Kind: orqcontract.StructType, Name: "Nested", Fields: []orqcontract.Field{{Name: "amount", Type: orqcontract.TypeRef{Name: "float64"}}}}},
		Aliases: []orqcontract.Alias{{Name: "Identifier", TargetType: orqcontract.TypeRef{Name: "uuid"}}},
		Receivers: []orqcontract.Receiver{
			{Name: "StartInput", Accepts: "Input", Deprecated: "old start"},
			{Name: "Approval", Accepts: "Accepted", Deprecated: "old approval"},
		},
		Cubes: []orqcontract.Cube{{Name: "ChargeCard", Input: "Input", Output: "Accepted", Errors: []string{"Declined"}, OnErrors: []orqcontract.ErrorRoute{{Error: "Declined", Target: "declined"}}, OnFail: "failed", Retry: &orqcontract.RetryPolicy{MaxAttempts: 3, Backoff: "1s"}, Deprecated: "old cube"}},
		Tasks: []orqcontract.Task{{Name: "ReviewTask", Input: "Input", Timeout: "5m"}},
		Flows: []orqcontract.Flow{{Name: "FullCoverage", Receiver: "StartInput", Steps: []orqcontract.FlowStep{
			{Kind: orqcontract.FlowStepKindStart, Name: "entry", Next: "regular-task"},
			{Kind: orqcontract.FlowStepKindTask, Name: "regular-task", Task: "ReviewTask", Mode: "manual"},
			{Kind: orqcontract.FlowStepKindReceive, Name: "receive-approval", Receiver: "Approval"},
			{Kind: orqcontract.FlowStepKindWait, Name: "wait-timer", Duration: "10s"},
			{Kind: orqcontract.FlowStepKindWait, Name: "wait-receiver", Receiver: "Approval", Timeout: "1m"},
			{Kind: orqcontract.FlowStepKindTimer, Name: "timer", Duration: "2m"},
			{Kind: orqcontract.FlowStepKindSet, Name: "assign", Set: []orqcontract.SetValue{{Path: "a", Value: 3}}},
			{Kind: orqcontract.FlowStepKindService, Name: "charge", Cube: "ChargeCard", Routes: []orqcontract.FlowRoute{{Role: "error", Source: "Declined", Target: "declined"}, {Role: "fail", Target: "failed"}}},
			{Kind: orqcontract.FlowStepKindExclusiveGateway, Name: "exclusive", Routes: []orqcontract.FlowRoute{{Target: "joined-a"}}},
			{Kind: orqcontract.FlowStepKindChoose, Name: "choose-many", Mode: "many", Routes: []orqcontract.FlowRoute{{Target: "joined-b"}}},
			{Kind: orqcontract.FlowStepKindLoopGateway, Name: "loop", Routes: []orqcontract.FlowRoute{{Target: "regular-task", Role: "repeat"}, {Target: "join", Role: "exit"}, {Target: "end"}}},
			{Kind: orqcontract.FlowStepKindParallelGateway, Name: "parallel", Routes: []orqcontract.FlowRoute{{Target: "joined-a"}}},
			{Kind: orqcontract.FlowStepKindFork, Name: "fork", Routes: []orqcontract.FlowRoute{{Target: "joined-a"}}},
			{Kind: orqcontract.FlowStepKindJoin, Name: "join", JoinMode: "all", Routes: []orqcontract.FlowRoute{{Target: "joined-a", Optional: true}, {Target: "joined-b"}}, Next: "race"},
			{Kind: orqcontract.FlowStepKindRace, Name: "race", Routes: []orqcontract.FlowRoute{{Target: "timed-out", Role: "time", Delay: "2m"}, {Target: "cancelled", Role: "wait", Source: "Approval"}}},
			{Kind: orqcontract.FlowStepKindRepeat, Name: "repeat", Timeout: "1h", Next: "joined-a", Routes: []orqcontract.FlowRoute{{Target: "regular-task", Role: "again", Delay: "3s"}, {Target: "end", Role: "exit", IsDefault: true}}},
			{Kind: orqcontract.FlowStepKindInclusiveGateway, Name: "inclusive", Routes: []orqcontract.FlowRoute{{Target: "joined-a", Condition: "ok"}}},
			{Kind: orqcontract.FlowStepKindEnd, Name: "end", Status: "ok"},
			{Kind: orqcontract.FlowStepKindKill, Name: "cancel"},
			{Kind: orqcontract.FlowStepKindFinish, Name: "finish"},
		}, Scopes: []orqcontract.FlowScope{{Name: "scope", Blocks: []string{"charge", "join"}, Interrupts: []orqcontract.FlowRoute{{Target: "joined-a", Delay: "1h"}, {Target: "end", Condition: "ok"}}}}}},
	}
	definition, err := DefinitionFromContract(doc)
	if err != nil {
		t.Fatal(err)
	}
	blocks := definition.BlockMap()
	for id, kind := range map[string]BlockKind{
		"regular-task": BlockKindTask, "receive-approval": BlockKindReceive, "wait-timer": BlockKindTimer,
		"wait-receiver": BlockKindReceive, "timer": BlockKindTimer, "assign": BlockKindDefault,
		"charge": BlockKindService, "exclusive": BlockKindExclusiveGateway, "choose-many": BlockKindChoose,
		"loop": BlockKindLoopGateway, "parallel": BlockKindParallelGateway, "fork": BlockKindFork,
		"join": BlockKindJoin, "race": BlockKindRace, "repeat": BlockKindLoopGateway,
		"inclusive": BlockKindInclusiveGateway, "end": BlockKindEnd, "cancel": BlockKindKill, "finish": BlockKindFinish,
	} {
		if got := blocks[id]; got.Kind != kind {
			t.Errorf("block %s kind=%s want=%s", id, got.Kind, kind)
		}
	}
	if blocks["loop"].Outgoing[0].LoopRole != LoopRoleRepeat || blocks["loop"].Outgoing[1].LoopRole != LoopRoleExit || blocks["loop"].Outgoing[2].LoopRole != LoopRole("") {
		t.Fatalf("loop route roles were not preserved: %+v", blocks["loop"].Outgoing)
	}
	if blocks["join"].JoinArrivals[0].ID != "joined-a" || !blocks["join"].JoinArrivals[0].Optional || blocks["join"].Outgoing[0].To != "race" {
		t.Fatalf("join arrival mappings lost: %+v", blocks["join"])
	}
	if blocks["race"].Outgoing[0].Duration != "2m" || blocks["race"].Outgoing[1].WaitTopic != "approval" {
		t.Fatalf("race routes lost timer/message targets: %+v", blocks["race"].Outgoing)
	}
	if blocks["charge"].Retry == nil || blocks["charge"].FailTarget != "failed" || blocks["charge"].Deprecated != "old cube" || len(definition.Scopes) != 1 {
		t.Fatalf("service or scope metadata lost: %+v scopes=%+v", blocks["charge"], definition.Scopes)
	}
}

func TestCoverageContractRouteAndPublicErrors(t *testing.T) {
	for _, test := range []struct {
		role orqcontract.FlowRouteRole
		want LoopRole
	}{{orqcontract.FlowRouteRoleRepeat, LoopRoleRepeat}, {orqcontract.FlowRouteRoleExit, LoopRoleExit}, {"future", "future"}} {
		if got := loopRoleFromContract(test.role); got != test.want {
			t.Errorf("loopRoleFromContract(%q)=%q want %q", test.role, got, test.want)
		}
	}
	if got := (ValidationIssue{Message: "readable"}).Error(); got != "readable" {
		t.Fatalf("ValidationIssue.Error()=%q", got)
	}
	if got := (ValidationErrors{}).Error(); got != ErrValidation.Error() {
		t.Fatalf("empty ValidationErrors.Error()=%q", got)
	}
	if got := ErrorRouteTarget(BlockSpec{ErrorRoutes: []ErrorRouteSpec{{Error: "known", Target: "next"}}}, "missing"); got != "" {
		t.Fatalf("unknown error route target=%q", got)
	}
}
