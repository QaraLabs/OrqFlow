package orqgraph

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

func cloneGraph(t *testing.T, value WorkflowDefinition) WorkflowDefinition {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var copy WorkflowDefinition
	if err := json.Unmarshal(raw, &copy); err != nil {
		t.Fatal(err)
	}
	return copy
}

func TestCompareClassifiesSemanticAndPresentationChanges(t *testing.T) {
	tests := []struct {
		name                     string
		change                   func(*WorkflowDefinition)
		executable, presentation bool
	}{
		{"unchanged", func(*WorkflowDefinition) {}, false, false},
		{"declaration order", func(d *WorkflowDefinition) { slices.Reverse(d.Blocks) }, false, false},
		{"title", func(d *WorkflowDefinition) { d.Blocks[1].Title = "New title" }, false, true},
		{"layout", func(d *WorkflowDefinition) { d.Blocks[1].Position = &Position{X: 10, Y: 30} }, false, true},
		{"description", func(d *WorkflowDefinition) { d.Description = "Documentation" }, false, true},
		{"entry example", func(d *WorkflowDefinition) { d.Entry.Example = map[string]any{"a": true} }, false, true},
		{"input description", func(d *WorkflowDefinition) { d.Blocks[1].Input.Description = "Input" }, false, true},
		{"edge label", func(d *WorkflowDefinition) { d.Blocks[1].Outgoing[0].Label = "Continue" }, false, true},
		{"condition", func(d *WorkflowDefinition) { d.Blocks[1].Outgoing[0].Condition = "x == true" }, true, false},
		{"topic", func(d *WorkflowDefinition) { d.Blocks[1].Topic = "new" }, true, false},
		{"mapping", func(d *WorkflowDefinition) { d.Blocks[1].InputMappings = []Mapping{{Name: "x", Value: 1}} }, true, false},
		{"add node", func(d *WorkflowDefinition) { d.Blocks = append(d.Blocks, BlockSpec{ID: "new", Kind: BlockKindEnd}) }, true, false},
		{"remove node", func(d *WorkflowDefinition) { d.Blocks = d.Blocks[:2] }, true, false},
		{"root identity", func(d *WorkflowDefinition) { d.Name = "other" }, true, false},
		{"schema", func(d *WorkflowDefinition) { d.Entry.Schema = map[string]any{"type": "object"} }, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := basicGraph()
			after := cloneGraph(t, before)
			tt.change(&after)
			diff, err := Compare(before, after)
			if err != nil {
				t.Fatal(err)
			}
			if diff.ExecutableChanged != tt.executable || diff.PresentationChanged != tt.presentation {
				t.Fatalf("unexpected classification: %+v", diff)
			}
			if !tt.executable && !tt.presentation && len(diff.Changes) != 0 {
				t.Fatal(diff.Changes)
			}
			again, err := Compare(before, after)
			if err != nil || !reflect.DeepEqual(diff, again) {
				t.Fatal("comparison is unstable")
			}
		})
	}
}

func TestComparePreservesPriorityAndIgnoresScopeMemberOrder(t *testing.T) {
	before := basicGraph()
	before.Blocks[1].Outgoing = append(before.Blocks[1].Outgoing, FlowEdgeSpec{ID: "second", From: "work", To: "end", Condition: "true"})
	before.Scopes = []ScopeSpec{{ID: "scope", Blocks: []string{"work", "start"}}, {ID: "other", Blocks: []string{"end"}}}
	after := cloneGraph(t, before)
	slices.Reverse(after.Scopes)
	slices.Reverse(after.Scopes[1].Blocks)
	diff, err := Compare(before, after)
	if err != nil || diff.ExecutableChanged {
		t.Fatalf("scope declaration order: %+v %v", diff, err)
	}
	slices.Reverse(after.Blocks[1].Outgoing)
	diff, err = Compare(before, after)
	if err != nil || !diff.ExecutableChanged {
		t.Fatalf("priority change missing: %+v %v", diff, err)
	}
}

func TestCompareRejectsUnrepresentableGraphs(t *testing.T) {
	for _, change := range []func(*WorkflowDefinition){
		func(d *WorkflowDefinition) { d.Entry.Example = map[string]any{"invalid": make(chan int)} },
		func(d *WorkflowDefinition) { d.Blocks[1].ID = "" },
		func(d *WorkflowDefinition) { d.Blocks[1].ID = d.Blocks[0].ID },
		func(d *WorkflowDefinition) { d.Scopes = []ScopeSpec{{ID: "same"}, {ID: "same"}} },
	} {
		bad := basicGraph()
		change(&bad)
		if _, err := Compare(bad, basicGraph()); err == nil {
			t.Fatal("invalid source accepted")
		}
		if _, err := Compare(basicGraph(), bad); err == nil {
			t.Fatal("invalid target accepted")
		}
	}
}

func TestCompareEscapesDiagnosticPaths(t *testing.T) {
	before := basicGraph()
	before.Blocks[1].ID = "node/with~punctuation"
	after := cloneGraph(t, before)
	after.Blocks[1].Title = "changed"
	diff, err := Compare(before, after)
	if err != nil || len(diff.Changes) != 1 || diff.Changes[0].Path != "/blocks/node~1with~0punctuation/title" || !diff.PresentationChanged {
		t.Fatalf("%+v %v", diff, err)
	}
}
