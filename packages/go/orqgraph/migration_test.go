package orqgraph

import "testing"

func TestMigrationAllowsFutureRoutingAndRejectsActiveBehaviorChanges(t *testing.T) {
	before := basicGraph()
	after := cloneGraph(t, before)
	after.Blocks[1].Outgoing[0].To = "new-end"
	after.Blocks = append(after.Blocks, BlockSpec{ID: "new-end", Kind: BlockKindEnd})
	after.Blocks[1].Title = "New label"
	if issues := ValidateMigration(before, after, nil, []string{"work", "work"}); len(issues) != 0 {
		t.Fatal(issues)
	}
	after.Blocks[1].InputMappings = []Mapping{{Name: "account", Expression: "customer"}}
	if !migrationHas(ValidateMigration(before, after, nil, []string{"work"}), "active_behavior_changed") {
		t.Fatal("changed active inputs accepted")
	}
}

func TestMigrationValidatesIdentityAndMappings(t *testing.T) {
	before := basicGraph()
	tests := []struct {
		name, code string
		mapping    map[string]string
		active     []string
		change     func(*WorkflowDefinition)
	}{
		{"identity", "workflow_identity", nil, nil, func(d *WorkflowDefinition) { d.Name = "different" }},
		{"semantics", "semantics", nil, nil, func(d *WorkflowDefinition) { d.Semantics = "dsl" }},
		{"unknown source", "unknown_source", map[string]string{"unknown": "end"}, nil, func(*WorkflowDefinition) {}},
		{"unknown target", "unknown_target", map[string]string{"work": "unknown"}, nil, func(*WorkflowDefinition) {}},
		{"missing active", "unknown_active_block", nil, []string{"unknown"}, func(*WorkflowDefinition) {}},
		{"removed active", "unmapped_active_block", nil, []string{"work"}, func(d *WorkflowDefinition) { d.Blocks = append(d.Blocks[:1], d.Blocks[2:]...) }},
		{"merge", "merged_active_blocks", map[string]string{"start": "work"}, []string{"start", "work"}, func(*WorkflowDefinition) {}},
		{"scope", "scope_changed", nil, []string{"work"}, func(d *WorkflowDefinition) { d.Blocks[1].ParentID = "new-parent" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			after := cloneGraph(t, before)
			tt.change(&after)
			issues := ValidateMigration(before, after, tt.mapping, tt.active)
			if !migrationHas(issues, tt.code) {
				t.Fatalf("missing %s: %+v", tt.code, issues)
			}
		})
	}
}

func TestMigrationRenamesAnActivityWithoutChangingItsScopeOrBehavior(t *testing.T) {
	before := basicGraph()
	before.Scopes = []ScopeSpec{{ID: "s", ActivityID: "work", Blocks: []string{"work"}, Interrupts: []ScopeInterruptSpec{{ID: "boundary", Target: "end", Duration: "1h"}}}}
	after := cloneGraph(t, before)
	after.Blocks[1].ID = "new-work"
	after.Scopes[0].ActivityID = "new-work"
	after.Scopes[0].Blocks = []string{"new-work"}
	mapping := map[string]string{"work": "new-work"}
	if issues := ValidateMigration(before, after, mapping, []string{"work"}); len(issues) != 0 {
		t.Fatal(issues)
	}
	after.Scopes[0].Interrupts[0].Duration = "2h"
	if !migrationHas(ValidateMigration(before, after, mapping, []string{"work"}), "scope_behavior_changed") {
		t.Fatal("changed active timer accepted")
	}
	after.Scopes = nil
	if !migrationHas(ValidateMigration(before, after, mapping, []string{"work"}), "scope_behavior_changed") {
		t.Fatal("removed active scope accepted")
	}
}

func migrationHas(issues []Issue, code string) bool {
	for _, issue := range issues {
		if issue.Code == code {
			return true
		}
	}
	return false
}
