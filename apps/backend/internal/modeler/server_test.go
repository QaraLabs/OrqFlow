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
	if !strings.Contains(updated, "block start at 22,44;") || !strings.Contains(updated, "block finish at 374,44;") {
		t.Fatalf("expected updated coordinates:\n%s", updated)
	}
	if !strings.Contains(updated, "// keep local note") {
		t.Fatalf("expected layout comments to be preserved:\n%s", updated)
	}
	if strings.Contains(updated, "block start at 0,0;") {
		t.Fatalf("expected old coordinates to be replaced:\n%s", updated)
	}
}

func TestUpdateLayoutBlockAppendsLayout(t *testing.T) {
	updated, err := updateLayoutBlock("syntax = \"orq/v1\";\n", "CreateOrderFlow", []LayoutBlock{{BlockID: "start", X: 0, Y: 0}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(updated, "\n\nlayout CreateOrderFlow {\n  block start at 0,0;\n}\n") {
		t.Fatalf("expected appended layout block, got:\n%s", updated)
	}
}

func TestModelerHTTPWorkflowLayoutAndWebFallback(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	source := strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo/ordersv1;ordersv1";
option sdk = "go";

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
	if !strings.Contains(string(updated), "block finish at 310,20;") {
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
