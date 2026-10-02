package runtime

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

func TestEffectiveVariablesShadowAndRestoreBySubprocessInstance(t *testing.T) {
	request := workflow.Request{
		Context: map[string]any{"value": "root", "object": map[string]any{"shared": "root", "rootOnly": true}},
		ActiveExecutions: []workflow.ExecutionState{
			{ExecutionID: "outer", LocalVariables: map[string]any{"value": "outer", "object": map[string]any{"shared": "outer"}}},
			{ExecutionID: "inner", ScopeExecutionID: "outer", LocalVariables: map[string]any{"value": "inner"}},
			{ExecutionID: "task", ScopeExecutionID: "inner", ActivityVariables: map[string]any{"value": "activity"}},
		},
	}
	view := effectiveVariables(&request, request.ActiveExecutions[2])
	if view["value"] != "activity" {
		t.Fatalf("activity value = %#v", view["value"])
	}
	object := view["object"].(map[string]any)
	if object["shared"] != "outer" || object["rootOnly"] != true {
		t.Fatalf("merged object = %#v", object)
	}
	view["value"] = "mutated"
	if request.Context["value"] != "root" || request.ActiveExecutions[1].LocalVariables["value"] != "inner" {
		t.Fatal("effective view mutated its sources")
	}
	request.ActiveExecutions[2].ActivityVariables = nil
	if got := effectiveVariables(&request, request.ActiveExecutions[2])["value"]; got != "inner" {
		t.Fatalf("restored value = %#v", got)
	}
	request.ActiveExecutions[2].ScopeExecutionID = "outer"
	if got := effectiveVariables(&request, request.ActiveExecutions[2])["value"]; got != "outer" {
		t.Fatalf("outer value after inner scope = %#v", got)
	}
	request.ActiveExecutions[2].ScopeExecutionID = ""
	if got := effectiveVariables(&request, request.ActiveExecutions[2])["value"]; got != "root" {
		t.Fatalf("root value after all scopes = %#v", got)
	}
}

func TestHandlerMappingsStayActivityLocalAndRouteOutputs(t *testing.T) {
	request := workflow.Request{
		Context: map[string]any{"value": "root", "rootOnly": true, "flag": "true"},
		ActiveExecutions: []workflow.ExecutionState{
			{ExecutionID: "scope", LocalVariables: map[string]any{"value": "scope", "existing": "before"}},
			{ExecutionID: "handler", ScopeExecutionID: "scope"},
		},
	}
	mappings := []orqgraph.Mapping{{Name: "copied", Expression: "value"}, {Name: "literal", Value: "false"}, {Name: "coerced", Expression: "flag == true"}}
	if err := applyHandlerInputs(&request, "handler", mappings); err != nil {
		t.Fatal(err)
	}
	input := handlerInput(&request, "handler")
	if input["copied"] != "scope" || input["literal"] != "false" || input["coerced"] != true {
		t.Fatalf("handler input = %#v", input)
	}
	if _, exists := request.Context["copied"]; exists {
		t.Fatal("activity input leaked into root context")
	}
	if _, exists := request.ActiveExecutions[0].LocalVariables["copied"]; exists {
		t.Fatal("activity input leaked into subprocess locals")
	}
	if err := applyHandlerOutputs(&request, "handler", nil, map[string]any{"value": "changed", "new": "root-value"}); err != nil {
		t.Fatal(err)
	}
	if request.ActiveExecutions[0].LocalVariables["value"] != "changed" {
		t.Fatalf("existing local was not updated: %#v", request.ActiveExecutions[0].LocalVariables)
	}
	if request.Context["new"] != "root-value" {
		t.Fatalf("new output did not reach process context: %#v", request.Context)
	}
	if request.ActiveExecutions[1].ActivityVariables != nil {
		t.Fatal("activity inputs survived completion")
	}
	if request.Context["value"] != "root" {
		t.Fatalf("root shadow was overwritten: %#v", request.Context["value"])
	}
}

func TestSubprocessInputAndOutputMappingsUseNestedLocalViews(t *testing.T) {
	request := workflow.Request{
		Context: map[string]any{"root": "r", "value": "root"},
		ActiveExecutions: []workflow.ExecutionState{
			{ExecutionID: "outer", LocalVariables: map[string]any{"value": "outer", "outerOnly": 10}},
			{ExecutionID: "inner", ScopeExecutionID: "outer", LocalVariables: map[string]any{"inside": "in"}},
		},
	}
	if err := applySubprocessInputMappings(&request, "inner", []orqgraph.Mapping{{Name: "copied", Expression: "value"}, {Name: "literal", Value: "true"}}); err != nil {
		t.Fatal(err)
	}
	if request.ActiveExecutions[1].LocalVariables["copied"] != "outer" || request.ActiveExecutions[1].LocalVariables["literal"] != "true" {
		t.Fatalf("inner locals = %#v", request.ActiveExecutions[1].LocalVariables)
	}
	if _, exists := request.Context["copied"]; exists {
		t.Fatal("subprocess input leaked to root")
	}
	if _, exists := request.ActiveExecutions[0].LocalVariables["copied"]; exists {
		t.Fatal("subprocess input leaked to parent scope")
	}
	if err := applySubprocessOutputMappings(&request, "inner", []orqgraph.Mapping{{Name: "outerOnly", Expression: "inside"}, {Name: "result.deep", Expression: "copied"}}); err != nil {
		t.Fatal(err)
	}
	if request.ActiveExecutions[0].LocalVariables["outerOnly"] != "in" {
		t.Fatalf("outer local was not updated: %#v", request.ActiveExecutions[0].LocalVariables)
	}
	if got := workflowValue(t, request.Context, "result.deep"); got != "outer" {
		t.Fatalf("new nested output = %#v", got)
	}
	if _, exists := request.ActiveExecutions[0].LocalVariables["result"]; exists {
		t.Fatal("new output was assigned to a local instead of root")
	}
}

func TestSubprocessOutputsAtRootAndJSONRoundTripLocalVariables(t *testing.T) {
	request := workflow.Request{Context: map[string]any{"input": "root", "existingRoot": "before"}, ActiveExecutions: []workflow.ExecutionState{{ExecutionID: "top", LocalVariables: map[string]any{"input": "local", "result": map[string]any{"ok": true}}}, {ExecutionID: "waiting", ActivityVariables: map[string]any{"mapped": "value"}}}}
	if err := applySubprocessOutputMappings(&request, "top", []orqgraph.Mapping{{Name: "out", Expression: "input"}, {Name: "existingRoot", Expression: "input"}}); err != nil {
		t.Fatal(err)
	}
	if request.Context["out"] != "local" {
		t.Fatalf("root subprocess output = %#v", request.Context)
	}
	if request.Context["existingRoot"] != "local" {
		t.Fatalf("existing root variable was not updated: %#v", request.Context)
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	var roundTrip workflow.Request
	if err := json.Unmarshal(encoded, &roundTrip); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(request.ActiveExecutions[0].LocalVariables, roundTrip.ActiveExecutions[0].LocalVariables) {
		t.Fatalf("locals changed after JSON round trip: %#v", roundTrip.ActiveExecutions[0].LocalVariables)
	}
	if !reflect.DeepEqual(request.ActiveExecutions[1].ActivityVariables, roundTrip.ActiveExecutions[1].ActivityVariables) {
		t.Fatalf("activity inputs changed after JSON round trip: %#v", roundTrip.ActiveExecutions[1].ActivityVariables)
	}
}

func TestMappingFailuresDoNotPartiallyPersist(t *testing.T) {
	request := workflow.Request{Context: map[string]any{"value": "source"}, ActiveExecutions: []workflow.ExecutionState{{ExecutionID: "task", ActivityVariables: map[string]any{"old": true}}}}
	err := applyHandlerInputs(&request, "task", []orqgraph.Mapping{{Name: "first", Expression: "value"}, {Name: "second", Expression: "missing.path"}})
	if err == nil {
		t.Fatal("expected mapping expression error")
	}
	if !reflect.DeepEqual(request.ActiveExecutions[0].ActivityVariables, map[string]any{"old": true}) {
		t.Fatalf("partial inputs persisted: %#v", request.ActiveExecutions[0].ActivityVariables)
	}
	if _, exists := request.Context["first"]; exists {
		t.Fatal("failed mapping modified root context")
	}
}

func workflowValue(t *testing.T, values map[string]any, path string) any {
	t.Helper()
	value, ok := workflow.Get(values, path)
	if !ok {
		t.Fatalf("missing path %q in %#v", path, values)
	}
	return value
}
