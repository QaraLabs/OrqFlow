package modeler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateLayoutBlockReplacesOnlyLayoutBody(t *testing.T) {
	source := strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;

flow CreateOrderFlow {
  receive CreateOrderReceiver;
  returns start.output;
}

layout CreateOrderFlow {
  block start at 0,0;
  // keep local note
  block finish at 350,0;
}
`) + "\n"

	updated, err := updateLayoutBlock(source, "CreateOrderFlow", []LayoutBlock{
		{BlockID: "start", X: 22, Y: 44},
		{BlockID: "finish", X: 374, Y: 44},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(updated, "flow CreateOrderFlow") {
		t.Fatalf("expected non-layout content to be preserved:\n%s", updated)
	}
	if !strings.Contains(updated, "block start at 22,44") || !strings.Contains(updated, "block finish at 374,44") {
		t.Fatalf("expected updated coordinates:\n%s", updated)
	}
	if !strings.Contains(updated, "// keep local note") {
		t.Fatalf("expected layout comments to be preserved:\n%s", updated)
	}
	if strings.Contains(updated, "block start at 0,0") {
		t.Fatalf("expected old coordinates to be replaced:\n%s", updated)
	}
}

func TestUpdateLayoutBlockAppendsLayout(t *testing.T) {
	updated, err := updateLayoutBlock("syntax = \"orq/v1\"\n", "CreateOrderFlow", []LayoutBlock{{BlockID: "start", X: 0, Y: 0}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(updated, "\n\nlayout CreateOrderFlow {\n  block start at 0,0\n}\n") {
		t.Fatalf("expected appended layout block, got:\n%s", updated)
	}
}

func TestModelerHomeAndOpenWorkflow(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	source := strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo/ordersv1;ordersv1";

command CreateOrder {
  customer_id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
  returns CreateOrder;
}

flow CreateOrderFlow {
  receive CreateOrderReceiver;
  returns start.output;
}
`) + "\n"
	if err := os.WriteFile(workflowPath, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	server := New("", "")
	server.recentPath = filepath.Join(dir, "recent.json")
	handler := server.Handler()

	rec := perform(handler, http.MethodGet, "/api/v1/modeler/home", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"recent":[]`) {
		t.Fatalf("unexpected empty home: code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = perform(handler, http.MethodGet, "/api/v1/modeler/workflow", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("workflow should require an open file, got %d body=%s", rec.Code, rec.Body.String())
	}

	payload, _ := json.Marshal(OpenInput{Path: workflowPath})
	rec = perform(handler, http.MethodPost, "/api/v1/modeler/open", payload)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"workflowPath"`) {
		t.Fatalf("unexpected open response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = perform(handler, http.MethodGet, "/api/v1/modeler/home", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), workflowPath) || !strings.Contains(rec.Body.String(), `"activeWorkflowPath"`) {
		t.Fatalf("expected recent and active workflow: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestModelerOpenContentAndSaveReturnsUpdatedSource(t *testing.T) {
	source := strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo/ordersv1;ordersv1";

command CreateOrder {
  customer_id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
  returns CreateOrder;
}

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;
}

flow CreateOrderFlow {
  receive CreateOrderReceiver
  step validate_order = ValidateOrder -> done
  finish done
}
`) + "\n"
	server := New("", "")
	handler := server.Handler()

	payload, _ := json.Marshal(OpenContentInput{
		Name:    "workflow.orq",
		Content: source,
	})
	rec := perform(handler, http.MethodPost, "/api/v1/modeler/open-content", payload)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"browserManaged":true`) {
		t.Fatalf("unexpected open-content response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	var state State
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	savePayload, _ := json.Marshal(LayoutInput{
		Flow:       "CreateOrderFlow",
		SourceHash: state.SourceHash,
		Edges: []LayoutEdge{
			{EdgeID: "validate-order->done", From: "validate-order", To: "done", Annotation: "Browser saved"},
		},
	})
	rec = perform(handler, http.MethodPut, "/api/v1/modeler/layout", savePayload)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected save response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"sourceContent"`) || !strings.Contains(rec.Body.String(), `Browser saved`) {
		t.Fatalf("expected updated source content in response:\n%s", rec.Body.String())
	}
}

func TestModelerOpenContentSaveResolvesImportsFromActiveWorkflowPath(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	cubesPath := filepath.Join(dir, "cubes.orq")
	cubes := strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;

cube ValidateOrderV2 {
  input CreateOrder;
  output CreateOrder;
}
`) + "\n"
	source := strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo/ordersv1;ordersv1";

import "cubes.orq" steps

command CreateOrder {
  customer_id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
  returns CreateOrder;
}

flow CreateOrderFlow {
  receive CreateOrderReceiver
  step validate_v2 = steps.ValidateOrderV2 -> done
  finish done
}
`) + "\n"
	if err := os.WriteFile(cubesPath, []byte(cubes), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workflowPath, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	server := New(workflowPath, "")
	handler := server.Handler()

	payload, _ := json.Marshal(OpenContentInput{
		Name:    "workflow.orq",
		Content: source,
	})
	rec := perform(handler, http.MethodPost, "/api/v1/modeler/open-content", payload)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "not available") {
		t.Fatalf("unexpected open-content response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	var state State
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.WorkflowPath != workflowPath {
		t.Fatalf("expected browser source to preserve active path %q, got %q", workflowPath, state.WorkflowPath)
	}

	savePayload, _ := json.Marshal(LayoutInput{
		Flow:       "CreateOrderFlow",
		SourceHash: state.SourceHash,
		Blocks: []LayoutBlock{
			{BlockID: "start", X: 0, Y: 0},
			{BlockID: "validate-v2", X: 520, Y: 0},
			{BlockID: "done", X: 1040, Y: 0},
		},
	})
	rec = perform(handler, http.MethodPut, "/api/v1/modeler/layout", savePayload)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "not available") {
		t.Fatalf("unexpected save response: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestUpdateEdgeAnnotationsRewritesFlowEdgeNotes(t *testing.T) {
	source := strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;

flow CreateOrderFlow {
  step validate_v2 = ValidateOrder color blue -> route_order note "Old annotation";

  exclusive route_order color purple {
    when total > 100 -> manual_review;
    default -> auto_approve note "Old default";
  }

  task manual_review -> done;
  task auto_approve -> done note "Remove me";
  finish done;
}

layout CreateOrderFlow {
  block validate-v2 at 0,0;
}
`) + "\n"

	updated, err := updateEdgeAnnotations(source, "CreateOrderFlow", []LayoutEdge{
		{EdgeID: "validate-v2->route-order", From: "validate-v2", To: "route-order", Annotation: "Updated linear edge"},
		{EdgeID: "route-order->manual-review-1", From: "route-order", To: "manual-review", Annotation: "Manual route"},
		{From: "auto-approve", To: "done", Annotation: ""},
		{EdgeID: "start->validate-v2", From: "start", To: "validate-v2", Annotation: ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`step validate_v2 = ValidateOrder color blue -> route_order note "Updated linear edge";`,
		`when total > 100 -> manual_review note "Manual route";`,
		`task auto_approve -> done;`,
		`block validate-v2 at 0,0;`,
	} {
		if !strings.Contains(updated, want) {
			t.Fatalf("expected %q in:\n%s", want, updated)
		}
	}
	if strings.Contains(updated, "Old annotation") || strings.Contains(updated, "Remove me") {
		t.Fatalf("expected old annotations to be removed:\n%s", updated)
	}
}

func TestUpdateEdgeAnnotationsMatchesDSLUnderscoresFromRuntimeHyphenIDs(t *testing.T) {
	source := strings.TrimSpace(`flow CreateOrderFlow {
  loop retry_loop color purple {
    repeat when status == "retry" -> validate_v2
    exit default -> done
  }
}
`) + "\n"

	updated, err := updateEdgeAnnotations(source, "CreateOrderFlow", []LayoutEdge{
		{EdgeID: "retry-loop->validate-v2-1", From: "retry-loop", To: "validate-v2", Annotation: "Try again"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(updated, `repeat when status == "retry" -> validate_v2 note "Try again"`) {
		t.Fatalf("expected underscore DSL identifiers to match hyphen runtime ids:\n%s", updated)
	}
}

func TestUpdateEdgeAnnotationsCanMaterializeImplicitSequentialEdges(t *testing.T) {
	source := strings.TrimSpace(`flow CreateOrderFlow {
  step price = PriceOrder color blue
  task review_note color amber;
  if finish_route when customer_id != "" {
    -> done
    default -> impossible
  }
}
`) + "\n"

	updated, err := updateEdgeAnnotations(source, "CreateOrderFlow", []LayoutEdge{
		{EdgeID: "review-note->finish-route", From: "review-note", To: "finish-route", Annotation: "Ready to finish"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(updated, `task review_note color amber -> finish_route note "Ready to finish";`) {
		t.Fatalf("expected implicit edge to become explicit with note:\n%s", updated)
	}
}

func TestModelerHTTPWorkflowLayoutAndWebFallback(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	source := strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo/ordersv1;ordersv1";

command CreateOrder {
  customer_id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
  returns CreateOrder;
}

flow CreateOrderFlow {
  receive CreateOrderReceiver;
  returns start.output;
}

layout CreateOrderFlow {
  block start at 0,0;
  block finish at 200,0;
}
`) + "\n"
	if err := os.WriteFile(workflowPath, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	webDir := filepath.Join(dir, "web")
	if err := os.MkdirAll(webDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<html>modeler</html>"), 0o644); err != nil {
		t.Fatal(err)
	}

	server := New(workflowPath, webDir)
	handler := server.Handler()
	rec := perform(handler, http.MethodGet, "/api/v1/modeler/workflow", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"valid":true`) {
		t.Fatalf("unexpected workflow response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	var state State
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}

	payload, _ := json.Marshal(LayoutInput{
		Flow:       "CreateOrderFlow",
		SourceHash: state.SourceHash,
		Blocks: []LayoutBlock{
			{BlockID: "start", X: 10, Y: 20},
			{BlockID: "finish", X: 310, Y: 20},
		},
	})
	rec = perform(handler, http.MethodPut, "/api/v1/modeler/layout", payload)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected layout response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	updated, err := os.ReadFile(workflowPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updated), "block finish at 310,20") {
		t.Fatalf("layout was not written:\n%s", updated)
	}

	rec = perform(handler, http.MethodGet, "/api/v1/modeler/events", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"definition"`) {
		t.Fatalf("unexpected events response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = perform(handler, http.MethodGet, "/modeler", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "modeler") {
		t.Fatalf("unexpected web fallback: code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = perform(handler, http.MethodGet, "/api/v1/modeler/missing", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unexpected api fallback status %d", rec.Code)
	}
}

func TestModelerHTTPLayoutCanSaveEdgeAnnotationsWithoutBlocks(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	source := strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo/ordersv1;ordersv1";

command CreateOrder {
  customer_id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
  returns CreateOrder;
}

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;
}

flow CreateOrderFlow {
  receive CreateOrderReceiver
  step validate_order = ValidateOrder -> done note "Old note"
  finish done
}
`) + "\n"
	if err := os.WriteFile(workflowPath, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	handler := New(workflowPath, "").Handler()
	rec := perform(handler, http.MethodGet, "/api/v1/modeler/workflow", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected workflow response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	var state State
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}

	payload, _ := json.Marshal(LayoutInput{
		Flow:       "CreateOrderFlow",
		SourceHash: state.SourceHash,
		Edges: []LayoutEdge{
			{EdgeID: "validate-order->done", From: "validate-order", To: "done", Annotation: "Saved from modeler"},
		},
	})
	rec = perform(handler, http.MethodPut, "/api/v1/modeler/layout", payload)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected layout response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	updated, err := os.ReadFile(workflowPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updated), `step validate_order = ValidateOrder -> done note "Saved from modeler"`) {
		t.Fatalf("edge annotation was not written:\n%s", updated)
	}
}

func TestModelerLayoutRejectsStaleHashAndBadPayloads(t *testing.T) {
	workflowPath := filepath.Join(t.TempDir(), "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte("syntax = \"orq/v1\";\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	handler := New(workflowPath, "").Handler()

	rec := perform(handler, http.MethodPut, "/api/v1/modeler/layout", []byte(`{`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid json should return 400, got %d", rec.Code)
	}
	rec = perform(handler, http.MethodPut, "/api/v1/modeler/layout", []byte(`{"flow":"CreateOrderFlow","sourceHash":"sha256:stale","blocks":[{"blockId":"start"}]}`))
	if rec.Code != http.StatusConflict {
		t.Fatalf("stale hash should return 409, got %d body=%s", rec.Code, rec.Body.String())
	}
	rec = perform(handler, http.MethodPost, "/api/v1/modeler/workflow", nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("unexpected method guard status %d", rec.Code)
	}
}

func perform(handler http.Handler, method, target string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}
