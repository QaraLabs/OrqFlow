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

func TestStartRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/workflows/ApprovalFlow/requests" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("X-OrqFlow-Business-Key"); got != "application-1" {
			t.Fatalf("business key = %q", got)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"requestId":"request-1","workflowId":"ApprovalFlow","status":"running"}`))
	}))
	defer server.Close()

	request, err := StartRequest(context.Background(), server.URL, "ApprovalFlow", "application-1", map[string]any{"application_id": "application-1"})
	if err != nil || request.RequestID != "request-1" || request.WorkflowID != "ApprovalFlow" {
		t.Fatalf("request = %+v, err = %v", request, err)
	}
}

func TestSendMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			BusinessKey string         `json:"businessKey"`
			Payload     map[string]any `json:"payload"`
		}
		if r.URL.Path != "/api/v1/messages/decide-application-receiver" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.BusinessKey != "application-1" || body.Payload["approved"] != true {
			t.Errorf("body = %+v, err = %v", body, err)
		}
		_, _ = w.Write([]byte(`{"requestId":"request-1","workflowId":"ApprovalFlow","status":"completed"}`))
	}))
	defer server.Close()

	request, err := SendMessage(context.Background(), server.URL, "decide-application-receiver", "", "application-1", map[string]any{"approved": true})
	if err != nil || request.RequestID != "request-1" {
		t.Fatalf("request = %+v, err = %v", request, err)
	}
}
