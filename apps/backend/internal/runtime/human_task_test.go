package runtime

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestHumanTaskMetadataUsesEntryVariablesAndRemainsStable(t *testing.T) {
	now := time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)
	request := Request{Context: map[string]any{"owner": "root", "users": []any{" alice ", "bob"}, "due": "P2D"}, ActiveExecutions: []ExecutionState{{ExecutionID: "scope", LocalVariables: map[string]any{"owner": "scope"}}, {ExecutionID: "review", ScopeExecutionID: "scope", ActivityVariables: map[string]any{"owner": "mapped"}}}}
	spec := &workflow.HumanTaskSpec{Assignee: "#{owner}", CandidateUsers: "${users}", CandidateGroups: "ops, finance; ", FormKey: "review", DueDate: "${due}", FollowUpDate: "2026-10-03T14:30:00+02:00"}
	if err := initializeHumanTask(&request, 1, spec, now); err != nil {
		t.Fatal(err)
	}
	task := request.ActiveExecutions[1]
	if task.Assignee != "mapped" || !reflect.DeepEqual(task.HumanTask.CandidateUsers, []string{"alice", "bob"}) || !reflect.DeepEqual(task.HumanTask.CandidateGroups, []string{"ops", "finance"}) || task.HumanTask.FormKey != "review" {
		t.Fatalf("metadata: %+v", task)
	}
	if !task.HumanTask.DueAt.Equal(now.Add(48*time.Hour)) || task.HumanTask.FollowUpAt.Format(time.RFC3339) != "2026-10-03T12:30:00Z" {
		t.Fatalf("dates: %+v", task.HumanTask)
	}
	// Operator unassignment and subsequent variable edits never restore defaults.
	request.ActiveExecutions[1].Assignee = ""
	request.Context["owner"] = "later"
	if err := initializeHumanTask(&request, 1, spec, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if request.ActiveExecutions[1].Assignee != "" || !request.ActiveExecutions[1].HumanTask.DueAt.Equal(now.Add(48*time.Hour)) {
		t.Fatal("task entry defaults were reevaluated")
	}
	if err := initializeHumanTask(&request, 0, nil, now); err != nil || request.ActiveExecutions[0].HumanTask != nil {
		t.Fatalf("nil metadata: %v", err)
	}
	request.Blocks = map[string]BlockState{}
	activateExecution(&request, 1, "second-review", "review", now)
	request.ActiveExecutions[1].ActivityVariables = nil
	if request.ActiveExecutions[1].HumanTask != nil || request.ActiveExecutions[1].Assignee != "" {
		t.Fatal("next activity inherited human task state")
	}
	if err := initializeHumanTask(&request, 1, &workflow.HumanTaskSpec{Assignee: "second-owner"}, now); err != nil || request.ActiveExecutions[1].Assignee != "second-owner" {
		t.Fatalf("next task metadata: %v", err)
	}
}

func TestHumanTaskMetadataInvalidValuesAreAtomic(t *testing.T) {
	for _, test := range []struct {
		name string
		spec workflow.HumanTaskSpec
		vars map[string]any
	}{
		{"assignee", workflow.HumanTaskSpec{Assignee: "${owner}"}, map[string]any{"owner": 42}},
		{"candidateUsers", workflow.HumanTaskSpec{CandidateUsers: "${users}"}, map[string]any{"users": []any{"alice", true}}},
		{"candidateGroups", workflow.HumanTaskSpec{CandidateGroups: "${groups}"}, map[string]any{"groups": map[string]any{}}},
		{"formKey", workflow.HumanTaskSpec{FormKey: "${form}"}, map[string]any{"form": false}},
		{"dueDate", workflow.HumanTaskSpec{DueDate: "${date}"}, map[string]any{"date": 42}},
		{"followUpDate", workflow.HumanTaskSpec{FollowUpDate: "tomorrow"}, nil},
		{"assignee", workflow.HumanTaskSpec{Assignee: "${broken(}"}, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := Request{Context: test.vars, ActiveExecutions: []ExecutionState{{ExecutionID: "review", Assignee: "existing"}}}
			err := initializeHumanTask(&request, 0, &test.spec, time.Now())
			if err == nil || !strings.Contains(err.Error(), test.name) {
				t.Fatalf("invalid %s accepted: %v", test.name, err)
			}
			if request.ActiveExecutions[0].HumanTask != nil || request.ActiveExecutions[0].Assignee != "existing" {
				t.Fatal("failed metadata partially changed task")
			}
		})
	}
}

func TestHumanTaskOptionalMetadataAndDates(t *testing.T) {
	now := time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)
	for _, value := range []any{nil, ""} {
		if got, err := humanTaskDate(value, now); err != nil || got != nil {
			t.Fatalf("optional date: %v %v", got, err)
		}
	}
	if got, err := humanTaskDate("2026-10-04", now); err != nil || got.Format(time.RFC3339) != "2026-10-04T00:00:00Z" {
		t.Fatalf("date-only: %v %v", got, err)
	}
	if _, err := humanTaskDate("P1Y", now); err == nil {
		t.Fatal("unsupported calendar duration accepted")
	}
	if got, err := humanTaskCandidates(nil); err != nil || got != nil {
		t.Fatalf("optional candidates: %v %v", got, err)
	}
	if got, err := humanTaskCandidates([]string{" alice ", "", "bob"}); err != nil || !reflect.DeepEqual(got, []string{"alice", "bob"}) {
		t.Fatalf("typed candidates: %v %v", got, err)
	}
	request := Request{Context: map[string]any{"value": nil}, ActiveExecutions: []ExecutionState{{ExecutionID: "review"}}}
	if err := initializeHumanTask(&request, 0, &workflow.HumanTaskSpec{Assignee: "${value}"}, now); err != nil || request.ActiveExecutions[0].Assignee != "" {
		t.Fatalf("null assignee: %v", err)
	}
}

func TestInvalidHumanTaskMetadataCreatesRecoverableIncident(t *testing.T) {
	definition := linearDefinition("InvalidTaskMetadata", BlockSpec{ID: "review", Kind: BlockKindTask, Task: "review", HumanTask: &workflow.HumanTaskSpec{DueDate: "tomorrow"}, Outgoing: []FlowEdgeSpec{edge("review", "done")}})
	service := NewService(newBenchmarkRepo(t, definition))
	request, err := service.CreateWorkflowRequest(t.Context(), definition.Name, map[string]any{}, "")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	request, err = service.GetRequest(t.Context(), request.RequestID)
	if err != nil || request.Incident == nil || !strings.Contains(request.Incident.Reason, "dueDate") {
		t.Fatalf("bad metadata silently accepted: %+v %v", request, err)
	}
}
