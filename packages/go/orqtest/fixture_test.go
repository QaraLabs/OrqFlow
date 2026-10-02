package orqtest

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func post(t *testing.T, f *Fixture, path string, body any) *http.Response {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(f.URL()+path, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestFixtureLeaseFenceAndLifecycle(t *testing.T) {
	f := New()
	defer f.Close()
	if err := f.Enqueue(Job{IdempotencyKey: "j", Topic: "work"}); err != nil {
		t.Fatal(err)
	}
	resp := post(t, f, "/api/v1/jobs/activate", map[string]any{"topics": []string{"work"}, "maxJobs": 1, "leaseDurationMs": 1000})
	var jobs []Job
	if err := json.NewDecoder(resp.Body).Decode(&jobs); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if len(jobs) != 1 || jobs[0].Attempt != 1 || jobs[0].LeaseToken == "" {
		t.Fatalf("activation=%+v", jobs)
	}
	resp = post(t, f, "/api/v1/jobs/j/extend", map[string]any{"leaseToken": "wrong", "leaseDurationMs": 1000})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("stale status=%d", resp.StatusCode)
	}
	_ = resp.Body.Close()
	resp = post(t, f, "/api/v1/jobs/j/extend", map[string]any{"leaseToken": jobs[0].LeaseToken, "leaseDurationMs": 1000})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("extend status=%d", resp.StatusCode)
	}
	_ = resp.Body.Close()
	resp = post(t, f, "/api/v1/jobs/j/release", map[string]any{"leaseToken": jobs[0].LeaseToken})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("release status=%d", resp.StatusCode)
	}
	_ = resp.Body.Close()
	resp = post(t, f, "/api/v1/jobs/activate", map[string]any{"topics": []string{"work"}, "maxJobs": 1, "leaseDurationMs": 1000})
	var second []Job
	_ = json.NewDecoder(resp.Body).Decode(&second)
	_ = resp.Body.Close()
	if len(second) != 1 || second[0].Attempt != 2 {
		t.Fatalf("redelivery=%+v", second)
	}
	resp = post(t, f, "/api/v1/jobs/j/complete", map[string]any{"leaseToken": second[0].LeaseToken, "output": map[string]any{"ok": true}})
	if resp.StatusCode != 200 {
		t.Fatalf("complete=%d", resp.StatusCode)
	}
	_ = resp.Body.Close()
	job, ok := f.Get("j")
	if !ok || job.Status != "completed" || job.Response["ok"] != true {
		t.Fatalf("state=%+v", job)
	}
	if err := f.Enqueue(Job{IdempotencyKey: "j", Topic: "other"}); err == nil {
		t.Fatal("duplicate accepted")
	}
}

func TestFixtureExpiredLeaseAndFailures(t *testing.T) {
	f := New()
	defer f.Close()
	expires := time.Now().Add(-time.Second)
	if err := f.Enqueue(Job{IdempotencyKey: "expired", Topic: "work", Status: "leased", LeaseToken: "old", LeaseExpiresAt: &expires}); err != nil {
		t.Fatal(err)
	}
	resp := post(t, f, "/api/v1/jobs/activate", map[string]any{"topics": []string{"work"}, "maxJobs": 1, "leaseDurationMs": 500})
	var jobs []Job
	_ = json.NewDecoder(resp.Body).Decode(&jobs)
	_ = resp.Body.Close()
	if len(jobs) != 1 || jobs[0].Attempt != 1 || jobs[0].LeaseToken == "old" {
		t.Fatalf("expired=%+v", jobs)
	}
	resp = post(t, f, "/api/v1/jobs/expired/fail", map[string]any{"leaseToken": jobs[0].LeaseToken, "error": "bad", "errorCode": "BUSINESS"})
	if resp.StatusCode != 200 {
		t.Fatalf("fail=%d", resp.StatusCode)
	}
	_ = resp.Body.Close()
	job, _ := f.Get("expired")
	if job.Status != "failed" || job.Error != "bad" {
		t.Fatalf("state=%+v", job)
	}
	for _, tc := range []struct {
		path   string
		body   any
		status int
	}{{"/api/v1/jobs/activate", map[string]any{"maxJobs": -1, "leaseDurationMs": 5}, 400}, {"/api/v1/jobs/activate", map[string]any{"maxJobs": 1, "leaseDurationMs": 5}, 200}, {"/api/v1/jobs/expired/extend", map[string]any{"leaseToken": "x", "leaseDurationMs": 5}, 409}, {"/nope", map[string]any{}, 404}} {
		resp = post(t, f, tc.path, tc.body)
		if resp.StatusCode != tc.status {
			t.Errorf("%s status=%d want %d", tc.path, resp.StatusCode, tc.status)
		}
		_ = resp.Body.Close()
	}
}

func TestFixtureRejectsMalformedAndUnknownRequests(t *testing.T) {
	f := New()
	defer f.Close()
	if err := f.Enqueue(Job{Topic: "missing-key"}); err == nil {
		t.Fatal("accepted missing key")
	}
	if err := f.Enqueue(Job{IdempotencyKey: "missing-topic"}); err == nil {
		t.Fatal("accepted missing topic")
	}
	if _, ok := f.Get("absent"); ok {
		t.Fatal("found absent job")
	}
	resp, err := http.Get(f.URL() + "/api/v1/jobs/activate")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 404 {
		t.Errorf("method status=%d", resp.StatusCode)
	}
	_ = resp.Body.Close()
	for _, path := range []string{"/api/v1/jobs/key", "/api/v1/jobs/key/extra/path"} {
		resp, err = http.Post(f.URL()+path, "application/json", bytes.NewBufferString(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != 404 {
			t.Errorf("%s status=%d", path, resp.StatusCode)
		}
		_ = resp.Body.Close()
	}
	resp, err = http.Post(f.URL()+"/api/v1/jobs/activate", "application/json", bytes.NewBufferString("broken"))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 400 {
		t.Errorf("bad JSON status=%d", resp.StatusCode)
	}
	_ = resp.Body.Close()
	resp = post(t, f, "/api/v1/jobs/ghost/complete", map[string]any{"leaseToken": "x"})
	if resp.StatusCode != 404 {
		t.Errorf("missing status=%d", resp.StatusCode)
	}
	_ = resp.Body.Close()
	if err := f.Enqueue(Job{IdempotencyKey: "j", Topic: "work", AvailableAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	resp = post(t, f, "/api/v1/jobs/activate", map[string]any{"topics": []string{"other"}, "maxJobs": 1, "leaseDurationMs": 500})
	var jobs []Job
	_ = json.NewDecoder(resp.Body).Decode(&jobs)
	_ = resp.Body.Close()
	if len(jobs) != 0 {
		t.Fatalf("filtered jobs=%+v", jobs)
	}
	resp = post(t, f, "/api/v1/jobs/activate", map[string]any{"topics": []string{"work"}, "maxJobs": 1, "leaseDurationMs": 500})
	_ = json.NewDecoder(resp.Body).Decode(&jobs)
	_ = resp.Body.Close()
	if len(jobs) != 0 {
		t.Fatalf("future jobs=%+v", jobs)
	}
	if err := f.Enqueue(Job{IdempotencyKey: "active", Topic: "work"}); err != nil {
		t.Fatal(err)
	}
	resp = post(t, f, "/api/v1/jobs/activate", map[string]any{"topics": []string{"work"}, "maxJobs": 1, "leaseDurationMs": 500})
	_ = json.NewDecoder(resp.Body).Decode(&jobs)
	_ = resp.Body.Close()
	resp = post(t, f, "/api/v1/jobs/active/extend", map[string]any{"leaseToken": "bad", "leaseDurationMs": 500})
	if resp.StatusCode != 409 {
		t.Errorf("stale=%d", resp.StatusCode)
	}
	_ = resp.Body.Close()
	resp = post(t, f, "/api/v1/jobs/active/extend", map[string]any{"leaseToken": jobs[0].LeaseToken, "leaseDurationMs": 0})
	if resp.StatusCode != 400 {
		t.Errorf("duration=%d", resp.StatusCode)
	}
	_ = resp.Body.Close()
	resp = post(t, f, "/api/v1/jobs/active/unknown", map[string]any{"leaseToken": jobs[0].LeaseToken})
	if resp.StatusCode != 404 {
		t.Errorf("action=%d", resp.StatusCode)
	}
	_ = resp.Body.Close()
}
