package orqgraph

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// Exercise diagnostics through the public validator: malformed persisted graphs
// must fail before they can create jobs, waiters, or partial process state.
func TestGraphValidationContract(t *testing.T) {
	cases := []struct {
		name, code string
		change     func(*WorkflowDefinition)
	}{
		{"schema", "schema_version", func(d *WorkflowDefinition) { d.SchemaVersion = "future" }},
		{"semantics", "semantics", func(d *WorkflowDefinition) { d.Semantics = "unknown" }},
		{"name", "required", func(d *WorkflowDefinition) { d.Name = " " }},
		{"empty", "required", func(d *WorkflowDefinition) { d.Blocks = nil }},
		{"missing id", "required", func(d *WorkflowDefinition) { d.Blocks[1].ID = "" }},
		{"duplicate node", "duplicate_id", func(d *WorkflowDefinition) { d.Blocks = append(d.Blocks, d.Blocks[1]) }},
		{"retry attempts", "retry", func(d *WorkflowDefinition) { d.Blocks[1].Retry = &RetryPolicy{MaxAttempts: 0} }},
		{"retry duration", "retry", func(d *WorkflowDefinition) { d.Blocks[1].Retry = &RetryPolicy{MaxAttempts: 1, Backoff: "tomorrow"} }},
		{"timer duration", "duration", func(d *WorkflowDefinition) { d.Blocks[1].Kind = BlockKindTimer }},
		{"service topic", "topic", func(d *WorkflowDefinition) { d.Blocks[1].Kind = BlockKindService }},
		{"end outgoing", "terminal_outgoing", func(d *WorkflowDefinition) { d.Blocks[1].Kind = BlockKindEnd }},
		{"no outgoing", "missing_outgoing", func(d *WorkflowDefinition) { d.Blocks[1].Outgoing = nil }},
		{"end status", "end_status", func(d *WorkflowDefinition) { d.Blocks[2].EndStatus = "success" }},
		{"child missing", "child_start", func(d *WorkflowDefinition) { d.Blocks[1].Kind = BlockKindSubprocess }},
		{"child on task", "unsupported_field", func(d *WorkflowDefinition) { d.Blocks[1].ChildStart = "start" }},
		{"source unknown", "source_kind", func(d *WorkflowDefinition) { d.Blocks[1].SourceKind = "connectorTask" }},
		{"boundary type", "boundary_kind", func(d *WorkflowDefinition) {
			d.Blocks[1].SourceKind = "boundaryEvent"
			d.Blocks[1].Kind = BlockKindTimer
		}},
		{"input expression", "mapping", func(d *WorkflowDefinition) { d.Blocks[1].InputMappings = []Mapping{{Name: "x", Expression: "bad("}} }},
		{"output expression", "mapping", func(d *WorkflowDefinition) { d.Blocks[1].OutputMappings = []Mapping{{Name: "x", Expression: "bad("}} }},
		{"edge id", "required", func(d *WorkflowDefinition) { d.Blocks[1].Outgoing[0].ID = "" }},
		{"edge node collision", "duplicate_id", func(d *WorkflowDefinition) { d.Blocks[1].Outgoing[0].ID = "work" }},
		{"duplicate edge", "duplicate_id", func(d *WorkflowDefinition) { d.Blocks[1].Outgoing[0].ID = "e1" }},
		{"edge source", "edge_from", func(d *WorkflowDefinition) { d.Blocks[1].Outgoing[0].From = "other" }},
		{"edge expression", "expression", func(d *WorkflowDefinition) { d.Blocks[1].Outgoing[0].Condition = "bad(" }},
		{"edge duration", "duration", func(d *WorkflowDefinition) { d.Blocks[1].Outgoing[0].Duration = "later" }},
		{"edge topic", "topic", func(d *WorkflowDefinition) { d.Blocks[1].Outgoing[0].WaitTopic = " " }},
		{"parent missing", "missing_parent", func(d *WorkflowDefinition) { d.Blocks[0].ParentID = "missing" }},
		{"parent kind", "parent_kind", func(d *WorkflowDefinition) { d.Blocks[1].ParentID = "start" }},
		{"fail cross scope", "cross_scope", func(d *WorkflowDefinition) { d.Blocks[1].FailTarget = "end"; d.Blocks[2].ParentID = "work" }},
		{"error missing code", "required", func(d *WorkflowDefinition) { d.Blocks[1].ErrorRoutes = []ErrorRouteSpec{{Target: "end"}} }},
		{"error missing target", "missing_target", func(d *WorkflowDefinition) {
			d.Blocks[1].ErrorRoutes = []ErrorRouteSpec{{Error: "X", Target: "absent"}}
		}},
		{"error cross scope", "cross_scope", func(d *WorkflowDefinition) {
			d.Blocks[1].ErrorRoutes = []ErrorRouteSpec{{Error: "X", Target: "end"}}
			d.Blocks[2].ParentID = "work"
		}},
		{"child wrong scope", "child_start_scope", func(d *WorkflowDefinition) { d.Blocks[1].Kind = BlockKindSubprocess; d.Blocks[1].ChildStart = "start" }},
		{"default condition", "default_condition", func(d *WorkflowDefinition) {
			d.Blocks[1].Kind = BlockKindExclusiveGateway
			d.Blocks[1].Outgoing[0].IsDefault = true
			d.Blocks[1].Outgoing[0].Condition = "true"
		}},
		{"loop role", "unsupported_routing", func(d *WorkflowDefinition) { d.Blocks[1].Outgoing[0].LoopRole = LoopRoleRepeat }},
		{"multiple defaults", "multiple_defaults", func(d *WorkflowDefinition) {
			d.Blocks[1].Kind = BlockKindExclusiveGateway
			d.Blocks[1].Outgoing[0].IsDefault = true
			d.Blocks[1].Outgoing = append(d.Blocks[1].Outgoing, FlowEdgeSpec{ID: "e3", From: "work", To: "end", IsDefault: true})
		}},
		{"missing condition", "missing_condition", func(d *WorkflowDefinition) { d.Blocks[1].Kind = BlockKindExclusiveGateway }},
		{"orphan", "unreachable", func(d *WorkflowDefinition) { d.Blocks = append(d.Blocks, BlockSpec{ID: "orphan", Kind: BlockKindEnd}) }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) { d := basicGraph(); tt.change(&d); requireIssue(t, Validate(d), tt.code) })
	}
}

func requireIssue(t *testing.T, err error, code string) {
	t.Helper()
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("expected %s diagnostic, got %v", code, err)
	}
	for _, issue := range validation.Issues {
		if issue.Code == code {
			return
		}
	}
	t.Fatalf("missing %s: %v", code, err)
}

func TestMappingContract(t *testing.T) {
	for _, ms := range [][]Mapping{
		{{Name: " "}}, {{Name: "x"}, {Name: "x"}}, {{Name: "x", Expression: "true", Value: false}},
	} {
		if err := validateMappings(ms); err == nil {
			t.Fatalf("accepted %#v", ms)
		}
	}
	if err := validateMappings([]Mapping{{Name: "value", Value: map[string]any{"nested": true}}, {Name: "expression", Expression: "context.value"}}); err != nil {
		t.Fatal(err)
	}
}

func TestThrowContract(t *testing.T) {
	for _, b := range []BlockSpec{
		{Kind: BlockKindEnd, ThrowCode: "X"},
		{Kind: BlockKindEnd, ThrowKind: "terminate"},
		{Kind: BlockKindStart, ThrowKind: "error"},
		{Kind: BlockKindEnd, ThrowKind: "escalation"},
		{Kind: BlockKindTask, ThrowKind: "conditionCatch"},
		{Kind: BlockKindTimer, ThrowKind: "conditionCatch", ThrowCode: "bad("},
	} {
		d := basicGraph()
		b.ID = "work"
		b.Outgoing = d.Blocks[1].Outgoing
		d.Blocks[1] = b
		if Validate(d) == nil {
			t.Fatalf("accepted invalid throw %#v", b)
		}
	}
	d := basicGraph()
	d.Blocks[2].Kind = BlockKindKill
	d.Blocks[2].EndStatus = "terminate"
	d.Blocks[2].ThrowKind = "terminate"
	if err := Validate(d); err != nil {
		t.Fatal(err)
	}
}

func TestSourceKindContract(t *testing.T) {
	cases := map[string]BlockKind{"": BlockKindTask, "startEvent": BlockKindStart, "endEvent": BlockKindEnd, "intermediateCatchEvent": BlockKindReceive, "intermediateThrowEvent": BlockKindTask, "boundaryEvent": BlockKindTask, "serviceTask": BlockKindService, "receiveTask": BlockKindReceive, "task": BlockKindTask, "userTask": BlockKindTask, "manualTask": BlockKindTask, "exclusiveGateway": BlockKindExclusiveGateway, "inclusiveGateway": BlockKindInclusiveGateway, "parallelGateway": BlockKindParallelGateway, "subProcess": BlockKindSubprocess}
	for source, kind := range cases {
		if !sourceKindCompatibility(source, kind) {
			t.Errorf("%s should accept %s", source, kind)
		}
		if source != "" && sourceKindCompatibility(source, "mystery") {
			t.Errorf("%s accepted unknown kind", source)
		}
	}
	if sourceKindCompatibility("unknown", BlockKindTask) {
		t.Fatal("unknown source accepted")
	}
}

func TestScopeValidationContract(t *testing.T) {
	base := ScopeSpec{ID: "s", ActivityID: "work", Blocks: []string{"work"}, Interrupts: []ScopeInterruptSpec{{ID: "boundary", Target: "end", Duration: "PT1S"}}}
	cases := []struct {
		name, code string
		change     func(*ScopeSpec)
	}{
		{"id", "required", func(s *ScopeSpec) { s.ID = "" }},
		{"activity empty", "required", func(s *ScopeSpec) { s.ActivityID = "" }},
		{"activity missing", "missing_activity", func(s *ScopeSpec) { s.ActivityID = "absent" }},
		{"activity kind", "activity_kind", func(s *ScopeSpec) { s.ActivityID = "start" }},
		{"member absent", "missing_scope_block", func(s *ScopeSpec) { s.Blocks = []string{"absent"} }},
		{"member duplicate", "duplicate_scope_block", func(s *ScopeSpec) { s.Blocks = []string{"work", "work"} }},
		{"interrupt id", "required", func(s *ScopeSpec) { s.Interrupts[0].ID = "" }},
		{"interrupt target", "missing_target", func(s *ScopeSpec) { s.Interrupts[0].Target = "absent" }},
		{"interrupt duration", "duration", func(s *ScopeSpec) { s.Interrupts[0].Duration = "later" }},
		{"interrupt condition", "expression", func(s *ScopeSpec) { s.Interrupts[0].Duration = ""; s.Interrupts[0].Condition = "bad(" }},
		{"interrupt error escalation", "interrupt_trigger", func(s *ScopeSpec) {
			s.Interrupts[0].Duration = ""
			s.Interrupts[0].ErrorCode = "X"
			s.Interrupts[0].EscalationCode = "Y"
		}},
		{"interrupt none", "interrupt_trigger", func(s *ScopeSpec) { s.Interrupts[0].Duration = "" }},
		{"interrupt multiple", "interrupt_trigger", func(s *ScopeSpec) { s.Interrupts[0].Condition = "true" }},
		{"boundary type", "boundary_kind", func(s *ScopeSpec) { s.Interrupts[0].ID = "end" }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			d := basicGraph()
			s := base
			s.Interrupts = append([]ScopeInterruptSpec(nil), base.Interrupts...)
			tt.change(&s)
			d.Scopes = []ScopeSpec{s}
			d.Blocks = append(d.Blocks, BlockSpec{ID: "boundary", Kind: BlockKindTask, SourceKind: "boundaryEvent", Outgoing: []FlowEdgeSpec{{ID: "be", From: "boundary", To: "end"}}})
			requireIssue(t, Validate(d), tt.code)
		})
	}
	d := basicGraph()
	d.Scopes = []ScopeSpec{base, base}
	requireIssue(t, Validate(d), "duplicate_id")
}

func TestCanonicalSortsScopesWithoutMutatingInput(t *testing.T) {
	d := basicGraph()
	d.Scopes = []ScopeSpec{{ID: "z", ActivityID: "work", Blocks: []string{"work", "end"}}, {ID: "a", ActivityID: "work", Blocks: []string{"work"}}}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := Canonical(d)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(canonical)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Scopes[0].ID != "a" || !reflect.DeepEqual(parsed.Scopes[1].Blocks, []string{"end", "work"}) {
		t.Fatalf("not canonical: %s", canonical)
	}
	after, _ := json.Marshal(d)
	if string(raw) != string(after) {
		t.Fatal("canonical mutated caller")
	}
	d.Blocks[1].Input.Schema = map[string]any{"invalid": make(chan int)}
	if _, err := Canonical(d); err == nil {
		t.Fatal("unserializable graph accepted")
	}
	if _, err := Hash(d); err == nil {
		t.Fatal("unserializable graph hashed")
	}
	if _, err := Canonical(WorkflowDefinition{}); err == nil {
		t.Fatal("invalid graph canonicalized")
	}
}

func TestStrictGraphDocumentFailures(t *testing.T) {
	for _, raw := range []string{"", `{`, `[`, `{"x":`, `{"x":1`, `{"x":[]`, `{"x":[1`, `{"x":true} nope`, `{"x":true,1:2}`, `null`, `42`, `{"name":"x","blocks":[{"id":"a","id":"b"}]}`} {
		if _, err := Parse([]byte(raw)); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	if (WorkflowDefinition{}).StartBlock().ID != "" {
		t.Fatal("empty graph has a start")
	}
	var v *ValidationError
	if !strings.Contains(v.Error(), "invalid") || (&ValidationError{}).Error() != v.Error() {
		t.Fatal("empty diagnostic error")
	}
}
