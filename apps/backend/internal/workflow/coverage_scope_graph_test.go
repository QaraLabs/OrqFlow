package workflow

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCoverageScopeValidationReportsMembershipAndInterruptProblems(t *testing.T) {
	blocks := map[string]BlockSpec{"inside": {ID: "inside"}, "outside": {ID: "outside"}}
	scopes := []ScopeSpec{
		{ID: "dup", Blocks: []string{"inside", "inside", "missing", "outside"}, Interrupts: []ScopeInterruptSpec{
			{ID: "i", Target: "inside", Duration: "1s"},
			{ID: "i", Target: "missing", Duration: "bad duration"},
			{ID: "both", Target: "outside", Duration: "1s", Condition: "true"},
			{ID: "neither", Target: "outside"},
		}},
		{ID: "dup", Blocks: []string{"inside"}, Interrupts: []ScopeInterruptSpec{{ID: "again", Target: "outside", Condition: "true"}}},
		{ID: "empty"},
	}
	issues := validateScopes(scopes, blocks)
	want := []string{"duplicate_scope_id", "missing_scope_blocks", "duplicate_scope_block", "missing_scope_block", "overlapping_scopes", "duplicate_scope_interrupt_id", "scope_interrupt_target_inside", "missing_scope_interrupt_target", "invalid_scope_interrupt", "invalid_scope_interrupt_duration", "missing_scope_interrupts"}
	for _, issueType := range want {
		if !slices.ContainsFunc(issues, func(issue ValidationIssue) bool { return issue.Type == issueType }) {
			t.Errorf("scope validation missing %s in %+v", issueType, issues)
		}
	}
}

func TestCoverageGraphSourceBPMNAndMetadataErrors(t *testing.T) {
	path := filepath.Join("..", "..", "..", "..", "examples", "bpmn", "process_b.bpmn")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	definition, err := loadGraphSource(content)
	if err != nil {
		t.Fatal(err)
	}
	if definition.Name == "" || len(definition.Blocks) == 0 {
		t.Fatalf("BPMN import yielded an empty runtime graph: %+v", definition)
	}
	if meta, err := graphSourceMetadata(path, content, definition); err != nil || meta.SourceGraphHash == "" || meta.SourceRef == "" {
		t.Fatalf("BPMN source metadata=%+v err=%v", meta, err)
	}
	if _, err := loadGraphSource([]byte("{ malformed")); err == nil {
		t.Fatal("malformed native graph accepted")
	}
	if _, err := loadGraphSource([]byte("<definitions/>")); err == nil {
		t.Fatal("malformed BPMN accepted")
	}
	if _, err := graphSourceMetadata("flow.orq.json", []byte(`{}`), WorkflowDefinition{}); err == nil {
		t.Fatal("metadata should reject invalid graph canonicalization")
	}
}

func TestCoveragePayloadTypeAndFormatBranches(t *testing.T) {
	for _, test := range []struct {
		name     string
		typeName string
		value    any
		want     bool
	}{
		{"string", "string", "x", true},
		{"string mismatch", "string", 1, false},
		{"number", "number", int64(1), true},
		{"number mismatch", "number", true, false},
		{"integer", "integer", int(1), true},
		{"integer mismatch", "integer", 1.25, false},
		{"integer nonnumeric", "integer", "1", false},
		{"boolean", "boolean", true, true},
		{"boolean mismatch", "boolean", "true", false},
		{"array", "array", []any{}, true},
		{"array mismatch", "array", []string{}, false},
		{"object", "object", map[string]any{}, true},
		{"object mismatch", "object", nil, false},
		{"unknown", "unknown", nil, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := matchesType(test.typeName, test.value); got != test.want {
				t.Fatalf("matchesType(%q, %#v)=%t want %t", test.typeName, test.value, got, test.want)
			}
		})
	}
	if !matchesFormat("unrecognized-format", 42) {
		t.Fatal("unknown formats must remain permissive")
	}
}
