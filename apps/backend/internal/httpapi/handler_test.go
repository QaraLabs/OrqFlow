package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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

	rec = perform(handler, http.MethodGet, "/api/v1/openapi.json", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"openapi":"3.1.0"`) {
		t.Fatalf("unexpected openapi response: code=%d body=%s", rec.Code, rec.Body.String())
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

	req := httptest.NewRequest(http.MethodPost, "/api/v1/deployments", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer secret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || service.deployment.Source.Remote != "https://example.com/acme/backend.git" {
		t.Fatalf("unexpected deployment response: code=%d deployment=%+v body=%s", rec.Code, service.deployment, rec.Body.String())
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
		{http.MethodGet, "/api/v1/operator/logs", `"message":"ok"`},
		{http.MethodGet, "/api/v1/operator/topics", `"topic":"validate-order"`},
	} {
		rec := perform(handler, item.method, item.path, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), item.want) {
			t.Fatalf("%s %s unexpected response: code=%d body=%s", item.method, item.path, rec.Code, rec.Body.String())
		}
	}

	rec := perform(handler, http.MethodPost, "/api/v1/operator/requests/req-1/teleport", `{"targetWorkflowCommitHash":"def67890","targetBlockId":"review"}`)
	if rec.Code != http.StatusOK || service.lastTeleport.TargetBlockID != "review" || service.lastCorrelation == "" {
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

func perform(handler http.Handler, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

type fakeService struct {
	err              error
	requests         []workflow.Request
	version          workflow.WorkflowSnapshot
	workflowStatus   workflow.RuntimeStatus
	deployment       workflow.WorkflowDeployment
	lastCorrelation  string
	lastReceiveTopic string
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

func (s *fakeService) ListRequests(context.Context, bool) ([]workflow.Request, error) {
	return s.requests, s.err
}

func (s *fakeService) RuntimeSummary(context.Context) (workflow.RuntimeSummary, error) {
	return workflow.RuntimeSummary{WorkflowStatus: s.workflowStatus, RecentEvents: []workflow.RequestEvent{{EventID: "event-1"}}, WorkflowDefinition: s.version.Definition}, s.err
}

func (s *fakeService) RecentLogs() []workflow.LogEntry {
	return []workflow.LogEntry{{Level: "INFO", Message: "ok"}}
}

func (s *fakeService) HandleReceive(_ context.Context, _, _, topic string, _ map[string]any, correlationID string) (workflow.Request, error) {
	s.lastReceiveTopic = topic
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

func (s *fakeService) DeployWorkflow(_ context.Context, input workflow.CreateDeploymentInput) (workflow.WorkflowDeployment, error) {
	s.deployment = workflow.WorkflowDeployment{DeploymentID: "dep-1", Status: workflow.WorkflowDeploymentStatusActive, Source: input.Source, Snapshot: s.version, CreatedAt: time.Now().UTC()}
	return s.deployment, s.err
}

func (s *fakeService) RuntimeStatus(context.Context) (workflow.RuntimeStatus, error) {
	return s.workflowStatus, s.err
}
