package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRunDrivesManualAutoCancelAndOperatorChecks(t *testing.T) {
	state := &demoServerState{}
	server := httptest.NewServer(http.HandlerFunc(state.handle))
	defer server.Close()

	var out bytes.Buffer
	err := run(context.Background(), &out, config{API: server.URL, Poll: time.Millisecond, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	output := out.String()
	for _, want := range []string{
		"Active workflow commit: abc12345",
		"Manual request completed",
		"Auto request completed",
		"Cancelled request",
		"Topic usage and deprecation state",
		"Demo completed.",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output missing %q:\n%s", want, output)
		}
	}
	if !state.manualApproved || !state.cancelled {
		t.Fatalf("expected manual approval and cancel paths, got approved=%v cancelled=%v", state.manualApproved, state.cancelled)
	}
}

func TestWaitForTimesOut(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/requests/req-slow" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		writeJSON(w, requestState{RequestID: "req-slow", Status: "active"})
	}))
	defer server.Close()

	client := apiClient{baseURL: server.URL, client: server.Client()}
	_, err := waitFor(context.Background(), client, config{Poll: time.Millisecond, Timeout: 3 * time.Millisecond}, "req-slow", func(requestState) bool { return false }, "test")
	if err == nil || !strings.Contains(err.Error(), "timed out waiting for test") {
		t.Fatalf("expected timeout, got %v", err)
	}
}

func TestRequestReturnsHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "bad request", http.StatusBadRequest)
	}))
	defer server.Close()

	client := apiClient{baseURL: server.URL, client: server.Client()}
	err := client.request(context.Background(), http.MethodGet, "/bad", nil, nil)
	httpErr, ok := err.(httpError)
	if !ok || httpErr.Status != http.StatusBadRequest || !strings.Contains(httpErr.Body, "bad request") {
		t.Fatalf("unexpected error: %#v", err)
	}
}

func TestConfigHelpersUseEnvironmentFallbacks(t *testing.T) {
	t.Setenv("ORQFLOW_API", "http://example.test")
	t.Setenv("ORQFLOW_DEMO_POLL_SECONDS", "0.25")
	t.Setenv("ORQFLOW_DEMO_TIMEOUT_SECONDS", "bad")

	cfg := loadConfigFromEnv()
	if cfg.API != "http://example.test" || cfg.Poll != 250*time.Millisecond || cfg.Timeout != 30*time.Second {
		t.Fatalf("unexpected config from env: %+v", cfg)
	}
	t.Setenv("ORQFLOW_URL", "http://url.example.test")
	cfg = loadConfigFromEnv()
	if cfg.API != "http://url.example.test" {
		t.Fatalf("expected ORQFLOW_URL to take precedence, got %+v", cfg)
	}
	if got := firstEnv("fallback", "MISSING_ONE", "ORQFLOW_API"); got != "http://example.test" {
		t.Fatalf("unexpected firstEnv fallback %q", got)
	}
	if got := getenv("MISSING_ENV", "fallback"); got != "fallback" {
		t.Fatalf("unexpected getenv fallback %q", got)
	}
	if got := secondsEnv("MISSING_SECONDS", 1.5); got != 1500*time.Millisecond {
		t.Fatalf("unexpected seconds fallback %s", got)
	}
	if got := durationFromSeconds(2); got != 2*time.Second {
		t.Fatalf("unexpected duration %s", got)
	}
}

func TestRunRejectsBadReadinessAndOpenAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			w.WriteHeader(http.StatusOK)
		case "/readyz":
			writeJSON(w, map[string]any{"status": "starting"})
		default:
			t.Fatalf("unexpected path before readiness failure: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	err := run(context.Background(), &bytes.Buffer{}, config{API: server.URL, Poll: time.Millisecond, Timeout: time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "runtime is not ready") {
		t.Fatalf("expected readiness error, got %v", err)
	}

	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			w.WriteHeader(http.StatusOK)
		case "/readyz":
			writeJSON(w, map[string]any{"status": "degraded"})
		case "/api/v1/workflow":
			writeJSON(w, workflowCommitHash{ShortCommitHash: "abc12345"})
		case "/api/v1/openapi.json":
			writeJSON(w, map[string]any{"info": map[string]any{"title": "missing paths"}})
		default:
			t.Fatalf("unexpected path before openapi failure: %s", r.URL.Path)
		}
	})
	err = run(context.Background(), &bytes.Buffer{}, config{API: server.URL, Poll: time.Millisecond, Timeout: time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "openapi document has no paths") {
		t.Fatalf("expected openapi error, got %v", err)
	}
}

func TestRequestDecodeAndTransportErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("{"))
	}))
	defer server.Close()
	client := apiClient{baseURL: server.URL, client: server.Client()}
	if err := client.request(context.Background(), http.MethodGet, "/broken", nil, &map[string]any{}); err == nil || !strings.Contains(err.Error(), "decode GET /broken") {
		t.Fatalf("expected decode error, got %v", err)
	}
	if err := client.request(context.Background(), http.MethodPost, "/nil-target", map[string]any{"ok": true}, nil); err != nil {
		t.Fatalf("nil target should ignore response body, got %v", err)
	}

	badClient := apiClient{baseURL: "http://127.0.0.1:1", client: &http.Client{Timeout: time.Nanosecond}}
	if err := badClient.request(context.Background(), http.MethodGet, "/down", nil, nil); err == nil {
		t.Fatal("expected transport error")
	}
}

func TestExpectValidationFailureAndWaitingExecutionEdges(t *testing.T) {
	accepted := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, requestState{RequestID: "accepted"})
	}))
	defer accepted.Close()
	client := apiClient{baseURL: accepted.URL, client: accepted.Client()}
	if err := expectValidationFailure(context.Background(), client); err == nil || !strings.Contains(err.Error(), "unexpectedly accepted") {
		t.Fatalf("expected accepted validation error, got %v", err)
	}

	failed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "server error", http.StatusInternalServerError)
	}))
	defer failed.Close()
	client = apiClient{baseURL: failed.URL, client: failed.Client()}
	var httpErr httpError
	if err := expectValidationFailure(context.Background(), client); !errors.As(err, &httpErr) || httpErr.Status != http.StatusInternalServerError {
		t.Fatalf("expected server http error, got %#v", err)
	}

	if got := waitingExecution(requestState{ActiveExecutions: []executionState{{Status: "active", WaitingTopic: approvalTopic}}}, approvalTopic); got != nil {
		t.Fatalf("active execution should not be returned: %+v", got)
	}
}

type demoServerState struct {
	manualApproved bool
	cancelled      bool
}

func (s *demoServerState) handle(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/healthz":
		w.WriteHeader(http.StatusOK)
	case r.URL.Path == "/readyz":
		writeJSON(w, map[string]any{"status": "ready"})
	case r.URL.Path == "/api/v1/workflow":
		writeJSON(w, workflowCommitHash{CommitHash: "abc123456789", ShortCommitHash: "abc12345"})
	case r.URL.Path == "/api/v1/openapi.json":
		writeJSON(w, map[string]any{"paths": map[string]any{"/api/v1/requests": map[string]any{}}})
	case r.URL.Path == "/api/v1/requests" && r.Method == http.MethodPost:
		s.createRequest(w, r)
	case r.URL.Path == "/api/v1/requests/req-manual" && r.Method == http.MethodGet:
		status := requestState{
			RequestID: "req-manual",
			Status:    "active",
			Revision:  2,
			ActiveExecutions: []executionState{{
				ExecutionID:  "exec-manual",
				Status:       "waiting",
				WaitingTopic: approvalTopic,
			}},
		}
		if s.manualApproved {
			status.Status = "completed"
			status.Revision = 4
			status.ActiveExecutions = nil
		}
		writeJSON(w, status)
	case r.URL.Path == "/api/v1/requests/req-auto" && r.Method == http.MethodGet:
		writeJSON(w, requestState{RequestID: "req-auto", Status: "completed", Revision: 5})
	case r.URL.Path == "/api/v1/requests/req-cancel" && r.Method == http.MethodGet:
		writeJSON(w, requestState{RequestID: "req-cancel", Status: "active", Revision: 1})
	case r.URL.Path == "/api/v1/requests/req-manual/executions/exec-manual/messages/"+approvalTopic && r.Method == http.MethodPost:
		s.manualApproved = true
		writeJSON(w, requestState{RequestID: "req-manual", Status: "active", Revision: 3})
	case r.URL.Path == "/api/v1/operator/requests/req-cancel/actions" && r.Method == http.MethodPost:
		s.cancelled = true
		writeJSON(w, requestState{RequestID: "req-cancel", Status: "cancelled", Revision: 2})
	case strings.HasPrefix(r.URL.Path, "/api/v1/operator/requests/search"):
		writeJSON(w, map[string]any{"total": 1})
	case r.URL.Path == "/api/v1/operator/runtime":
		writeJSON(w, map[string]any{"activeRequests": 0})
	case r.URL.Path == "/api/v1/operator/logs":
		writeJSON(w, []map[string]any{})
	case r.URL.Path == "/api/v1/operator/topics":
		writeJSON(w, []topicUsage{
			{Topic: "price-order", Kind: "service", SafeToRemove: true},
			{Topic: approvalTopic, Kind: "receive", WaitingRequests: 0, SafeToRemove: false},
			{Topic: "approve-order-receiver", Kind: "receive", Deprecated: "Use ApproveOrderReceiverV2", SafeToRemove: true},
		})
	default:
		http.NotFound(w, r)
	}
}

func (s *demoServerState) createRequest(w http.ResponseWriter, r *http.Request) {
	var payload map[string]any
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if _, ok := payload["_reserved"]; ok {
		http.Error(w, "reserved key", http.StatusUnprocessableEntity)
		return
	}
	switch payload["customer_id"] {
	case "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa":
		writeJSON(w, requestState{RequestID: "req-manual", Status: "active", Revision: 1})
	case "cccccccc-cccc-cccc-cccc-cccccccccccc":
		writeJSON(w, requestState{RequestID: "req-auto", Status: "active", Revision: 1})
	default:
		writeJSON(w, requestState{RequestID: "req-cancel", Status: "active", Revision: 1})
	}
}

func writeJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
}
