package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/operator"
	appruntime "github.com/QaraLabs/OrqFlow/apps/backend/internal/runtime"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

func TestHandlerHealthReadyAndWorkflows(t *testing.T) {
	service := newFakeService()
	handler := New(service)

	rec := perform(handler, http.MethodGet, "/healthz", "")
	if rec.Code != http.StatusOK || rec.Header().Get("X-Request-ID") == "" {
		t.Fatalf("unexpected health response: code=%d headers=%v body=%s", rec.Code, rec.Header(), rec.Body.String())
	}

	rec = perform(handler, http.MethodGet, "/readyz", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ready"`) {
		t.Fatalf("unexpected ready response: code=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = perform(handler, http.MethodGet, "/api/v1/workflows", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"TestFlow"`) {
		t.Fatalf("unexpected workflows response: code=%d body=%s", rec.Code, rec.Body.String())
	}

	oldSnapshot := service.version
	oldSnapshot.CommitHash = "old12345"
	oldSnapshot.ShortCommitHash = "old12345"
	oldSnapshot.Definition.Name = "OldFlow"
	service.workflows = append(service.workflows, oldSnapshot)
	rec = perform(handler, http.MethodGet, "/api/v1/workflows/OldFlow", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"OldFlow"`) {
		t.Fatalf("unexpected workflow version response: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlerWorkflowRequestsAndOpenAPIAreExplicitAndCaseSensitive(t *testing.T) {
	service := newFakeService()
	service.workflows[0].Definition.Entry = workflow.EntrySpec{
		Schema:  map[string]any{"type": "object", "required": []any{"orderId"}},
		Example: map[string]any{"orderId": "order-1"},
	}
	service.workflows[0].Definition.Blocks = append(service.workflows[0].Definition.Blocks, workflow.BlockSpec{
		ID: "decision", Title: "DecideApplicationReceiver", Kind: workflow.BlockKindReceive, Topic: "decide-application-receiver",
		Input: workflow.EntrySpec{Schema: map[string]any{"type": "object", "required": []any{"approved"}}, Example: map[string]any{"approved": true}},
	})
	handler := New(service)

	for _, path := range []string{
		"/api/v1/workflows/testflow",
		"/api/v1/openapi.json?workflowId=testflow",
	} {
		rec := perform(handler, http.MethodGet, path, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s should be case-sensitive: code=%d body=%s", path, rec.Code, rec.Body.String())
		}
	}

	rec := perform(handler, http.MethodPost, "/api/v1/requests", `{"orderId":"order-1"}`)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("implicit request creation should be unavailable: code=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = perform(handler, http.MethodGet, "/openapi.json?workflowId=TestFlow", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"openapi":"3.1.0"`) || !strings.Contains(rec.Body.String(), `"/api/v1/workflows/TestFlow/requests"`) || !strings.Contains(rec.Body.String(), `"orderId":"order-1"`) || !strings.Contains(rec.Body.String(), `"X-OrqFlow-Business-Key"`) {
		t.Fatalf("unexpected OpenAPI document: code=%d body=%s", rec.Code, rec.Body.String())
	}
	for _, want := range []string{`"/api/v1/messages/decide-application-receiver"`, `"/api/v1/requests/{requestId}/executions/{executionId}/messages/decide-application-receiver"`, `"approved":true`, `"not":{"required":["workflowId"]}`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("OpenAPI missing %s: body=%s", want, rec.Body.String())
		}
	}
}

func TestHandlerServesWebAssets(t *testing.T) {
	webDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(webDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<html>orqflow web</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "assets", "app.js"), []byte("console.log('orqflow')"), 0o644); err != nil {
		t.Fatal(err)
	}
	handler := New(newFakeService(), Options{WebDir: webDir})

	for _, path := range []string{"/", "/jobs", "/swagger"} {
		rec := perform(handler, http.MethodGet, path, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "orqflow web") {
			t.Fatalf("unexpected web response for %s: code=%d body=%s", path, rec.Code, rec.Body.String())
		}
	}

	rec := perform(handler, http.MethodGet, "/assets/app.js", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "orqflow") {
		t.Fatalf("unexpected asset response: code=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = perform(handler, http.MethodGet, "/api/v1/missing", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown API route should not serve web fallback: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlerRequestsReceiveAndOperatorActions(t *testing.T) {
	service := newFakeService()
	handler := New(service)

	rec := performWithBusinessKey(handler, http.MethodPost, "/api/v1/workflows/TestFlow/requests", `{"customer_id":"c-1"}`, "order-1")
	if rec.Code != http.StatusCreated {
		t.Fatalf("unexpected create response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if service.lastCorrelation == "" {
		t.Fatalf("expected correlation id to be propagated")
	}
	if service.lastWorkflowID != "TestFlow" || !strings.Contains(rec.Body.String(), `"businessKey":"order-1"`) {
		t.Fatalf("expected workflow id and business key: workflow=%q body=%s", service.lastWorkflowID, rec.Body.String())
	}

	rec = perform(handler, http.MethodGet, "/api/v1/operator/requests/search?workflowId=TestFlow&requestSearch=c-1&pageSize=1", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":1`) {
		t.Fatalf("unexpected search response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if service.lastSearch.WorkflowID != "TestFlow" {
		t.Fatalf("expected workflowId query filter, got %+v", service.lastSearch)
	}

	rec = perform(handler, http.MethodPost, "/api/v1/requests/req-1/executions/exec-1/messages/approval", `{"payload":{"approved":true}}`)
	if rec.Code != http.StatusOK || service.lastReceiveTopic != "approval" {
		t.Fatalf("unexpected receive response: code=%d topic=%q body=%s", rec.Code, service.lastReceiveTopic, rec.Body.String())
	}

	rec = perform(handler, http.MethodPost, "/tasks/review-order/complete", `{"requestId":"req-1","taskId":"task-1","output":{"approved":true}}`)
	if rec.Code != http.StatusOK || service.lastTask.Topic != "review-order" || service.lastTask.TaskID != "task-1" {
		t.Fatalf("unexpected task completion response: code=%d task=%+v body=%s", rec.Code, service.lastTask, rec.Body.String())
	}

	rec = perform(handler, http.MethodPost, "/api/v1/operator/requests/req-1/actions", `{"action":"cancel","expectedRevision":1}`)
	if rec.Code != http.StatusOK || service.lastAction.Action != "cancel" {
		t.Fatalf("unexpected operator action response: code=%d action=%+v body=%s", rec.Code, service.lastAction, rec.Body.String())
	}
}

func TestHandlerOperatorRequestsAreReadOnly(t *testing.T) {
	service := newFakeService()
	handler := New(service)
	rec := perform(handler, http.MethodPost, "/api/v1/operator/requests", `{"customer_id":"c-1"}`)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("operator create should be unavailable: code=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = perform(handler, http.MethodGet, "/api/v1/operator/runtime", "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "operatorCreateRequestsEnabled") {
		t.Fatalf("runtime summary should not expose a create flag: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlerDeploymentsRequiresTokenAndDeploys(t *testing.T) {
	service := newFakeService()
	handler := New(service, Options{DeployToken: "secret"})
	body := `{"source":{"type":"git","remote":"https://example.com/acme/backend.git","commitHash":"abc123456789","path":"workflow.orq"}}`

	rec := perform(handler, http.MethodPost, "/api/v1/deployments", body)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("deployment without token should be unauthorized: code=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = performWithAuth(handler, http.MethodPost, "/api/v1/deployments", body, "wrong")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("deployment with wrong token should be unauthorized: code=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = performWithAuth(handler, http.MethodPost, "/api/v1/deployments", body, "secret")
	if rec.Code != http.StatusCreated || service.deployment.Source.Remote != "https://example.com/acme/backend.git" {
		t.Fatalf("unexpected deployment response: code=%d deployment=%+v body=%s", rec.Code, service.deployment, rec.Body.String())
	}
}

func TestHandlerControlTokenProtectsOperatorAndDeployment(t *testing.T) {
	service := newFakeService()
	handler := New(service, Options{ControlToken: "control", DeployToken: "legacy"})
	body := `{"source":{"type":"git","remote":"https://example.com/acme/backend.git","commitHash":"abc123456789","path":"workflow.orq"}}`

	for _, path := range []string{"/api/v1/operator/runtime", "/api/v1/operator/requests/search"} {
		rec := perform(handler, http.MethodGet, path, "")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s without token should be unauthorized: code=%d body=%s", path, rec.Code, rec.Body.String())
		}
		rec = performWithAuth(handler, http.MethodGet, path, "", "wrong")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s with wrong token should be unauthorized: code=%d body=%s", path, rec.Code, rec.Body.String())
		}
		rec = performWithAuth(handler, http.MethodGet, path, "", "control")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s with control token should succeed: code=%d body=%s", path, rec.Code, rec.Body.String())
		}
	}

	rec := performWithAuth(handler, http.MethodPost, "/api/v1/deployments", body, "legacy")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("deployment should ignore legacy token when control token is set: code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = performWithAuth(handler, http.MethodPost, "/api/v1/deployments", body, "control")
	if rec.Code != http.StatusCreated {
		t.Fatalf("deployment with control token should succeed: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlerDeploymentsAcceptsLocalSource(t *testing.T) {
	service := newFakeService()
	handler := New(service)
	body := `{"source":{"type":"local","path":"workflow.orq","content":"syntax = \"orq/v1\";"}}`

	rec := perform(handler, http.MethodPost, "/api/v1/deployments", body)
	if rec.Code != http.StatusCreated || service.deployment.Source.Type != "local" || service.deployment.Source.Content == "" {
		t.Fatalf("unexpected local deployment response: code=%d deployment=%+v body=%s", rec.Code, service.deployment, rec.Body.String())
	}
}

func TestHandlerInvalidDecodedBodies(t *testing.T) {
	for _, item := range []struct {
		name    string
		method  string
		path    string
		body    string
		code    APIErrorCode
		message string
	}{
		{
			name:    "create request",
			method:  http.MethodPost,
			path:    routeWorkflows + "/TestFlow/requests",
			body:    `{`,
			code:    ErrorCodeInvalidRequest,
			message: "invalid request body",
		},
		{
			name:    "receive message",
			method:  http.MethodPost,
			path:    "/api/v1/requests/req-1/executions/exec-1/messages/approval",
			body:    `{`,
			code:    ErrorCodeInvalidRequest,
			message: "invalid receive payload",
		},
		{
			name:    "operator action",
			method:  http.MethodPost,
			path:    "/api/v1/operator/requests/req-1/actions",
			body:    `{`,
			code:    ErrorCodeInvalidRequest,
			message: "invalid operator action payload",
		},
		{
			name:    "deployment",
			method:  http.MethodPost,
			path:    routeDeployments,
			body:    `{`,
			code:    ErrorCodeInvalidDeployment,
			message: "invalid deployment request body",
		},
	} {
		t.Run(item.name, func(t *testing.T) {
			rec := perform(New(newFakeService()), item.method, item.path, item.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("got %d want %d body=%s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), `"code":"`+string(item.code)+`"`) {
				t.Fatalf("expected error code %q, got %s", item.code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), item.message) {
				t.Fatalf("expected message %q, got %s", item.message, rec.Body.String())
			}
		})
	}
}

func TestHandlerOperatorReadEndpoints(t *testing.T) {
	service := newFakeService()
	handler := New(service)

	for _, item := range []struct {
		method string
		path   string
		want   string
	}{
		{http.MethodGet, "/metrics", "orqflow_runtime_up 1"},
		{http.MethodGet, "/api/v1/system/info", "goVersion"},
		{http.MethodGet, "/api/v1/operator/requests", `"requestId":"req-1"`},
		{http.MethodGet, "/api/v1/operator/runtime", `"activeRequests"`},
		{http.MethodGet, "/api/v1/operator/stream", `"eventId":"event-1"`},
	} {
		rec := perform(handler, item.method, item.path, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), item.want) {
			t.Fatalf("%s %s unexpected response: code=%d body=%s", item.method, item.path, rec.Code, rec.Body.String())
		}
	}
}

func TestHandlerReadinessUnavailable(t *testing.T) {
	service := newFakeService()
	service.err = errors.New("store down")
	handler := New(service)
	rec := perform(handler, http.MethodGet, "/readyz", "")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"status":"not_ready"`) {
		t.Fatalf("unexpected unavailable ready response: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlerErrorsAndMethodGuards(t *testing.T) {
	service := newFakeService()
	service.err = workflow.ErrNotFound
	handler := New(service)

	rec := perform(handler, http.MethodPost, "/api/v1/workflows/TestFlow/requests", `{`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid json should be bad request, got %d", rec.Code)
	}

	rec = perform(handler, http.MethodGet, "/api/v1/requests/missing", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("not found should map to 404, got %d body=%s", rec.Code, rec.Body.String())
	}

	rec = perform(handler, http.MethodPost, "/api/v1/workflows", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("unexpected method guard status %d", rec.Code)
	}
}

func TestHandlerMethodGuardsAndNotFoundRoutes(t *testing.T) {
	handler := New(newFakeService())

	for _, item := range []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodPost, "/api/v1/workflows", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/v1/deployments", http.StatusMethodNotAllowed},
		{http.MethodPatch, "/api/v1/requests", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/v1/requests", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/v1/requests/req-1/executions/exec-1/messages/approval", http.StatusNotFound},
		{http.MethodGet, "/api/v1/requests/req-1/extra", http.StatusNotFound},
		{http.MethodPatch, "/api/v1/operator/requests", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/v1/operator/requests/search", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/v1/operator/runtime", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/v1/operator/stream", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/v1/operator/requests/req-1/actions", http.StatusNotFound},
		{http.MethodPost, "/api/v1/operator/requests/req-1/retry", http.StatusNotFound},
	} {
		rec := perform(handler, item.method, item.path, "")
		if rec.Code != item.want {
			t.Fatalf("%s %s: got %d want %d body=%s", item.method, item.path, rec.Code, item.want, rec.Body.String())
		}
	}
}

func TestHandlerRequestValidationAndServiceErrors(t *testing.T) {
	for _, item := range []struct {
		name    string
		service *fakeService
		method  string
		path    string
		body    string
		want    int
		code    string
	}{
		{
			name:    "create validation",
			service: withErr(newFakeService(), workflow.ValidationErrors{Issues: []workflow.ValidationIssue{{Message: "customer_id is required"}}}),
			method:  http.MethodPost,
			path:    "/api/v1/workflows/TestFlow/requests",
			body:    `{"customer_id":""}`,
			want:    http.StatusBadRequest,
			code:    `"code":"validation_failed"`,
		},
		{
			name:    "list requests error",
			service: withErr(newFakeService(), errors.New("list failed")),
			method:  http.MethodGet,
			path:    "/api/v1/requests",
			want:    http.StatusInternalServerError,
			code:    `"code":"internal_error"`,
		},
		{
			name:    "request by id error",
			service: withErr(newFakeService(), workflow.ErrNotFound),
			method:  http.MethodGet,
			path:    "/api/v1/requests/missing",
			want:    http.StatusNotFound,
			code:    `"code":"not_found"`,
		},
		{
			name:    "receive invalid state",
			service: withErr(newFakeService(), workflow.ErrInvalidReceiveState),
			method:  http.MethodPost,
			path:    "/api/v1/requests/req-1/executions/exec-1/messages/approval",
			body:    `{"payload":{"approved":true}}`,
			want:    http.StatusBadRequest,
			code:    `"code":"invalid_request"`,
		},
		{
			name:    "task invalid state",
			service: withErr(newFakeService(), workflow.ErrInvalidTaskState),
			method:  http.MethodPost,
			path:    "/tasks/review-order/complete",
			body:    `{"requestId":"req-1","taskId":"task-1"}`,
			want:    http.StatusBadRequest,
			code:    `"code":"invalid_request"`,
		},
		{
			name:    "operator search list error",
			service: withErr(newFakeService(), errors.New("search failed")),
			method:  http.MethodGet,
			path:    "/api/v1/operator/requests/search",
			want:    http.StatusInternalServerError,
			code:    `"code":"internal_error"`,
		},
		{
			name:    "operator runtime error",
			service: withErr(newFakeService(), errors.New("runtime failed")),
			method:  http.MethodGet,
			path:    "/api/v1/operator/runtime",
			want:    http.StatusInternalServerError,
			code:    `"code":"internal_error"`,
		},
		{
			name:    "operator stream error",
			service: withErr(newFakeService(), errors.New("stream failed")),
			method:  http.MethodGet,
			path:    "/api/v1/operator/stream",
			want:    http.StatusInternalServerError,
			code:    `"code":"internal_error"`,
		},
	} {
		t.Run(item.name, func(t *testing.T) {
			rec := perform(New(item.service), item.method, item.path, item.body)
			if rec.Code != item.want {
				t.Fatalf("got %d want %d body=%s", rec.Code, item.want, rec.Body.String())
			}
			if item.code != "" && !strings.Contains(rec.Body.String(), item.code) {
				t.Fatalf("expected body to contain %s, got %s", item.code, rec.Body.String())
			}
		})
	}

	handler := New(newFakeService())
	rec := perform(handler, http.MethodPost, "/api/v1/requests/req-1/executions/exec-1/messages/approval", `{`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid receive payload") {
		t.Fatalf("unexpected invalid receive response: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlerOperatorActionErrors(t *testing.T) {
	for _, item := range []struct {
		name string
		path string
		body string
		err  error
		want int
		code string
	}{
		{
			name: "invalid action json",
			path: "/api/v1/operator/requests/req-1/actions",
			body: `{`,
			want: http.StatusBadRequest,
			code: "invalid operator action payload",
		},
		{
			name: "invalid operator action",
			path: "/api/v1/operator/requests/req-1/actions",
			body: `{"action":"","expectedRevision":1}`,
			err:  workflow.ErrInvalidOperator,
			want: http.StatusBadRequest,
			code: `"code":"invalid_request"`,
		},
		{
			name: "conflicting operator action",
			path: "/api/v1/operator/requests/req-1/actions",
			body: `{"action":"cancel","expectedRevision":0}`,
			err:  appruntime.ErrConflict,
			want: http.StatusConflict,
			code: `"code":"conflict"`,
		},
	} {
		t.Run(item.name, func(t *testing.T) {
			service := newFakeService()
			service.err = item.err
			rec := perform(New(service), http.MethodPost, item.path, item.body)
			if rec.Code != item.want {
				t.Fatalf("got %d want %d body=%s", rec.Code, item.want, rec.Body.String())
			}
			if item.code != "" && !strings.Contains(rec.Body.String(), item.code) {
				t.Fatalf("expected body to contain %s, got %s", item.code, rec.Body.String())
			}
		})
	}
}

func TestHandlerDeploymentValidationErrors(t *testing.T) {
	for _, item := range []struct {
		name string
		body string
		want string
	}{
		{name: "invalid json", body: `{`, want: "invalid deployment request body"},
		{name: "missing path", body: `{"source":{"type":"git","remote":"https://example.com/repo.git","commitHash":"abc123"}}`, want: "deployment source must include a .orq, .orq.json, or .bpmn path"},
		{name: "non orq path", body: `{"source":{"type":"git","remote":"https://example.com/repo.git","commitHash":"abc123","path":"workflow.yaml"}}`, want: "deployment source must include a .orq, .orq.json, or .bpmn path"},
		{name: "git missing remote", body: `{"source":{"type":"git","commitHash":"abc123","path":"workflow.orq"}}`, want: "git deployment source must include remote and commitHash"},
		{name: "git missing commit", body: `{"source":{"type":"git","remote":"https://example.com/repo.git","path":"workflow.orq"}}`, want: "git deployment source must include remote and commitHash"},
		{name: "local missing content", body: `{"source":{"type":"local","path":"workflow.orq","content":"  "}}`, want: "local deployment source must include content"},
		{name: "bad source type", body: `{"source":{"type":"archive","path":"workflow.orq"}}`, want: "deployment source type must be git or local"},
	} {
		t.Run(item.name, func(t *testing.T) {
			rec := perform(New(newFakeService()), http.MethodPost, "/api/v1/deployments", item.body)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), item.want) {
				t.Fatalf("unexpected deployment validation response: code=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}

	service := withErr(newFakeService(), workflow.ValidationErrors{Issues: []workflow.ValidationIssue{{Message: "bad workflow"}}})
	body := `{"source":{"type":"local","path":"workflow.orq","content":"syntax = \"orq/v1\";"}}`
	rec := perform(New(service), http.MethodPost, "/api/v1/deployments", body)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"validation_failed"`) {
		t.Fatalf("unexpected deployment service validation response: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlerNoActiveWorkflowResponses(t *testing.T) {
	service := withErr(newFakeService(), workflow.ErrNoActiveWorkflow)
	handler := New(service)

	for _, path := range []string{"/api/v1/workflows"} {
		rec := perform(handler, http.MethodGet, path, "")
		if rec.Code != http.StatusOK || rec.Body.String() != "[]\n" {
			t.Fatalf("%s unexpected response: code=%d body=%s", path, rec.Code, rec.Body.String())
		}
	}

	rec := perform(handler, http.MethodGet, "/readyz", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"awaiting_workflow"`) {
		t.Fatalf("unexpected awaiting workflow readiness: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlerReadinessAwaitsAnEmptyWorkflowList(t *testing.T) {
	service := newFakeService()
	service.workflows = nil
	rec := perform(New(service), http.MethodGet, "/readyz", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"awaiting_workflow"`) || !strings.Contains(rec.Body.String(), `"activeWorkflow":{"ok":false}`) {
		t.Fatalf("unexpected empty workflow readiness: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func perform(handler http.Handler, method, target, body string) *httptest.ResponseRecorder {
	return performWithAuth(handler, method, target, body, "")
}

func performWithAuth(handler http.Handler, method, target, body string, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func performWithBusinessKey(handler http.Handler, method, target, body, businessKey string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-OrqFlow-Business-Key", businessKey)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func withErr(service *fakeService, err error) *fakeService {
	service.err = err
	return service
}

type fakeService struct {
	err              error
	requests         []workflow.Request
	version          workflow.WorkflowSnapshot
	workflows        []workflow.WorkflowSnapshot
	versionsByCommit map[string]workflow.WorkflowSnapshot
	deployment       workflow.WorkflowDeployment
	lastCorrelation  string
	lastWorkflowID   string
	lastReceiveTopic string
	lastTask         workflow.TaskCompletionInput
	lastAction       appruntime.OperatorAction
	lastActivate     workflow.ActivateJobsInput
	lastCompleteJob  workflow.CompleteJobInput
	lastFailJob      workflow.FailJobInput
	lastExtendJob    workflow.LeaseJobInput
	lastReleaseJob   workflow.LeaseJobInput
	lastSearch       operator.SearchInput
}

func newFakeService() *fakeService {
	now := time.Now().UTC()
	version := workflow.WorkflowSnapshot{
		CommitHash:      "abc12345",
		ShortCommitHash: "abc12345",
		SourceRef:       "workflow.orq",
		Definition: workflow.WorkflowDefinition{
			Name: "TestFlow",
			Entry: workflow.EntrySpec{Schema: map[string]any{
				workflow.SchemaKeyType: string(workflow.SchemaTypeObject),
			}},
			Blocks: []workflow.BlockSpec{
				{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{{ID: "start->finish", From: "start", To: "finish"}}},
				{ID: "finish", Kind: workflow.BlockKindFinish},
			},
		},
	}
	return &fakeService{
		version:   version,
		workflows: []workflow.WorkflowSnapshot{version},
		versionsByCommit: map[string]workflow.WorkflowSnapshot{
			version.CommitHash: version,
		},
		requests: []workflow.Request{{
			RequestID:               "req-1",
			WorkflowID:              "TestFlow",
			Status:                  workflow.RequestStatusActive,
			Context:                 map[string]any{"customer_id": "c-1"},
			Blocks:                  map[string]workflow.BlockState{},
			WorkflowName:            "TestFlow",
			WorkflowCommitHash:      "abc12345",
			WorkflowShortCommitHash: "abc12345",
			WorkflowSourceRef:       "workflow.orq",
			Revision:                1,
			CreatedAt:               now,
			UpdatedAt:               now,
		}},
	}
}

func (s *fakeService) CreateWorkflowRequest(_ context.Context, workflowID string, payload map[string]any, correlationID string) (workflow.Request, error) {
	s.lastCorrelation = correlationID
	s.lastWorkflowID = workflowID
	request := s.requests[0]
	request.Context = payload
	request.WorkflowName = workflowID
	return request, s.err
}

func (s *fakeService) CreateWorkflowRequestWithBusinessKey(ctx context.Context, workflowID string, payload map[string]any, businessKey, correlationID string) (workflow.Request, error) {
	request, err := s.CreateWorkflowRequest(ctx, workflowID, payload, correlationID)
	request.BusinessKey = businessKey
	return request, err
}

func (s *fakeService) GetRequest(context.Context, string) (workflow.Request, error) {
	return s.requests[0], s.err
}

func (s *fakeService) ListRequests(context.Context, bool, int) ([]workflow.Request, error) {
	return s.requests, s.err
}

func (s *fakeService) SearchRequests(_ context.Context, input operator.SearchInput) (operator.RequestsPage, error) {
	s.lastSearch = input
	return operator.SearchRequests(s.requests, input), s.err
}

func (s *fakeService) RuntimeSummary(context.Context) (workflow.RuntimeSummary, error) {
	return workflow.RuntimeSummary{RecentEvents: []workflow.RequestEvent{{EventID: "event-1"}}, WorkflowDefinition: s.version.Definition}, s.err
}

func (s *fakeService) ListJobs(context.Context, int) ([]workflow.ServiceCallResult, error) {
	return []workflow.ServiceCallResult{{IdempotencyKey: "job-1", Topic: "orders", Status: workflow.ServiceCallStatusAvailable}}, s.err
}

func (s *fakeService) ActivateJobs(_ context.Context, input workflow.ActivateJobsInput) ([]workflow.ServiceCallResult, error) {
	s.lastActivate = input
	return []workflow.ServiceCallResult{{IdempotencyKey: "job-1", WorkerID: input.WorkerID, Topic: input.Topics[0], LeaseToken: "lease-1"}}, s.err
}

func (s *fakeService) CompleteJob(_ context.Context, _ string, input workflow.CompleteJobInput) (workflow.ServiceCallResult, error) {
	s.lastCompleteJob = input
	return workflow.ServiceCallResult{IdempotencyKey: "job-1", Status: workflow.ServiceCallStatusCompleted}, s.err
}

func (s *fakeService) FailJob(_ context.Context, _ string, input workflow.FailJobInput) (workflow.ServiceCallResult, error) {
	s.lastFailJob = input
	return workflow.ServiceCallResult{IdempotencyKey: "job-1", Status: workflow.ServiceCallStatusFailed}, s.err
}

func (s *fakeService) ExtendJob(_ context.Context, _ string, input workflow.LeaseJobInput) (workflow.ServiceCallResult, error) {
	s.lastExtendJob = input
	return workflow.ServiceCallResult{IdempotencyKey: "job-1", LeaseToken: input.LeaseToken}, s.err
}

func (s *fakeService) ReleaseJob(_ context.Context, _ string, input workflow.LeaseJobInput) (workflow.ServiceCallResult, error) {
	s.lastReleaseJob = input
	return workflow.ServiceCallResult{IdempotencyKey: "job-1", Status: workflow.ServiceCallStatusAvailable}, s.err
}

func (s *fakeService) HandleReceive(_ context.Context, _, _, topic string, _ map[string]any, correlationID string) (workflow.Request, error) {
	s.lastReceiveTopic = topic
	s.lastCorrelation = correlationID
	return s.requests[0], s.err
}

func (s *fakeService) HandleReceiveWithID(_ context.Context, _, _, _, topic string, _ map[string]any, correlationID string) (workflow.Request, error) {
	s.lastReceiveTopic = topic
	s.lastCorrelation = correlationID
	return s.requests[0], s.err
}

func (s *fakeService) CorrelateMessage(_ context.Context, _, _, topic string, _ map[string]any, correlationID string) (workflow.Request, error) {
	s.lastReceiveTopic = topic
	s.lastCorrelation = correlationID
	return s.requests[0], s.err
}

func (s *fakeService) CorrelateMessageWithID(_ context.Context, _, _, _, topic string, _ map[string]any, correlationID string) (workflow.Request, error) {
	s.lastReceiveTopic = topic
	s.lastCorrelation = correlationID
	return s.requests[0], s.err
}

func (s *fakeService) PublishMessage(_ context.Context, _ appruntime.PublishMessageInput) (appruntime.MessageReceipt, error) {
	return appruntime.MessageReceipt{MessageID: "message-1", Status: "pending"}, s.err
}

func (s *fakeService) UpdateVariables(_ context.Context, _ string, _ workflow.UpdateVariablesInput, correlationID string) (workflow.Request, error) {
	s.lastCorrelation = correlationID
	return s.requests[0], s.err
}

func (s *fakeService) CompleteTask(_ context.Context, input workflow.TaskCompletionInput, correlationID string) (workflow.Request, error) {
	s.lastTask = input
	s.lastCorrelation = correlationID
	return s.requests[0], s.err
}

func (s *fakeService) ListTasks(_ context.Context, _ string, page, pageSize int) (workflow.TaskListPage, error) {
	return workflow.TaskListPage{Page: page, PageSize: pageSize}, s.err
}

func (s *fakeService) ClaimTask(_ context.Context, input workflow.TaskClaimInput, correlationID string) (workflow.Request, error) {
	s.lastCorrelation = correlationID
	return s.requests[0], s.err
}

func (s *fakeService) ListRequestEvents(_ context.Context, _ string, page, pageSize int) (workflow.RequestEventPage, error) {
	return workflow.RequestEventPage{Page: page, PageSize: pageSize}, s.err
}

func (s *fakeService) WorkflowVersions(_ context.Context, _ string) ([]workflow.WorkflowSnapshot, error) {
	return s.workflows, s.err
}

func (s *fakeService) Snapshot(_ context.Context, _ string) (workflow.WorkflowSnapshot, error) {
	if len(s.workflows) == 0 {
		return workflow.WorkflowSnapshot{}, s.err
	}
	return s.workflows[0], s.err
}

func (s *fakeService) CompareWorkflowVersions(_ context.Context, _, _, _ string) (orqgraph.Diff, error) {
	return orqgraph.Diff{Changes: []orqgraph.Change{}}, s.err
}

func (s *fakeService) WorkflowOperatorOverview(_ context.Context, _, _ string) (workflow.WorkflowOverview, error) {
	return workflow.WorkflowOverview{Activity: []workflow.WorkflowActivityCount{}, Snapshots: []workflow.WorkflowSnapshotCount{}}, s.err
}

func (s *fakeService) PreviewMigration(_ context.Context, _ string, input appruntime.MigrationInput) (appruntime.MigrationPreview, error) {
	return appruntime.MigrationPreview{SourceSnapshotID: "source", TargetSnapshotID: input.TargetSnapshotID, ExpectedRevision: input.ExpectedRevision, CanMigrate: true, Issues: []orqgraph.Issue{}, Diff: orqgraph.Diff{Changes: []orqgraph.Change{}}}, s.err
}

func (s *fakeService) ApplyMigration(_ context.Context, _ string, _ appruntime.MigrationInput, correlationID string) (workflow.Request, error) {
	s.lastCorrelation = correlationID
	return s.requests[0], s.err
}

func (s *fakeService) ApplyOperatorAction(_ context.Context, _ string, action appruntime.OperatorAction) (workflow.Request, error) {
	s.lastAction = action
	if errors.Is(s.err, workflow.ErrNotFound) {
		return workflow.Request{}, nil
	}
	return s.requests[0], s.err
}

func (s *fakeService) ListWorkflows(context.Context) ([]workflow.WorkflowSnapshot, error) {
	return s.workflows, s.err
}

func (s *fakeService) Workflow(_ context.Context, workflowID string) (workflow.WorkflowSnapshot, error) {
	if s.err != nil {
		return workflow.WorkflowSnapshot{}, s.err
	}
	for _, snapshot := range s.workflows {
		if snapshot.Definition.Name == workflowID {
			return snapshot, nil
		}
	}
	return workflow.WorkflowSnapshot{}, workflow.ErrNotFound
}

func (s *fakeService) DeployWorkflow(_ context.Context, input workflow.CreateDeploymentInput) (workflow.WorkflowDeployment, error) {
	s.deployment = workflow.WorkflowDeployment{DeploymentID: "dep-1", Status: workflow.WorkflowDeploymentStatusActive, Source: input.Source, Snapshot: s.version, CreatedAt: time.Now().UTC()}
	return s.deployment, s.err
}
