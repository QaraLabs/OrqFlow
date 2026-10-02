package orqgraph

import (
	"strings"
	"testing"
)

func TestValidateHumanTask(t *testing.T) {
	d := basicGraph()
	d.Blocks[1].SourceKind = "userTask"
	if err := Validate(d); err == nil || !strings.Contains(err.Error(), "manual mode") {
		t.Fatalf("non-waiting user task accepted: %v", err)
	}
	d.Blocks[1].Task = "review"
	d.Blocks[1].Mode = "manual"
	d.Blocks[1].HumanTask = &HumanTaskSpec{Assignee: "${reviewer}", CandidateGroups: "operators", FormKey: "approval", DueDate: "P1D"}
	if err := Validate(d); err != nil {
		t.Fatal(err)
	}
	d.Blocks[1].Mode = "auto"
	if err := Validate(d); err == nil || !strings.Contains(err.Error(), "human task metadata") {
		t.Fatalf("nonmanual metadata accepted: %v", err)
	}
}
