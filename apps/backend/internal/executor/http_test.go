package executor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestHTTPServiceExecutorDispatchesServiceTask(t *testing.T) {
	var got map[string]any
	var gotIdempotencyKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/services/price-order" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		gotIdempotencyKey = r.Header.Get("Idempotency-Key")
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"output": map[string]any{"total": "100.00"}})
	}))
	defer server.Close()

	executor := NewHTTPServiceExecutor(server.URL)
	output, err := executor.Execute(context.Background(), workflow.WorkflowSnapshot{}, workflow.Request{RequestID: "req-1", Context: map[string]any{"customer_id": "cust-1"}}, workflow.ExecutionState{ExecutionID: "exec-1"}, workflow.BlockSpec{ID: "price", Topic: "price-order"})
	if err != nil {
		t.Fatal(err)
	}
	if got["requestId"] != "req-1" || got["executionId"] != "exec-1" || output["total"] != "100.00" {
		t.Fatalf("unexpected dispatch got=%+v output=%+v", got, output)
	}
	if gotIdempotencyKey != "req-1:exec-1:price" {
		t.Fatalf("unexpected idempotency key %q", gotIdempotencyKey)
	}
}

func TestHTTPServiceExecutorReturnsDeclaredCubeError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "ValidateOrder.CustomerNotFound", http.StatusUnprocessableEntity)
	}))
	defer server.Close()

	executor := NewHTTPServiceExecutor(server.URL)
	_, err := executor.Execute(context.Background(), workflow.WorkflowSnapshot{}, workflow.Request{RequestID: "req-1", Context: map[string]any{}}, workflow.ExecutionState{ExecutionID: "exec-1"}, workflow.BlockSpec{
		ID:     "validate",
		Title:  "ValidateOrder",
		Topic:  "validate-order",
		Errors: []workflow.CubeErrorSpec{{Name: "CustomerNotFound"}},
	})
	if err == nil || !strings.Contains(err.Error(), "ValidateOrder.CustomerNotFound") {
		t.Fatalf("expected declared cube error, got %v", err)
	}
}

func TestHTTPServiceExecutorTopicsReturnsServiceTopicsOnly(t *testing.T) {
	executor := NewHTTPServiceExecutor("http://127.0.0.1:18080")
	definition := workflow.WorkflowDefinition{Blocks: []workflow.BlockSpec{
		{ID: "service-a", Kind: workflow.BlockKindService, Topic: "enrich-request"},
		{ID: "receive-a", Kind: workflow.BlockKindReceive, Topic: "approval-received"},
	}}
	if got, want := executor.Topics(definition), []string{"enrich-request"}; !slices.Equal(got, want) {
		t.Fatalf("unexpected topics: got %v want %v", got, want)
	}
}
