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
)

func TestHandlerHealthReadyWorkflowAndOpenAPI(t *testing.T) {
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

	rec = perform(handler, http.MethodGet, "/api/v1/workflow", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"shortCommitHash":"abc12345"`) {
		t.Fatalf("unexpected workflow response: code=%d body=%s", rec.Code, rec.Body.String())
	}

	oldSnapshot := service.version
	oldSnapshot.CommitHash = "old12345"
	oldSnapshot.ShortCommitHash = "old12345"
	oldSnapshot.Definition.Name = "OldFlow"
	service.versionsByCommit[oldSnapshot.CommitHash] = oldSnapshot
	rec = perform(handler, http.MethodGet, "/api/v1/workflow?commitHash=old12345", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"OldFlow"`) {
		t.Fatalf("unexpected workflow version response: code=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = perform(handler, http.MethodGet, "/api/v1/openapi.json", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"openapi":"3.1.0"`) || !strings.Contains(rec.Body.String(), `"/tasks/{taskTopic}/complete"`) {
		t.Fatalf("unexpected openapi response: code=%d body=%s", rec.Code, rec.Body.String())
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

	for _, path := range []string{"/", "/runtime", "/modeler"} {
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

	rec := perform(handler, http.MethodPost, "/api/v1/requests", `{"customer_id":"c-1"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("unexpected create response: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if service.lastCorrelation == "" {
		t.Fatalf("expected correlation id to be propagated")
	}

	rec = perform(handler, http.MethodGet, "/api/v1/operator/requests/search?requestSearch=c-1&pageSize=1", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":1`) {
		t.Fatalf("unexpected search response: code=%d body=%s", rec.Code, rec.Body.String())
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

func TestHandlerOperatorCreateRequestsFlag(t *testing.T) {
	service := newFakeService()
	handler := New(service)
	rec := perform(handler, http.MethodPost, "/api/v1/operator/requests", `{"customer_id":"c-1"}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("operator create should be disabled by default: code=%d body=%s", rec.Code, rec.Body.String())
	}

	handler = New(service, Options{OperatorCreateRequestsEnabled: true})
	rec = perform(handler, http.MethodPost, "/api/v1/operator/requests", `{"customer_id":"c-2"}`)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"customer_id":"c-2"`) {
		t.Fatalf("unexpected enabled operator create response: code=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = perform(handler, http.MethodGet, "/api/v1/operator/runtime", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"operatorCreateRequestsEnabled":true`) {
		t.Fatalf("runtime summary should expose create flag: code=%d body=%s", rec.Code, rec.Body.String())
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
		options Options
		code    APIErrorCode
		message string
	}{
		{
			name:    "create request",
			method:  http.MethodPost,
			path:    routeRequests,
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
			name:    "operator create request",
			method:  http.MethodPost,
			path:    routeOperatorRequests,
			body:    `{`,
			options: Options{OperatorCreateRequestsEnabled: true},
			code:    ErrorCodeInvalidRequest,
			message: "invalid request body",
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
			name:    "operator teleport",
			method:  http.MethodPost,
			path:    "/api/v1/operator/requests/req-1/teleport",
			body:    `{`,
			code:    ErrorCodeInvalidRequest,
			message: "invalid teleport payload",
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
			rec := perform(New(newFakeService(), item.options), item.method, item.path, item.body)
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
		{http.MethodGet, "/api/v1/operator/runtime/queue", `"status":"ready"`},
		{http.MethodGet, "/api/v1/operator/workers", `"workerId":"worker-a"`},
		{http.MethodGet, "/api/v1/operator/stream", `"eventId":"event-1"`},
		{http.MethodGet, "/api/v1/operator/logs", `"message":"ok"`},
		{http.MethodGet, "/api/v1/operator/topics", `"topic":"validate-order"`},
	} {
		rec := perform(handler, item.method, item.path, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), item.want) {
			t.Fatalf("%s %s unexpected response: code=%d body=%s", item.method, item.path, rec.Code, rec.Body.String())
		}
	}

	rec := perform(handler, http.MethodPost, "/api/v1/operator/requests/req-1/teleport", `{"targetWorkflowSnapshotId":"snapshot-def","targetWorkflowCommitHash":"def67890","targetBlockId":"review"}`)
	if rec.Code != http.StatusOK || service.lastTeleport.TargetWorkflowSnapshotID != "snapshot-def" || service.lastTeleport.TargetWorkflowCommitHash != "def67890" || service.lastTeleport.TargetBlockID != "review" || service.lastCorrelation == "" {
		t.Fatalf("unexpected teleport response: code=%d teleport=%+v correlation=%q body=%s", rec.Code, service.lastTeleport, service.lastCorrelation, rec.Body.String())
	}
}

func TestHandlerReadinessDegradedAndUnavailable(t *testing.T) {
	service := newFakeService()
	service.workflowStatus.Healthy = false
	handler := New(service)
	rec := perform(handler, http.MethodGet, "/readyz", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"degraded"`) {
		t.Fatalf("unexpected degraded ready response: code=%d body=%s", rec.Code, rec.Body.String())
	}

	service = newFakeService()
	service.err = errors.New("store down")
	handler = New(service)
	rec = perform(handler, http.MethodGet, "/readyz", "")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"status":"not_ready"`) {
		t.Fatalf("unexpected unavailable ready response: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlerErrorsAndMethodGuards(t *testing.T) {
	service := newFakeService()
	service.err = workflow.ErrNotFound
	handler := New(service)

	rec := perform(handler, http.MethodPost, "/api/v1/requests", `{`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid json should be bad request, got %d", rec.Code)
	}

	rec = perform(handler, http.MethodGet, "/api/v1/requests/missing", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("not found should map to 404, got %d body=%s", rec.Code, rec.Body.String())
	}

	rec = perform(handler, http.MethodPost, "/api/v1/workflow", "")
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
		{http.MethodPost, "/api/v1/workflow", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/v1/deployments", http.StatusMethodNotAllowed},
		{http.MethodPatch, "/api/v1/requests", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/v1/requests/req-1/executions/exec-1/messages/approval", http.StatusNotFound},
		{http.MethodGet, "/api/v1/requests/req-1/extra", http.StatusNotFound},
		{http.MethodPatch, "/api/v1/operator/requests", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/v1/operator/requests/search", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/v1/operator/runtime", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/v1/operator/runtime/queue", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/v1/operator/workers", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/v1/operator/stream", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/v1/operator/logs", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/v1/operator/topics", http.StatusMethodNotAllowed},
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
			path:    "/api/v1/requests",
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
			name:    "operator create invalid json",
			service: newFakeService(),
			method:  http.MethodPost,
			path:    "/api/v1/operator/requests",
			body:    `{`,
			want:    http.StatusBadRequest,
			code:    `"message":"invalid request body"`,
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
		{
			name:    "operator topics error",
			service: withErr(newFakeService(), errors.New("topics failed")),
			method:  http.MethodGet,
			path:    "/api/v1/operator/topics",
			want:    http.StatusInternalServerError,
			code:    `"code":"internal_error"`,
		},
		{
			name:    "operator logs method guard",
			service: newFakeService(),
			method:  http.MethodPost,
			path:    "/api/v1/operator/logs",
			want:    http.StatusMethodNotAllowed,
		},
	} {
		t.Run(item.name, func(t *testing.T) {
			rec := perform(New(item.service, Options{OperatorCreateRequestsEnabled: true}), item.method, item.path, item.body)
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

func TestHandlerOperatorActionAndTeleportErrors(t *testing.T) {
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
		{
			name: "invalid teleport json",
			path: "/api/v1/operator/requests/req-1/teleport",
			body: `{`,
			want: http.StatusBadRequest,
			code: "invalid teleport payload",
		},
		{
			name: "teleport no active workflow",
			path: "/api/v1/operator/requests/req-1/teleport",
			body: `{"targetBlockId":"review"}`,
			err:  appruntime.ErrNoActiveWorkflow,
			want: http.StatusConflict,
			code: `"code":"no_active_workflow"`,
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
		{name: "missing path", body: `{"source":{"type":"git","remote":"https://example.com/repo.git","commitHash":"abc123"}}`, want: "deployment source must include a .orq path"},
		{name: "non orq path", body: `{"source":{"type":"git","remote":"https://example.com/repo.git","commitHash":"abc123","path":"workflow.yaml"}}`, want: "deployment source must include a .orq path"},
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

	for _, path := range []string{"/api/v1/workflow", "/api/v1/openapi.json"} {
		rec := perform(handler, http.MethodGet, path, "")
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"no_active_workflow"`) {
			t.Fatalf("%s unexpected response: code=%d body=%s", path, rec.Code, rec.Body.String())
		}
	}

	rec := perform(handler, http.MethodGet, "/readyz", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"awaiting_workflow"`) {
		t.Fatalf("unexpected awaiting workflow readiness: code=%d body=%s", rec.Code, rec.Body.String())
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

func withErr(service *fakeService, err error) *fakeService {
	service.err = err
	return service
}

type fakeService struct {
	err              error
	requests         []workflow.Request
	version          workflow.WorkflowSnapshot
	versionsByCommit map[string]workflow.WorkflowSnapshot
	workflowStatus   workflow.RuntimeStatus
	deployment       workflow.WorkflowDeployment
	lastCorrelation  string
	lastReceiveTopic string
	lastTask         workflow.TaskCompletionInput
	lastAction       appruntime.OperatorAction
	lastTeleport     appruntime.TeleportInput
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
		version: version,
		versionsByCommit: map[string]workflow.WorkflowSnapshot{
			version.CommitHash: version,
		},
		workflowStatus: workflow.RuntimeStatus{
			ObservedAt:      now,
			Healthy:         true,
			CommitHash:      "abc12345",
			ShortCommitHash: "abc12345",
			SourceRef:       "workflow.orq",
		},
		requests: []workflow.Request{{
			RequestID:               "req-1",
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

func (s *fakeService) CreateRequest(_ context.Context, payload map[string]any, correlationID string) (workflow.Request, error) {
	s.lastCorrelation = correlationID
	request := s.requests[0]
	request.Context = payload
	return request, s.err
}

func (s *fakeService) GetRequest(context.Context, string) (workflow.Request, error) {
	return s.requests[0], s.err
}

func (s *fakeService) ListRequests(context.Context, bool, int) ([]workflow.Request, error) {
	return s.requests, s.err
}

func (s *fakeService) SearchRequests(_ context.Context, input operator.SearchInput) (operator.RequestsPage, error) {
	return operator.SearchRequests(s.requests, input), s.err
}

func (s *fakeService) RuntimeSummary(context.Context) (workflow.RuntimeSummary, error) {
	return workflow.RuntimeSummary{WorkflowStatus: s.workflowStatus, RecentEvents: []workflow.RequestEvent{{EventID: "event-1"}}, WorkflowDefinition: s.version.Definition}, s.err
}

func (s *fakeService) RuntimeQueue(context.Context) (workflow.RuntimeQueueSummary, error) {
	return workflow.RuntimeQueueSummary{Statuses: []workflow.RuntimeQueueStatus{{Status: workflow.WorkflowExecutionStatusReady, Count: 2}}}, s.err
}

func (s *fakeService) RuntimeWorkers(context.Context) ([]workflow.RuntimeWorkerSummary, error) {
	return []workflow.RuntimeWorkerSummary{{WorkerID: "worker-a", LeasedCount: 1, LastSeenAt: time.Now().UTC()}}, s.err
}

func (s *fakeService) RecentLogs() []workflow.LogEntry {
	return []workflow.LogEntry{{Level: "INFO", Message: "ok"}}
}

func (s *fakeService) HandleReceive(_ context.Context, _, _, topic string, _ map[string]any, correlationID string) (workflow.Request, error) {
	s.lastReceiveTopic = topic
	s.lastCorrelation = correlationID
	return s.requests[0], s.err
}

func (s *fakeService) CompleteTask(_ context.Context, input workflow.TaskCompletionInput, correlationID string) (workflow.Request, error) {
	s.lastTask = input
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

func (s *fakeService) TeleportRequest(_ context.Context, _ string, input appruntime.TeleportInput, correlationID string) (workflow.Request, error) {
	s.lastTeleport = input
	s.lastCorrelation = correlationID
	return s.requests[0], s.err
}

func (s *fakeService) TopicUsages(context.Context) ([]workflow.TopicUsage, error) {
	return []workflow.TopicUsage{{Topic: "validate-order", Kind: "cube", SafeToRemove: true}}, s.err
}

func (s *fakeService) ActiveWorkflow(context.Context) (workflow.WorkflowSnapshot, error) {
	return s.version, s.err
}

func (s *fakeService) WorkflowByCommitHash(_ context.Context, commitHash string) (workflow.WorkflowSnapshot, error) {
	if s.err != nil {
		return workflow.WorkflowSnapshot{}, s.err
	}
	snapshot, ok := s.versionsByCommit[commitHash]
	if !ok {
		return workflow.WorkflowSnapshot{}, workflow.ErrNotFound
	}
	return snapshot, nil
}

func (s *fakeService) DeployWorkflow(_ context.Context, input workflow.CreateDeploymentInput) (workflow.WorkflowDeployment, error) {
	s.deployment = workflow.WorkflowDeployment{DeploymentID: "dep-1", Status: workflow.WorkflowDeploymentStatusActive, Source: input.Source, Snapshot: s.version, CreatedAt: time.Now().UTC()}
	return s.deployment, s.err
}

func (s *fakeService) RuntimeStatus(context.Context) (workflow.RuntimeStatus, error) {
	return s.workflowStatus, s.err
}
