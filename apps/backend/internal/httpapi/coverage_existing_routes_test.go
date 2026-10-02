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

func TestCoverageExistingRequestRoutes(t *testing.T) {
	handler := New(newFakeService())
	for _, tc := range []struct {
		method string
		path   string
		body   string
		want   int
	}{
		{http.MethodGet, "/api/v1/requests/req-1", "", http.StatusOK},
		{http.MethodPost, "/api/v1/requests/req-1/executions/exec-1/messages/approval", `{"messageId":"msg-1","payload":{"approved":true}}`, http.StatusOK},
		{http.MethodPatch, "/api/v1/requests/req-1/variables", `{"expectedRevision":1,"set":{"nested.value":1},"delete":["old"]}`, http.StatusOK},
		{http.MethodPost, "/api/v1/requests/req-1/executions/exec-1/messages/approval/extra", `{}`, http.StatusNotFound},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := perform(handler, tc.method, tc.path, tc.body)
			if rec.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}

	bad := perform(handler, http.MethodPatch, "/api/v1/requests/req-1/variables", `{"expectedRevision":1,"set":{}`)
	if bad.Code != http.StatusBadRequest || !strings.Contains(bad.Body.String(), "invalid variables payload") {
		t.Fatalf("strict decode failed: code=%d body=%s", bad.Code, bad.Body.String())
	}
}

func TestCoverageLegacyCorrelateRoute(t *testing.T) {
	service := newFakeService()
	handler := New(service)
	for _, tc := range []struct {
		name string
		path string
		body string
		want int
	}{
		{"by request", "/api/v1/messages/approval", `{"requestId":"req-1","payload":{"ok":true}}`, http.StatusOK},
		{"by message id", "/api/v1/messages/approval", `{"messageId":"msg-1","businessKey":"order-1","payload":{}}`, http.StatusOK},
		{"empty scope", "/api/v1/messages/approval", `{"payload":{}}`, http.StatusBadRequest},
		{"invalid route", "/api/v1/messages/approval/nested", `{"requestId":"req-1"}`, http.StatusNotFound},
		{"missing topic", "/api/v1/messages/", `{"requestId":"req-1"}`, http.StatusNotFound},
		{"invalid json", "/api/v1/messages/approval", `{`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := perform(handler, http.MethodPost, tc.path, tc.body)
			if rec.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
	if service.lastReceiveTopic != "approval" {
		t.Fatalf("correlate route did not pass topic: %q", service.lastReceiveTopic)
	}
	if rec := perform(handler, http.MethodGet, "/api/v1/messages/approval", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET correlate route status=%d want=%d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestCoverageTaskAndWorkflowListErrorPaths(t *testing.T) {
	for _, tc := range []struct {
		path   string
		method string
		body   string
		err    error
		want   int
	}{
		{"/api/v1/tasks/review/complete", http.MethodPost, `{`, nil, http.StatusBadRequest},
		{"/api/v1/tasks/review/complete", http.MethodGet, `{}`, nil, http.StatusNotFound},
		{"/api/v1/tasks/review/complete", http.MethodPost, `{"requestId":"req-1","taskId":"task-1","output":{}}`, errors.New("task write failed"), http.StatusInternalServerError},
		{"/api/v1/workflows", http.MethodGet, "", errors.New("workflow listing failed"), http.StatusInternalServerError},
	} {
		service := newFakeService()
		service.err = tc.err
		rec := perform(New(service), tc.method, tc.path, tc.body)
		if rec.Code != tc.want {
			t.Errorf("%s %s: status=%d want=%d body=%s", tc.method, tc.path, rec.Code, tc.want, rec.Body.String())
		}
	}
}

type coveragePublishService struct {
	*fakeService
	input appruntime.PublishMessageInput
}

func (s *coveragePublishService) PublishMessage(_ context.Context, input appruntime.PublishMessageInput) (appruntime.MessageReceipt, error) {
	s.input = input
	return appruntime.MessageReceipt{MessageID: input.MessageID, Status: "pending"}, s.err
}

func TestCoveragePublishMessageCompatibilityRoute(t *testing.T) {
	service := &coveragePublishService{fakeService: newFakeService()}
	handler := New(service)
	for _, tc := range []struct {
		name string
		path string
		body string
		want int
	}{
		{"publish request scoped", "/api/v1/messages/approval", `{"workflowId":"TestFlow","requestId":"req-1","messageId":"m1","ttlSeconds":30,"payload":{"ok":true}}`, http.StatusAccepted},
		{"publish business scoped via alias", "/api/v1/messages/approval/publish", `{"workflowId":"TestFlow","businessKey":"order-1","messageId":"m2","payload":{}}`, http.StatusAccepted},
		{"ttl negative", "/api/v1/messages/approval", `{"workflowId":"TestFlow","requestId":"req-1","ttlSeconds":-1}`, http.StatusBadRequest},
		{"ttl too large", "/api/v1/messages/approval", `{"workflowId":"TestFlow","requestId":"req-1","ttlSeconds":2592001}`, http.StatusBadRequest},
		{"publish service error", "/api/v1/messages/approval", `{"workflowId":"TestFlow","requestId":"req-1"}`, http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "publish service error" {
				service.err = errors.New("inbox unavailable")
			} else {
				service.err = nil
			}
			rec := perform(handler, http.MethodPost, tc.path, tc.body)
			if rec.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
	if service.input.WorkflowID != "TestFlow" {
		t.Fatalf("publish input not propagated: %+v", service.input)
	}
	if service.input.TTL != 0 {
		t.Fatalf("omitted TTL should stay zero for server default, got %s", service.input.TTL)
	}
}

func TestCoverageOperatorJobsReadErrorsAndMethodGuard(t *testing.T) {
	for _, tc := range []struct {
		name   string
		path   string
		method string
		err    error
		want   int
	}{
		{"success", "/api/v1/operator/jobs?pageSize=2", http.MethodGet, nil, http.StatusOK},
		{"service error", "/api/v1/operator/jobs", http.MethodGet, errors.New("list jobs failed"), http.StatusInternalServerError},
		{"method guard", "/api/v1/operator/jobs", http.MethodPost, nil, http.StatusMethodNotAllowed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := newFakeService()
			service.err = tc.err
			rec := perform(New(service), tc.method, tc.path, "")
			if rec.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestCoverageJobHTTPOverflowAndServiceFailures(t *testing.T) {
	for _, tc := range []struct {
		path string
		body string
		want int
	}{
		{routeJobsActivate, `{"workerId":"w","topics":["t"],"requestTimeoutMs":9223372036854775807}`, http.StatusBadRequest},
		{routeJobsActivate, `{"workerId":"w","topics":["t"],"leaseDurationMs":9223372036854775807}`, http.StatusBadRequest},
		{"/api/v1/jobs/j/extend", `{"leaseToken":"lease","leaseDurationMs":9223372036854775807}`, http.StatusBadRequest},
		{"/api/v1/jobs/j/complete", `{"leaseToken":"lease","output":{}} {}`, http.StatusBadRequest},
		{"/api/v1/jobs/j/unknown", `{}`, http.StatusNotFound},
	} {
		rec := perform(New(newFakeService()), http.MethodPost, tc.path, tc.body)
		if rec.Code != tc.want {
			t.Fatalf("%s body=%s: status=%d want=%d", tc.path, tc.body, rec.Code, tc.want)
		}
	}

	service := newFakeService()
	service.err = workflow.ErrConflict
	for _, pathBody := range [][2]string{
		{routeJobsActivate, `{"workerId":"w","topics":["t"]}`},
		{"/api/v1/jobs/j/fail", `{"leaseToken":"l","error":"failed"}`},
		{"/api/v1/jobs/j/fail", `{"leaseToken":"l","errorCode":"business_failure"}`},
		{"/api/v1/jobs/j/extend", `{"leaseToken":"l"}`},
		{"/api/v1/jobs/j/release", `{"leaseToken":"l"}`},
	} {
		rec := perform(New(service), http.MethodPost, pathBody[0], pathBody[1])
		if rec.Code != http.StatusConflict {
			t.Errorf("%s: status=%d body=%s", pathBody[0], rec.Code, rec.Body.String())
		}
	}
	if defaultDuration, ok := milliseconds(httptest.NewRecorder(), 0, time.Second); !ok || defaultDuration != time.Second {
		t.Fatalf("zero duration should use fallback: (%s, %t)", defaultDuration, ok)
	}
}

func TestCoverageOperatorTaskAndHistoryRoutes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		path   string
		method string
		body   string
		err    error
		want   int
	}{
		{"tasks list", "/api/v1/operator/tasks?workflowId=TestFlow&page=2&pageSize=7", http.MethodGet, "", nil, http.StatusOK},
		{"tasks list error", "/api/v1/operator/tasks", http.MethodGet, "", errors.New("tasks unavailable"), http.StatusInternalServerError},
		{"tasks method", "/api/v1/operator/tasks", http.MethodPost, "", nil, http.StatusMethodNotAllowed},
		{"claim task", "/api/v1/operator/tasks/task-1/claim", http.MethodPost, `{"expectedRevision":1,"assignee":"worker-1"}`, nil, http.StatusOK},
		{"complete task", "/api/v1/operator/tasks/task-1/complete", http.MethodPost, `{"requestId":"req-1","expectedRevision":1,"output":{"ok":true}}`, nil, http.StatusOK},
		{"claim invalid body", "/api/v1/operator/tasks/task-1/claim", http.MethodPost, `{`, nil, http.StatusBadRequest},
		{"claim missing revision", "/api/v1/operator/tasks/task-1/claim", http.MethodPost, `{"assignee":"worker-1"}`, nil, http.StatusBadRequest},
		{"task service error", "/api/v1/operator/tasks/task-1/claim", http.MethodPost, `{"expectedRevision":1,"assignee":"worker-1"}`, errors.New("claim failed"), http.StatusInternalServerError},
		{"complete missing revision", "/api/v1/operator/tasks/task-1/complete", http.MethodPost, `{"requestId":"req-1"}`, nil, http.StatusBadRequest},
		{"complete service error", "/api/v1/operator/tasks/task-1/complete", http.MethodPost, `{"requestId":"req-1","expectedRevision":1}`, errors.New("complete failed"), http.StatusInternalServerError},
		{"task unknown action", "/api/v1/operator/tasks/task-1/delete", http.MethodPost, `{}`, nil, http.StatusNotFound},
		{"history events", "/api/v1/operator/requests/req-1/events?page=1&pageSize=10", http.MethodGet, "", nil, http.StatusOK},
		{"history method", "/api/v1/operator/requests/req-1/events", http.MethodPost, `{}`, nil, http.StatusNotFound},
		{"history service error", "/api/v1/operator/requests/req-1/events", http.MethodGet, "", errors.New("history failed"), http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := newFakeService()
			service.err = tc.err
			rec := perform(New(service), tc.method, tc.path, tc.body)
			if rec.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestCoverageOperatorMigrationRoutes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		path   string
		method string
		body   string
		err    error
		want   int
	}{
		{"legacy apply", "/api/v1/operator/requests/req-1/migration", http.MethodPost, `{"targetSnapshotId":"snapshot-2","expectedRevision":1}`, nil, http.StatusOK},
		{"legacy apply service error", "/api/v1/operator/requests/req-1/migration", http.MethodPost, `{"targetSnapshotId":"snapshot-2","expectedRevision":1}`, errors.New("migration rejected"), http.StatusInternalServerError},
		{"preview", "/api/v1/operator/requests/req-1/migration/preview", http.MethodPost, `{"targetSnapshotId":"snapshot-2","expectedRevision":1}`, nil, http.StatusOK},
		{"preview service error", "/api/v1/operator/requests/req-1/migration/preview", http.MethodPost, `{"targetSnapshotId":"snapshot-2","expectedRevision":1}`, errors.New("preview failed"), http.StatusInternalServerError},
		{"apply", "/api/v1/operator/requests/req-1/migration/apply", http.MethodPost, `{"targetSnapshotId":"snapshot-2","expectedRevision":1}`, nil, http.StatusOK},
		{"apply error", "/api/v1/operator/requests/req-1/migration/apply", http.MethodPost, `{"targetSnapshotId":"snapshot-2","expectedRevision":1}`, errors.New("apply failed"), http.StatusInternalServerError},
		{"invalid body", "/api/v1/operator/requests/req-1/migration/preview", http.MethodPost, `{`, nil, http.StatusBadRequest},
		{"unknown migration action", "/api/v1/operator/requests/req-1/migration/other", http.MethodPost, `{}`, nil, http.StatusNotFound},
		{"migration method", "/api/v1/operator/requests/req-1/migration", http.MethodGet, "", nil, http.StatusNotFound},
		{"migration malformed path", "/api/v1/operator/requests/req-1/migration/preview/extra", http.MethodPost, `{}`, nil, http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := newFakeService()
			service.err = tc.err
			rec := perform(New(service), tc.method, tc.path, tc.body)
			if rec.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestCoverageOperatorWorkflowOverviewRoutes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		path   string
		method string
		err    error
		want   int
	}{
		{"overview", "/api/v1/operator/workflows/TestFlow/overview?snapshotId=snapshot-1", http.MethodGet, nil, http.StatusOK},
		{"overview service error", "/api/v1/operator/workflows/TestFlow/overview", http.MethodGet, errors.New("overview failed"), http.StatusInternalServerError},
		{"overview method", "/api/v1/operator/workflows/TestFlow/overview", http.MethodPost, nil, http.StatusMethodNotAllowed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := newFakeService()
			service.err = tc.err
			rec := perform(New(service), tc.method, tc.path, "")
			if rec.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestCoverageOperatorSnapshotAndWorkflowVersionRoutes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		path   string
		method string
		err    error
		want   int
	}{
		{"snapshot", "/api/v1/operator/snapshots/snap-1", http.MethodGet, nil, http.StatusOK},
		{"snapshot error", "/api/v1/operator/snapshots/snap-1", http.MethodGet, workflow.ErrNotFound, http.StatusNotFound},
		{"snapshot wrong method", "/api/v1/operator/snapshots/snap-1", http.MethodPost, nil, http.StatusMethodNotAllowed},
		{"snapshot bad path", "/api/v1/operator/snapshots/", http.MethodGet, nil, http.StatusNotFound},
		{"snapshot nested path", "/api/v1/operator/snapshots/id/nested", http.MethodGet, nil, http.StatusNotFound},
		{"versions", "/api/v1/operator/workflows/TestFlow/versions", http.MethodGet, nil, http.StatusOK},
		{"versions error", "/api/v1/operator/workflows/TestFlow/versions", http.MethodGet, errors.New("versions failed"), http.StatusInternalServerError},
		{"compare", "/api/v1/operator/workflows/TestFlow/compare?from=old&to=new", http.MethodGet, nil, http.StatusOK},
		{"compare error", "/api/v1/operator/workflows/TestFlow/compare", http.MethodGet, errors.New("compare failed"), http.StatusInternalServerError},
		{"workflow versions method", "/api/v1/operator/workflows/TestFlow/versions", http.MethodPost, nil, http.StatusMethodNotAllowed},
		{"workflow versions bad path", "/api/v1/operator/workflows/", http.MethodGet, nil, http.StatusNotFound},
		{"workflow versions unknown action", "/api/v1/operator/workflows/TestFlow/unknown", http.MethodGet, nil, http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := newFakeService()
			service.err = tc.err
			rec := perform(New(service), tc.method, tc.path, "")
			if rec.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}

	request := httptest.NewRequest(http.MethodPost, routeOperatorTasksByID+"/claim", strings.NewReader(`{}`))
	recorder := httptest.NewRecorder()
	(&Handler{service: newFakeService()}).operatorTaskByID(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("malformed task handler path status=%d", recorder.Code)
	}
}

func TestCoverageOpenAPIAndWorkflowReadErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		method string
		path   string
		err    error
		want   int
	}{
		{"missing workflow id", http.MethodGet, "/openapi.json", nil, http.StatusBadRequest},
		{"openapi method", http.MethodPost, "/openapi.json?workflowId=TestFlow", nil, http.StatusMethodNotAllowed},
		{"openapi service error", http.MethodGet, "/openapi.json?workflowId=TestFlow", errors.New("workflow read failed"), http.StatusInternalServerError},
		{"workflow lookup error", http.MethodGet, "/api/v1/workflows/TestFlow", errors.New("workflow read failed"), http.StatusInternalServerError},
		{"workflow lookup method", http.MethodPost, "/api/v1/workflows/TestFlow", nil, http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := newFakeService()
			service.err = tc.err
			rec := perform(New(service), tc.method, tc.path, "")
			if rec.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestCoverageHTTPErrorMapping(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{appruntime.ErrNoActiveWorkflow, http.StatusConflict, `"code":"no_active_workflow"`},
		{appruntime.ErrNotFound, http.StatusNotFound, `"code":"not_found"`},
		{appruntime.ErrConflict, http.StatusConflict, `"code":"conflict"`},
		{appruntime.ErrInvalidOperator, http.StatusBadRequest, `"code":"invalid_request"`},
		{appruntime.ErrInvalidReceiveState, http.StatusBadRequest, `"code":"invalid_request"`},
		{appruntime.ErrInvalidTaskState, http.StatusBadRequest, `"code":"invalid_request"`},
		{appruntime.ErrInvalidMessage, http.StatusBadRequest, `"code":"invalid_request"`},
		{workflow.ValidationErrors{Issues: []workflow.ValidationIssue{{Message: "bad input"}}}, http.StatusBadRequest, `"code":"validation_failed"`},
		{errors.New("unknown"), http.StatusInternalServerError, `"code":"internal_error"`},
	} {
		rec := httptest.NewRecorder()
		writeError(rec, tc.err)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.code) {
			t.Errorf("%v: status=%d body=%s", tc.err, rec.Code, rec.Body.String())
		}
	}
}
