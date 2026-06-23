package modeler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateLayoutBlockReplacesOnlyLayoutBody(t *testing.T) {
	source := strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;

flow CreateOrderFlow {
  start CreateOrderReceiver -> finish;
  end ok finish returns start.output;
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
  start CreateOrderReceiver -> done;
  end ok done returns start.output;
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
  start CreateOrderReceiver -> validate_order
  call validate_order ValidateOrder -> done
  end ok done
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
  start CreateOrderReceiver -> validate_v2
  call validate_v2 steps.ValidateOrderV2 -> done
  end ok done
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

func TestModelerDocumentIncludesLocalImportMetadata(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	importPath := filepath.Join(dir, "cubes.orq")
	if err := os.WriteFile(importPath, []byte(strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;
}
`)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workflowPath, []byte(strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;

import "./cubes.orq" steps;

command CreateOrder {
  customer_id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate_order;
  call validate_order steps.ValidateOrder -> done;
  end ok done;
}
`)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	server := New(workflowPath, "")
	handler := server.Handler()

	rec := perform(handler, http.MethodGet, "/api/v1/modeler/document", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected document response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"alias":"steps"`) ||
		!strings.Contains(rec.Body.String(), `"kind":"local"`) ||
		!strings.Contains(rec.Body.String(), `"editable":true`) ||
		!strings.Contains(rec.Body.String(), `"name":"ValidateOrder"`) {
		t.Fatalf("expected local import metadata and exports, got:\n%s", rec.Body.String())
	}
}

func TestModelerSaveDocumentUpdatesImportAlias(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	source := strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;

import "./cubes.orq" steps;

command CreateOrder {
  customer_id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> done;
  end ok done;
}
`) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "cubes.orq"), []byte(strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;
}
`)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workflowPath, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	server := New(workflowPath, "")
	handler := server.Handler()

	rec := perform(handler, http.MethodGet, "/api/v1/modeler/document", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected document response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	var state State
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.Document == nil {
		t.Fatal("expected document in state")
	}
	state.Document.Imports[0].Alias = "shared"

	payload, _ := json.Marshal(DocumentInput{
		SourceHash: state.SourceHash,
		Document:   state.Document,
	})
	rec = perform(handler, http.MethodPut, "/api/v1/modeler/document", payload)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected save-document response: code=%d body=%s", rec.Code, rec.Body.String())
	}

	updated, err := os.ReadFile(workflowPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updated), `import "./cubes.orq" shared;`) {
		t.Fatalf("expected import alias rewrite, got:\n%s", string(updated))
	}
}

func TestModelerSaveDocumentPropagatesImportAliasRenameToReferences(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	source := strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;

import "./cubes.orq" steps;

command CreateOrder {
  customer_id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
  returns steps.ValidationResult;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate_order;
  call validate_order steps.ValidateOrder;
}
`) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "cubes.orq"), []byte(strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;

command ValidationResult {
  accepted: bool = 1;
}

cube ValidateOrder {
  input CreateOrder;
  output ValidationResult;
}
`)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workflowPath, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	server := New(workflowPath, "")
	handler := server.Handler()

	rec := perform(handler, http.MethodGet, "/api/v1/modeler/document", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected document response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	var state State
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	state.Document.Imports[0].Alias = "shared"

	payload, _ := json.Marshal(DocumentInput{
		SourceHash: state.SourceHash,
		Document:   state.Document,
	})
	rec = perform(handler, http.MethodPut, "/api/v1/modeler/document", payload)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected save-document response: code=%d body=%s", rec.Code, rec.Body.String())
	}

	updated, err := os.ReadFile(workflowPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`import "./cubes.orq" shared;`,
		`returns shared.ValidationResult;`,
		`call validate_order shared.ValidateOrder;`,
	} {
		if !strings.Contains(string(updated), want) {
			t.Fatalf("expected %q after alias propagation, got:\n%s", want, string(updated))
		}
	}
	if strings.Contains(string(updated), "steps.ValidateOrder") || strings.Contains(string(updated), "steps.ValidationResult") {
		t.Fatalf("expected old alias references to be rewritten, got:\n%s", string(updated))
	}
}

func TestModelerDocumentIncludesRemoteImportMetadataFromLocalCheckout(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	sharedPath := filepath.Join(repo, "contracts", "shared.orq")
	if err := os.MkdirAll(filepath.Dir(sharedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sharedPath, []byte(strings.TrimSpace(`syntax = "orq/v1";
package demo.shared.v1;

command SharedCommand {
  id: string = 1;
}

receiver SharedReceiver {
  accepts SharedCommand;
}
`)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	workflowPath := filepath.Join(repo, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte(strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;

import "github.com/QaraLabs/OrqFlow/contracts/shared.orq" shared;

flow CreateOrderFlow {
  start shared.SharedReceiver -> done;
  end ok done;
}
`)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "init")
	runGit(t, repo, "remote", "add", "origin", "git@github.com:QaraLabs/OrqFlow.git")

	server := New(workflowPath, "")
	handler := server.Handler()

	rec := perform(handler, http.MethodGet, "/api/v1/modeler/document", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected document response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"alias":"shared"`) ||
		!strings.Contains(body, `"kind":"remote"`) ||
		!strings.Contains(body, `"editable":false`) ||
		!strings.Contains(body, `"sourceRef":"`+sharedPath+`"`) ||
		!strings.Contains(body, `"name":"SharedReceiver"`) {
		t.Fatalf("expected remote import metadata and exports, got:\n%s", body)
	}
	if strings.Contains(body, `"resolvedPath":"`) {
		t.Fatalf("remote import should stay read-only and not expose resolvedPath for editing:\n%s", body)
	}
}

func TestModelerSaveDocumentRejectsInvalidDocument(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	source := strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  customer_id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> done;
  end ok done;
}
`) + "\n"
	if err := os.WriteFile(workflowPath, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	server := New(workflowPath, "")
	handler := server.Handler()

	rec := perform(handler, http.MethodGet, "/api/v1/modeler/document", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected document response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	var state State
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	state.Document.Package = ""

	payload, _ := json.Marshal(DocumentInput{
		SourceHash: state.SourceHash,
		Document:   state.Document,
	})
	rec = perform(handler, http.MethodPut, "/api/v1/modeler/document", payload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid document should return 422, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestUpdateEdgeAnnotationsRewritesFlowEdgeNotes(t *testing.T) {
	source := strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;

flow CreateOrderFlow {
  call validate_v2 ValidateOrder color blue -> route_order note "Old annotation";

  choose route_order color purple {
    when total > 100 -> manual_review;
    default -> auto_approve note "Old default";
  }

  task manual_review -> done;
  task auto_approve -> done note "Remove me";
  end ok done;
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
		`call validate_v2 ValidateOrder color blue -> route_order note "Updated linear edge";`,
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
  repeat retry_loop timeout 10m -> done color purple {
    again when status == "retry" after 1m -> validate_v2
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
	if !strings.Contains(updated, `again when status == "retry" after 1m -> validate_v2 note "Try again"`) {
		t.Fatalf("expected underscore DSL identifiers to match hyphen runtime ids:\n%s", updated)
	}
}

func TestUpdateEdgeAnnotationsRewritesFinalGatewayHeaderEdges(t *testing.T) {
	source := strings.TrimSpace(`flow CreateOrderFlow {
  join aggregate wait all {
    audit_done
    notify_done
  } -> done note "Old join";
  repeat poll timeout 10m -> failed color purple {
    again when status == "pending" after 1m -> poll
    exit default -> done
  }
  end ok done
  end failure failed
}
`) + "\n"

	updated, err := updateEdgeAnnotations(source, "CreateOrderFlow", []LayoutEdge{
		{EdgeID: "aggregate->done", From: "aggregate", To: "done", Annotation: "Branches joined"},
		{EdgeID: "poll->failed", From: "poll", To: "failed", Annotation: "Timed out"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`} -> done note "Branches joined";`,
		`repeat poll timeout 10m -> failed note "Timed out" color purple {`,
	} {
		if !strings.Contains(updated, want) {
			t.Fatalf("expected %q in:\n%s", want, updated)
		}
	}
}

func TestUpdateEdgeAnnotationsCanMaterializeImplicitSequentialEdges(t *testing.T) {
	source := strings.TrimSpace(`flow CreateOrderFlow {
  call price PriceOrder color blue
  task review_note ReviewOrder color amber;
  choose finish_route {
    when customer_id != "" -> done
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
	if !strings.Contains(updated, `task review_note ReviewOrder color amber -> finish_route note "Ready to finish";`) {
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
  start CreateOrderReceiver -> finish;
  end ok finish returns start.output;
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
  start CreateOrderReceiver -> validate_order
  call validate_order ValidateOrder -> done note "Old note"
  end ok done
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
	if !strings.Contains(string(updated), `call validate_order ValidateOrder -> done note "Saved from modeler"`) {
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

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
	}
}
