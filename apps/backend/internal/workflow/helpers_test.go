package workflow

import (
	"strings"
	"testing"
	"time"
)

func TestDefinitionHelpersEventsAndErrors(t *testing.T) {
	definition := WorkflowDefinition{Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart},
		{ID: "validate", Kind: BlockKindService},
	}}
	if got := definition.StartBlock(); got.ID != "start" {
		t.Fatalf("unexpected start block: %+v", got)
	}
	if got := definition.BlockMap(); len(got) != 2 || got["validate"].Kind != BlockKindService {
		t.Fatalf("unexpected block map: %+v", got)
	}

	occurredAt := time.Date(2026, 5, 11, 10, 0, 0, 0, time.UTC)
	event := NewEventAt("req-1", "exec-1", EventTypeStepCompleted, "done", map[string]any{"ok": true}, "corr-1", occurredAt)
	if event.EventID == "" || event.RequestID != "req-1" || event.ExecutionID != "exec-1" || event.Correlation != "corr-1" || event.OccurredAt.IsZero() {
		t.Fatalf("unexpected event: %+v", event)
	}
	if event.Type != string(EventTypeStepCompleted) || !event.OccurredAt.Equal(occurredAt) {
		t.Fatalf("unexpected event contract: %+v", event)
	}
	payload := NewEventPayload(PayloadBlockID("validate"), PayloadEdgeID("validate->done"), PayloadTopic("validate-order"))
	if payload[EventPayloadBlockID] != "validate" || payload[EventPayloadEdgeID] != "validate->done" || payload[EventPayloadTopic] != "validate-order" {
		t.Fatalf("unexpected event payload: %+v", payload)
	}
	if empty := NewEventPayload(); empty != nil {
		t.Fatalf("empty event payload should encode as omitted, got %+v", empty)
	}

	validation := ValidationErrors{Issues: []ValidationIssue{{Message: "bad payload"}}}
	if validation.Error() != "bad payload" || (ValidationErrors{}).Error() != ErrValidation.Error() {
		t.Fatalf("unexpected validation error text")
	}

	block := BlockSpec{
		Title:       "ValidateOrder",
		Errors:      []CubeErrorSpec{{Name: "CustomerNotFound"}},
		ErrorRoutes: []ErrorRouteSpec{{Error: "CustomerNotFound", Target: "reject"}},
	}
	if matched, ok := MatchBlockError(block, `"ValidateOrder.CustomerNotFound"`); !ok || matched.Name != "CustomerNotFound" {
		t.Fatalf("expected declared error match, got %+v ok=%v", matched, ok)
	}
	if _, ok := MatchBlockError(block, ""); ok {
		t.Fatal("empty error should not match declared errors")
	}
	if got := ErrorRouteTarget(block, "CustomerNotFound"); got != "reject" {
		t.Fatalf("unexpected route target %q", got)
	}
}

func TestEvaluateConditionBranches(t *testing.T) {
	ctx := map[string]any{
		"total":    jsonNumber("42.5"),
		"count":    int32(2),
		"enabled":  false,
		"customer": map[string]any{"tier": "gold"},
	}
	tests := []struct {
		name string
		expr string
		want bool
	}{
		{name: "not false", expr: `!enabled`, want: true},
		{name: "json number", expr: `total > 40 && count <= 2`, want: true},
		{name: "string inequality", expr: `customer.tier != "silver"`, want: true},
		{name: "null equality", expr: `null == null`, want: true},
		{name: "truthy path", expr: `customer.tier && !enabled`, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := EvaluateCondition(tt.expr, ctx)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("EvaluateCondition(%q)=%v, want %v", tt.expr, got, tt.want)
			}
		})
	}

	errorCases := []string{"", "unknown.path == true", `"text" > 1`, "(enabled", `"text"`}
	for _, expr := range errorCases {
		t.Run("error "+expr, func(t *testing.T) {
			if _, err := EvaluateCondition(expr, ctx); err == nil {
				t.Fatalf("expected condition %q to fail", expr)
			}
		})
	}
	if tokens := tokenizeCondition(`name == "a b" && total >= 1`); strings.Join(tokens, "|") != `name|==|"a b"|&&|total|>=|1` {
		t.Fatalf("unexpected tokens: %#v", tokens)
	}
}
