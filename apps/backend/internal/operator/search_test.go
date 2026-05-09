package operator

import (
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestSearchRequestsFiltersSortsAndPaginates(t *testing.T) {
	now := time.Now()
	requests := []workflow.Request{
		request("old-active", workflow.RequestStatusActive, now.Add(-2*time.Hour), "customer-old", activeExecution("exec-old", "review")),
		request("new-active", workflow.RequestStatusActive, now, "customer-new", activeExecution("exec-new", "approve")),
		request("done", workflow.RequestStatusCompleted, now.Add(-time.Hour), "customer-done"),
	}

	page := SearchRequests(requests, SearchInput{Tab: "active", RequestSearch: "customer", Page: 1, PageSize: 1})

	if page.Total != 2 || page.Page != 1 || page.PageSize != 1 {
		t.Fatalf("unexpected page metadata: %+v", page)
	}
	if len(page.Items) != 1 || page.Items[0].RequestID != "new-active" {
		t.Fatalf("expected newest active request first, got %+v", page.Items)
	}
}

func TestSearchRequestsMatchesExecutionAndCapsPageSize(t *testing.T) {
	now := time.Now()
	requests := []workflow.Request{
		request("waiting", workflow.RequestStatusActive, now, "customer-1", workflow.ExecutionState{
			ExecutionID:  "exec-1",
			BlockID:      "receive-approval",
			Status:       workflow.ExecutionStatusWaiting,
			WaitingTopic: "approval-received",
		}),
		request("other", workflow.RequestStatusActive, now.Add(-time.Minute), "customer-2", activeExecution("exec-2", "service")),
	}

	page := SearchRequests(requests, SearchInput{ExecutionSearch: "approval-received", Page: -1, PageSize: 1000})

	if page.Page != DefaultPage || page.PageSize != MaxPageSize {
		t.Fatalf("unexpected normalized page metadata: %+v", page)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].RequestID != "waiting" {
		t.Fatalf("expected execution search match, got %+v", page.Items)
	}
}

func TestSearchRequestsFiltersWorkflowCommitHash(t *testing.T) {
	now := time.Now()
	requests := []workflow.Request{
		requestWithCommit("old", "abc12345", workflow.RequestStatusCompleted, now.Add(-time.Hour), "customer-old"),
		requestWithCommit("current", "def67890", workflow.RequestStatusActive, now, "customer-new"),
	}

	page := SearchRequests(requests, SearchInput{WorkflowCommitHash: "abc12345", Tab: "all", Page: 1, PageSize: 10})

	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].RequestID != "old" {
		t.Fatalf("expected only selected workflow commit, got %+v", page.Items)
	}
	all := SearchRequests(requests, SearchInput{WorkflowCommitHash: "all", Tab: "all", Page: 1, PageSize: 10})
	if all.Total != 2 {
		t.Fatalf("all workflow commits should include every request, got %+v", all)
	}
}

func TestRequestDisplayHelpers(t *testing.T) {
	incident := request("incident", workflow.RequestStatusIncidentRestartable, time.Now(), "customer")
	incident.Incident = &workflow.Incident{BlockID: "failed-service"}
	if !MatchesTab(incident, "incidents") || CurrentStep(incident) != "failed-service" {
		t.Fatalf("incident request did not match expected display state")
	}

	completed := request("completed", workflow.RequestStatusCompleted, time.Now(), "customer")
	if !IsTerminal(completed) || CurrentStep(completed) != "finished" {
		t.Fatalf("completed request did not match expected terminal display state")
	}

	numericKey := request("numeric", workflow.RequestStatusActive, time.Now(), "")
	numericKey.Context = map[string]any{"order_id": float64(42)}
	if got := BusinessKey(numericKey); got != "42" {
		t.Fatalf("expected numeric business key, got %q", got)
	}
}

func TestParsePositiveInt(t *testing.T) {
	if got := ParsePositiveInt("2", DefaultPage); got != 2 {
		t.Fatalf("expected parsed value, got %d", got)
	}
	for _, value := range []string{"", "bad", "0", "-1"} {
		if got := ParsePositiveInt(value, DefaultPage); got != DefaultPage {
			t.Fatalf("expected fallback for %q, got %d", value, got)
		}
	}
}

func request(id string, status workflow.RequestStatus, createdAt time.Time, customerID string, executions ...workflow.ExecutionState) workflow.Request {
	return requestWithCommit(id, "abc12345", status, createdAt, customerID, executions...)
}

func requestWithCommit(id, commitHash string, status workflow.RequestStatus, createdAt time.Time, customerID string, executions ...workflow.ExecutionState) workflow.Request {
	return workflow.Request{
		RequestID:               id,
		WorkflowCommitHash:      commitHash,
		WorkflowShortCommitHash: commitHash,
		Status:                  status,
		Context:                 map[string]any{"customer_id": customerID},
		Blocks:                  map[string]workflow.BlockState{},
		ActiveExecutions:        executions,
		CreatedAt:               createdAt,
	}
}

func activeExecution(id, blockID string) workflow.ExecutionState {
	return workflow.ExecutionState{ExecutionID: id, BlockID: blockID, Status: workflow.ExecutionStatusActive}
}
