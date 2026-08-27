package httpapi

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestJobs(t *testing.T) {
	service := newFakeService()
	handler := New(service)

	rec := perform(handler, http.MethodPost, routeJobsActivate, `{"workerId":" worker-1 ","topics":["orders","orders"," payments "],"requestTimeoutMs":60000}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"leaseToken":"lease-1"`) {
		t.Fatalf("activate: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if service.lastActivate.WorkerID != "worker-1" || service.lastActivate.MaxJobs != 1 || service.lastActivate.LeaseDuration != 30*time.Second || service.lastActivate.RequestTimeout != 30*time.Second || len(service.lastActivate.Topics) != 2 {
		t.Fatalf("unexpected activation input: %+v", service.lastActivate)
	}

	for _, item := range []struct {
		path string
		body string
	}{
		{"/api/v1/jobs/job-1/complete", `{"leaseToken":"lease-1","output":{"status":"ok"}}`},
		{"/api/v1/jobs/job-1/fail", `{"leaseToken":"lease-1","errorCode":"invalid","error":"rejected"}`},
		{"/api/v1/jobs/job-1/extend", `{"leaseToken":"lease-1","leaseDurationMs":5000}`},
		{"/api/v1/jobs/job-1/release", `{"leaseToken":"lease-1"}`},
	} {
		rec = perform(handler, http.MethodPost, item.path, item.body)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: code=%d body=%s", item.path, rec.Code, rec.Body.String())
		}
	}
	if service.lastCompleteJob.LeaseToken != "lease-1" || service.lastCompleteJob.Output["status"] != "ok" || service.lastFailJob.ErrorCode != "invalid" || service.lastExtendJob.LeaseDuration != 5*time.Second || service.lastReleaseJob.LeaseToken != "lease-1" {
		t.Fatalf("job inputs were not propagated: complete=%+v fail=%+v extend=%+v release=%+v", service.lastCompleteJob, service.lastFailJob, service.lastExtendJob, service.lastReleaseJob)
	}
}

func TestJobsValidationAndAuth(t *testing.T) {
	service := newFakeService()
	handler := New(service, Options{WorkerToken: "worker-secret"})

	if rec := perform(handler, http.MethodPost, routeJobsActivate, `{"workerId":"worker-1","topics":["orders"]}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected worker auth, got %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := performWithAuth(handler, http.MethodPost, routeJobsActivate, `{"workerId":"worker-1","topics":["orders"]}`, "worker-secret"); rec.Code != http.StatusOK {
		t.Fatalf("valid worker auth: code=%d body=%s", rec.Code, rec.Body.String())
	}

	for _, item := range []struct {
		name string
		path string
		body string
	}{
		{"missing worker", routeJobsActivate, `{"topics":["orders"]}`},
		{"empty topics", routeJobsActivate, `{"workerId":"worker-1","topics":[" "]}`},
		{"too many jobs", routeJobsActivate, `{"workerId":"worker-1","topics":["orders"],"maxJobs":101}`},
		{"negative timeout", routeJobsActivate, `{"workerId":"worker-1","topics":["orders"],"requestTimeoutMs":-1}`},
		{"unknown field", routeJobsActivate, `{"workerId":"worker-1","topics":["orders"],"extra":true}`},
		{"missing lease", "/api/v1/jobs/job-1/release", `{}`},
		{"missing output", "/api/v1/jobs/job-1/complete", `{"leaseToken":"lease-1"}`},
		{"missing error", "/api/v1/jobs/job-1/fail", `{"leaseToken":"lease-1"}`},
		{"negative lease", "/api/v1/jobs/job-1/extend", `{"leaseToken":"lease-1","leaseDurationMs":-1}`},
	} {
		t.Run(item.name, func(t *testing.T) {
			rec := performWithAuth(handler, http.MethodPost, item.path, item.body, "worker-secret")
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"invalid_request"`) {
				t.Fatalf("got code=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}

	service.err = workflow.ErrConflict
	rec := performWithAuth(handler, http.MethodPost, "/api/v1/jobs/job-1/complete", `{"leaseToken":"stale","output":{}}`, "worker-secret")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"conflict"`) {
		t.Fatalf("stale lease should preserve service fencing result: code=%d body=%s", rec.Code, rec.Body.String())
	}
}
