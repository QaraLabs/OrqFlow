package orqgraph

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func basicGraph() WorkflowDefinition {
	return WorkflowDefinition{SchemaVersion: SchemaVersion, Semantics: SemanticsBPMN, Name: "checkout", Blocks: []BlockSpec{
		{ID: "start", Title: "Start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{{ID: "e1", From: "start", To: "work"}}},
		{ID: "work", Title: "Work", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{{ID: "e2", From: "work", To: "end"}}},
		{ID: "end", Title: "End", Kind: BlockKindEnd, EndStatus: "token"},
	}}
}

func TestValidateAcceptsMinimalNativeGraph(t *testing.T) {
	if err := Validate(basicGraph()); err != nil {
		t.Fatalf("Validate(): %v", err)
	}
}

func TestHelpersUseTopLevelStart(t *testing.T) {
	d := basicGraph()
	d.Blocks = append(d.Blocks, BlockSpec{ID: "nested-start", ParentID: "p", Kind: BlockKindStart})
	if got := d.StartBlock(); got.ID != "start" {
		t.Fatalf("StartBlock() = %q", got.ID)
	}
	if got := d.BlockMap(); len(got) != len(d.Blocks) || got["work"].Kind != BlockKindTask {
		t.Fatalf("unexpected BlockMap(): %#v", got)
	}
}

func TestValidateNativeEventKindsMappingsAndRoutes(t *testing.T) {
	d := basicGraph()
	d.Blocks[0].SourceKind = "startEvent"
	d.Blocks[1].InputMappings = []Mapping{{Name: "value", Expression: "context.source == 1"}}
	d.Blocks[1].OutputMappings = []Mapping{{Name: "constant", Value: "ok"}}
	d.Blocks[2].SourceKind = "endEvent"
	if err := Validate(d); err != nil {
		t.Fatalf("mapped BPMN graph invalid: %v", err)
	}
	d.Blocks[0].SourceKind = "serviceTask"
	if err := Validate(d); err == nil || !strings.Contains(err.Error(), "sourceKind does not match") {
		t.Fatalf("expected source kind mismatch, got %v", err)
	}
}

func TestValidateIntermediateThrowEventPassThroughTaskKind(t *testing.T) {
	d := basicGraph()
	d.Blocks[1].SourceKind = "intermediateThrowEvent"
	if err := Validate(d); err != nil {
		t.Fatalf("intermediate throw pass-through task invalid: %v", err)
	}
	for _, kind := range []string{"error", "escalation"} {
		d.Blocks[1].ThrowKind = kind
		d.Blocks[1].ThrowCode = "ORDER_FAILED"
		if err := Validate(d); err == nil || !strings.Contains(err.Error(), "task blocks cannot throw") {
			t.Errorf("task throw kind %q was not rejected: %v", kind, err)
		}
	}
}

func TestValidateThrowKindsAndConditionCatch(t *testing.T) {
	d := basicGraph()
	d.Blocks[2].ThrowKind = "error"
	d.Blocks[2].ThrowCode = "ORDER_REJECTED"
	if err := Validate(d); err != nil {
		t.Fatalf("error end invalid: %v", err)
	}
	d.Blocks[2].ThrowKind = "conditionCatch"
	d.Blocks[2].ThrowCode = "context.accepted == true"
	d.Blocks[2].Kind = BlockKindTimer
	d.Blocks[2].SourceKind = "intermediateCatchEvent"
	d.Blocks[2].EndStatus = ""
	d.Blocks[2].Outgoing = []FlowEdgeSpec{{ID: "e3", From: "end", To: "sink"}}
	d.Blocks = append(d.Blocks, BlockSpec{ID: "sink", Title: "Sink", Kind: BlockKindEnd})
	if err := Validate(d); err != nil {
		t.Fatalf("condition catch invalid: %v", err)
	}
	d.Blocks[2].ThrowKind = "not-supported"
	if err := Validate(d); err == nil {
		t.Fatal("unsupported throw kind was accepted")
	}
}

func TestValidateChecksAuxiliaryReferencesAndScopeActivityKinds(t *testing.T) {
	d := WorkflowDefinition{SchemaVersion: SchemaVersion, Semantics: SemanticsBPMN, Name: "scope", Blocks: []BlockSpec{
		{ID: "start", Title: "Start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{{ID: "e1", From: "start", To: "service"}}},
		{ID: "service", Title: "Service", Kind: BlockKindService, Topic: "work", Outgoing: []FlowEdgeSpec{{ID: "e2", From: "service", To: "done"}}},
		{ID: "done", Title: "Done", Kind: BlockKindEnd},
	}}
	d.Scopes = []ScopeSpec{{ID: "s", ActivityID: "service", Blocks: []string{"service"}, Interrupts: []ScopeInterruptSpec{{ID: "missing-boundary", Target: "done", Duration: "2s"}}}}
	if err := Validate(d); err == nil || !strings.Contains(err.Error(), "boundary node does not exist") {
		t.Fatalf("expected missing boundary issue, got %v", err)
	}
	d.Blocks[1].FailTarget = "missing"
	d.Scopes[0].Interrupts[0].ID = ""
	if err := Validate(d); err == nil || !strings.Contains(err.Error(), "fail target does not exist") {
		t.Fatalf("expected fail target issue, got %v", err)
	}
}

func TestValidateRejectsNonInterruptingBoundariesAndTaskThrows(t *testing.T) {
	d := basicGraph()
	d.Blocks = append(d.Blocks,
		BlockSpec{ID: "boundary", Title: "Boundary", Kind: BlockKindTask, SourceKind: "boundaryEvent", Outgoing: []FlowEdgeSpec{{ID: "handler", From: "boundary", To: "end"}}},
	)
	d.Scopes = []ScopeSpec{{ID: "scope", ActivityID: "work", Blocks: []string{"work"}, Interrupts: []ScopeInterruptSpec{{ID: "boundary", Target: "end", Duration: "2s", NonInterrupting: true}}}}
	if err := Validate(d); err == nil || !strings.Contains(err.Error(), "non-interrupting boundary events are not supported") {
		t.Fatalf("expected non-interrupting boundary diagnostic, got %v", err)
	}

	d.Scopes[0].Interrupts[0].NonInterrupting = false
	d.Blocks[1].ThrowKind = "escalation"
	d.Blocks[1].ThrowCode = "REVIEW_REQUIRED"
	if err := Validate(d); err == nil || !strings.Contains(err.Error(), "task blocks cannot throw") {
		t.Fatalf("expected task throw diagnostic, got %v", err)
	}
}

func TestParseRejectsMalformedAndNonStrictJSON(t *testing.T) {
	valid, err := json.Marshal(basicGraph())
	if err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string]string{
		"duplicate": `{"schemaVersion":"orqflow/v1","schemaVersion":"orqflow/v1"}`,
		"trailing":  string(valid) + ` {}`,
		"unknown":   strings.TrimSuffix(string(valid), "}") + `,"surprise":true}`,
		"malformed": `{"blocks":[}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(raw)); err == nil {
				t.Fatal("Parse() succeeded")
			}
		})
	}
	if _, err := Parse(valid); err != nil {
		t.Fatalf("Parse(valid): %v", err)
	}
}

func TestValidationIssuesHaveStableLocation(t *testing.T) {
	d := basicGraph()
	d.Blocks[1].Outgoing[0].To = "missing"
	d.Blocks[0].Kind = "mystery"
	err := Validate(d)
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("expected ValidationError, got %T %v", err, err)
	}
	if len(validation.Issues) < 2 {
		t.Fatalf("expected multiple issues, got %#v", validation.Issues)
	}
	for i := 1; i < len(validation.Issues); i++ {
		if validation.Issues[i-1].Path > validation.Issues[i].Path {
			t.Fatalf("issues are not sorted: %#v", validation.Issues)
		}
	}
}

func TestValidateNestedScopesAndCrossScopeFlow(t *testing.T) {
	d := WorkflowDefinition{SchemaVersion: SchemaVersion, Semantics: SemanticsBPMN, Name: "nested", Blocks: []BlockSpec{
		{ID: "start", Title: "Start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{{ID: "a", From: "start", To: "proc"}}},
		{ID: "proc", Title: "Process", Kind: BlockKindSubprocess, ChildStart: "child-start", Outgoing: []FlowEdgeSpec{{ID: "b", From: "proc", To: "done"}}},
		{ID: "done", Title: "Done", Kind: BlockKindEnd},
		{ID: "child-start", ParentID: "proc", Title: "Child start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{{ID: "c", From: "child-start", To: "child-end"}}},
		{ID: "child-end", ParentID: "proc", Title: "Child end", Kind: BlockKindEnd},
	}}
	if err := Validate(d); err != nil {
		t.Fatalf("nested graph invalid: %v", err)
	}
	d.Blocks[3].Outgoing[0].To = "done"
	if err := Validate(d); err == nil || !strings.Contains(err.Error(), "cross containment scopes") {
		t.Fatalf("expected cross-scope diagnostic, got %v", err)
	}
}

func TestValidateBoundaryHandlerReachabilityAndExpressions(t *testing.T) {
	d := basicGraph()
	d.Blocks[1].Outgoing = []FlowEdgeSpec{{ID: "normal", From: "work", To: "normal-end"}}
	d.Blocks[2].ID = "normal-end"
	d.Blocks = append(d.Blocks, BlockSpec{ID: "boundary", Title: "Boundary", Kind: BlockKindTask, SourceKind: "boundaryEvent", Outgoing: []FlowEdgeSpec{{ID: "handler", From: "boundary", To: "handler-end"}}}, BlockSpec{ID: "handler-end", Title: "Handler end", Kind: BlockKindEnd})
	d.Scopes = []ScopeSpec{{ID: "scope", ActivityID: "work", Blocks: []string{"work"}, Interrupts: []ScopeInterruptSpec{{ID: "boundary", Target: "handler-end", Condition: "context.cancelled == true"}}}}
	if err := Validate(d); err != nil {
		t.Fatalf("boundary graph invalid: %v", err)
	}
	d.Scopes[0].Interrupts[0].Condition = "context. == true"
	if err := Validate(d); err == nil {
		t.Fatal("invalid condition was accepted")
	}
}

func TestValidateRejectsContainmentCycleAndBadTimer(t *testing.T) {
	d := basicGraph()
	d.Blocks[1] = BlockSpec{ID: "a", ParentID: "b", Title: "A", Kind: BlockKindSubprocess, ChildStart: "b-start", Outgoing: []FlowEdgeSpec{{ID: "ae", From: "a", To: "end"}}}
	d.Blocks[2] = BlockSpec{ID: "b", ParentID: "a", Title: "B", Kind: BlockKindSubprocess, ChildStart: "b-start", Outgoing: []FlowEdgeSpec{{ID: "be", From: "b", To: "end"}}}
	d.Blocks = append(d.Blocks, BlockSpec{ID: "b-start", ParentID: "a", Title: "Timer", Kind: BlockKindTimer, Duration: "later", Outgoing: []FlowEdgeSpec{{ID: "x", From: "b-start", To: "end"}}})
	if err := Validate(d); err == nil {
		t.Fatal("invalid containment and timer were accepted")
	}
}

func TestCanonicalStableAndHashSemantic(t *testing.T) {
	d := basicGraph()
	canonical, err := Canonical(d)
	if err != nil {
		t.Fatal(err)
	}
	reordered := d
	reordered.Blocks = append([]BlockSpec(nil), d.Blocks...)
	reordered.Blocks[0], reordered.Blocks[2] = reordered.Blocks[2], reordered.Blocks[0]
	canonical2, err := Canonical(reordered)
	if err != nil {
		t.Fatal(err)
	}
	if string(canonical) != string(canonical2) {
		t.Fatalf("canonical differs after block shuffle:\n%s\n%s", canonical, canonical2)
	}
	h1, err := Hash(d)
	if err != nil {
		t.Fatal(err)
	}
	d.Blocks[1].Position = &Position{X: 10, Y: 20, Width: 100, Height: 40}
	d.Blocks[1].Title = "Renamed"
	d.Blocks[1].Description = "presentation"
	d.Entry.Example = map[string]any{"example": "documentation only"}
	d.Blocks[1].Input.Example = map[string]any{"example": true}
	d.Blocks[0].Outgoing[0].Label = "Display label"
	h2, err := Hash(d)
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 {
		t.Fatalf("presentation changed hash: %s != %s", h1, h2)
	}
	if d.Blocks[0].Outgoing[0].Label != "Display label" {
		t.Fatal("hash mutated caller's graph")
	}
}

func TestHashRetainsBranchPriority(t *testing.T) {
	d := WorkflowDefinition{SchemaVersion: SchemaVersion, Semantics: SemanticsBPMN, Name: "branch", Blocks: []BlockSpec{
		{ID: "start", Title: "Start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{{ID: "a", From: "start", To: "gateway"}}},
		{ID: "gateway", Title: "Gateway", Kind: BlockKindExclusiveGateway, Outgoing: []FlowEdgeSpec{{ID: "first", From: "gateway", To: "one", Condition: "context.x == 1"}, {ID: "second", From: "gateway", To: "two", IsDefault: true}}},
		{ID: "one", Title: "One", Kind: BlockKindEnd},
		{ID: "two", Title: "Two", Kind: BlockKindEnd},
	}}
	h1, err := Hash(d)
	if err != nil {
		t.Fatal(err)
	}
	d.Blocks[1].Outgoing[0], d.Blocks[1].Outgoing[1] = d.Blocks[1].Outgoing[1], d.Blocks[1].Outgoing[0]
	h2, err := Hash(d)
	if err != nil {
		t.Fatal(err)
	}
	if h1 == h2 {
		t.Fatal("changing ordered gateway branches did not change hash")
	}
}
