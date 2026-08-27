package orqclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestWorkerRunsTypedHandlerAndUsesBearerToken(t *testing.T) {
	var mu sync.Mutex
	var completed bool
	completedCh := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		if r.URL.Path == "/api/v1/jobs/activate" {
			mu.Lock()
			isCompleted := completed
			mu.Unlock()
			if isCompleted {
				_ = json.NewEncoder(w).Encode([]Job{})
				return
			}
			_ = json.NewEncoder(w).Encode([]Job{{IdempotencyKey: "job-1", Topic: "check", LeaseToken: "lease-1", Input: map[string]any{"id": "x"}}})
			return
		}
		if r.URL.Path == "/api/v1/jobs/job-1/complete" {
			var body struct {
				LeaseToken string         `json:"leaseToken"`
				Output     map[string]any `json:"output"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.LeaseToken != "lease-1" || body.Output["ok"] != true {
				t.Errorf("complete body = %+v, err=%v", body, err)
			}
			mu.Lock()
			completed = true
			mu.Unlock()
			close(completedCh)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		t.Errorf("unexpected request %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	w := New(Config{BaseURL: server.URL, WorkerID: "worker-1", Token: "secret", Concurrency: 1, LeaseDuration: time.Minute})
	w.Handle("check", Adapt(func(_ context.Context, input struct {
		ID string `json:"id"`
	}) (struct {
		OK bool `json:"ok"`
	}, error,
	) {
		if input.ID != "x" {
			t.Errorf("input = %+v", input)
		}
		return struct {
			OK bool `json:"ok"`
		}{OK: true}, nil
	}))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	select {
	case <-completedCh:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for completion")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestAdaptRejectsNonObjectOutput(t *testing.T) {
	handler := Adapt(func(context.Context, struct{}) (string, error) { return "bad", nil })
	if _, err := handler(context.Background(), Job{}); err == nil {
		t.Fatal("expected output object error")
	}
}

func TestFailSendsBusinessErrorCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["errorCode"] != "CustomerNotFound" || body["error"] != "customer is missing" {
			t.Fatalf("body = %+v", body)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	w := New(Config{BaseURL: server.URL})
	err := w.Fail(context.Background(), Job{IdempotencyKey: "job-1", LeaseToken: "lease-1"}, BusinessError{Code: "CustomerNotFound", Message: "customer is missing"})
	if err != nil {
		t.Fatal(err)
	}
}
