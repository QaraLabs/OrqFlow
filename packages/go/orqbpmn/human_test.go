package orqbpmn

import (
	"strings"
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

func TestImportUserTaskPreservesHumanTaskContract(t *testing.T) {
	source := `<definitions xmlns:c="http://camunda.org/schema/1.0/bpmn"><process id="approval" isExecutable="true"><startEvent id="s"/><userTask id="review" name="Review" c:assignee="${reviewer}" c:candidateGroups="reviewers,operators" c:candidateUsers="alice,bob" c:formKey="approval" c:dueDate="P1D" c:followUpDate="PT1H"/><manualTask id="offline"/><endEvent id="e"/><sequenceFlow id="a" sourceRef="s" targetRef="review"/><sequenceFlow id="b" sourceRef="review" targetRef="offline"/><sequenceFlow id="c" sourceRef="offline" targetRef="e"/></process></definitions>`
	result, err := Import([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if err := orqgraph.Validate(result.Definition); err != nil {
		t.Fatal(err)
	}
	block := result.Definition.BlockMap()["review"]
	if block.Kind != orqgraph.BlockKindTask || block.Task != "review" || block.Mode != "manual" || block.HumanTask == nil {
		t.Fatalf("user task is not durable: %+v", block)
	}
	if block.HumanTask.Assignee != "${reviewer}" || block.HumanTask.CandidateUsers != "alice,bob" || block.HumanTask.CandidateGroups != "reviewers,operators" || block.HumanTask.FormKey != "approval" || block.HumanTask.DueDate != "P1D" || block.HumanTask.FollowUpDate != "PT1H" {
		t.Fatalf("human task metadata lost: %+v", block.HumanTask)
	}
	if offline := result.Definition.BlockMap()["offline"]; offline.Task != "" || offline.HumanTask != nil {
		t.Fatalf("manual BPMN task must be pass-through: %+v", offline)
	}
}

func TestImportRejectsTaskMetadataOnWrongActivity(t *testing.T) {
	_, err := Import([]byte(`<definitions xmlns:c="http://camunda.org/schema/1.0/bpmn"><process id="p" isExecutable="true"><startEvent id="s" c:assignee="alice"/></process></definitions>`))
	if err == nil {
		t.Fatal("assignment on a start event accepted")
	}
}

func TestImportRejectsMissingExecutableImplementations(t *testing.T) {
	for _, kind := range []string{"scriptTask", "businessRuleTask", "sendTask"} {
		t.Run(kind, func(t *testing.T) {
			source := `<definitions><process id="p" isExecutable="true"><startEvent id="s"/><` + kind + ` id="work"/><endEvent id="e"/><sequenceFlow id="a" sourceRef="s" targetRef="work"/><sequenceFlow id="b" sourceRef="work" targetRef="e"/></process></definitions>`
			result, err := Import([]byte(source))
			if err == nil || result == nil || !hasDiagnostic(result.Report.Diagnostics, "unsupported_activity") {
				t.Fatalf("missing actionable diagnostic: %+v %v", result, err)
			}
		})
	}
}

func TestUserTaskRejectsUnsupportedAssignmentExpression(t *testing.T) {
	source := `<definitions xmlns:c="http://camunda.org/schema/1.0/bpmn"><process id="p" isExecutable="true"><startEvent id="s"/><userTask id="work" c:assignee="${myBean.user()}"/><endEvent id="e"/><sequenceFlow id="a" sourceRef="s" targetRef="work"/><sequenceFlow id="b" sourceRef="work" targetRef="e"/></process></definitions>`
	result, err := Import([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if err := orqgraph.Validate(result.Definition); err == nil || !strings.Contains(err.Error(), "assignee") {
		t.Fatalf("unsafe assignment expression accepted: %v", err)
	}
}
