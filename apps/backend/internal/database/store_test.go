package database

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestEncodeHelpers(t *testing.T) {
	if got := string(encode(map[string]any{"ok": true})); got != `{"ok":true}` {
		t.Fatalf("unexpected encoded value: %q", got)
	}
	if got := string(encode(nil)); got != "{}" {
		t.Fatalf("nil encode should be object fallback, got %q", got)
	}
	if got := string(encodeNullable(nil)); got != "null" {
		t.Fatalf("nil nullable encode should be null, got %q", got)
	}
}

func TestPostgresStorePersistsWorkflowRequestsEventsAndRuntimeStatus(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, postgresTestConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}()

	if err := store.BootstrapEmpty(ctx, workflow.RuntimeStatus{ObservedAt: time.Now().UTC(), Healthy: true, LastError: workflow.ErrNoActiveWorkflow.Error()}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ActiveSnapshot(ctx); err != workflow.ErrNoActiveWorkflow {
		t.Fatalf("empty runtime should not have active workflow, got %v", err)
	}

	snapshot := storeTestSnapshot("abc12345", 1)
	status := workflow.RuntimeStatus{
		ObservedAt:      time.Now().UTC(),
		Healthy:         true,
		CommitHash:      "abc12345",
		ShortCommitHash: "abc12345",
		SourceRef:       "workflow.orq",
	}
	if err := store.PublishSnapshot(ctx, snapshot, status); err != nil {
		t.Fatal(err)
	}
	active, err := store.ActiveSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if active.CommitHash != "abc12345" {
		t.Fatalf("unexpected active snapshot: %+v", active)
	}
	revision, err := store.LatestSnapshotRevision(ctx, snapshot.SourceGraphHash)
	if err != nil || revision != 1 {
		t.Fatalf("unexpected latest revision: revision=%d err=%v", revision, err)
	}

	now := time.Now().UTC()
	request := workflow.Request{
		RequestID:               "req-1",
		WorkflowName:            "StoreFlow",
		WorkflowCommitHash:      "abc12345",
		WorkflowShortCommitHash: "abc12345",
		WorkflowSourceRef:       "workflow.orq",
		Status:                  workflow.RequestStatusActive,
		Context:                 map[string]any{"customer_id": "customer-1"},
		Blocks: map[string]workflow.BlockState{
			"start": {BlockID: "start", Status: workflow.BlockRuntimeStatusActive, ExecutionID: "exec-1", ActivatedAt: &now},
		},
		ActiveExecutions: []workflow.ExecutionState{{
			ExecutionID: "exec-1",
			BlockID:     "start",
			Status:      workflow.ExecutionStatusActive,
			StartedAt:   now,
			UpdatedAt:   now,
		}},
		Revision:  1,
		CreatedAt: now,
		UpdatedAt: now,
		Metadata:  map[string]string{"source": "test"},
	}
	if err := store.CreateRequest(ctx, request, []workflow.RequestEvent{workflow.NewEvent("req-1", "exec-1", "request_created", "created", map[string]any{"step": "start"}, "corr-1")}); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.GetRequest(ctx, "req-1")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Context["customer_id"] != "customer-1" || loaded.Metadata["source"] != "test" {
		t.Fatalf("unexpected loaded request: %+v", loaded)
	}
	request.Status = workflow.RequestStatusCompleted
	request.Revision = 2
	request.UpdatedAt = now.Add(time.Second)
	request.ActiveExecutions[0].Status = workflow.ExecutionStatusCompleted
	if err := store.UpdateRequest(ctx, request, []workflow.RequestEvent{workflow.NewEvent("req-1", "exec-1", "request_completed", "done", nil, "corr-2")}, 1); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateRequest(ctx, request, nil, 1); err != workflow.ErrConflict {
		t.Fatalf("expected revision conflict, got %v", err)
	}
	activeRequests, err := store.ListRequests(ctx, false)
	if err != nil || len(activeRequests) != 0 {
		t.Fatalf("completed request should be filtered, requests=%+v err=%v", activeRequests, err)
	}
	allRequests, err := store.ListRequests(ctx, true)
	if err != nil || len(allRequests) != 1 || allRequests[0].Status != workflow.RequestStatusCompleted {
		t.Fatalf("unexpected request list: requests=%+v err=%v", allRequests, err)
	}
	events, err := store.ListEvents(ctx, "req-1", 0)
	if err != nil || len(events) != 2 || events[0].Type != "request_completed" {
		t.Fatalf("unexpected events: events=%+v err=%v", events, err)
	}
	recentEvents, err := store.ListRecentEvents(ctx, 1)
	if err != nil || len(recentEvents) != 1 || recentEvents[0].Type != "request_completed" {
		t.Fatalf("unexpected recent events: events=%+v err=%v", recentEvents, err)
	}

	snapshot2 := storeTestSnapshot("def67890", 2)
	status.CommitHash = snapshot2.CommitHash
	status.ShortCommitHash = snapshot2.ShortCommitHash
	if err := store.PublishSnapshot(ctx, snapshot2, status); err != nil {
		t.Fatal(err)
	}
	active, err = store.ActiveSnapshot(ctx)
	if err != nil || active.CommitHash != "def67890" {
		t.Fatalf("unexpected active snapshot after publish: snapshot=%+v err=%v", active, err)
	}
	if _, err := store.WorkflowSnapshot(ctx, "missing"); err != workflow.ErrNotFound {
		t.Fatalf("expected missing snapshot to map to ErrNotFound, got %v", err)
	}
	status.Healthy = false
	status.LastError = "deploy failed"
	if err := store.UpdateRuntimeStatus(ctx, status); err != nil {
		t.Fatal(err)
	}
	loadedStatus, err := store.RuntimeStatus(ctx)
	if err != nil || loadedStatus.LastError != "deploy failed" {
		t.Fatalf("unexpected runtime status: status=%+v err=%v", loadedStatus, err)
	}
}

func postgresTestConfig(t *testing.T) config.Config {
	t.Helper()
	raw := os.Getenv("ORQFLOW_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("ORQFLOW_TEST_DATABASE_URL is not set")
	}
	db, err := sql.Open("pgx", raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	})
	reset, err := os.ReadFile(filepath.Join(repoRoot(t), "apps", "backend", "db", "testschemas", "database_reset.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(reset)); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	query.Set("search_path", "orqflow_database_test")
	parsed.RawQuery = query.Encode()
	return config.Config{DatabaseURL: parsed.String(), ProjectRoot: repoRoot(t)}
}

func storeTestSnapshot(commitHash string, revision int) workflow.WorkflowSnapshot {
	now := time.Now().UTC()
	return workflow.WorkflowSnapshot{
		CommitHash:      commitHash,
		ShortCommitHash: commitHash,
		SourceRef:       "workflow.orq",
		SourceGraphHash: commitHash + "-graph",
		SourceGraph:     []workflow.SourceGraphFile{{Ref: "workflow.orq", Hash: commitHash + "-source"}},
		Revision:        revision,
		Lifecycle:       workflow.WorkflowSnapshotLifecycleActive,
		Definition: workflow.WorkflowDefinition{
			Name: "StoreFlow",
			Entry: workflow.EntrySpec{Schema: map[string]any{
				workflow.SchemaKeyType: string(workflow.SchemaTypeObject),
			}},
			Blocks: []workflow.BlockSpec{
				{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{{ID: "start->done", From: "start", To: "done"}}},
				{ID: "done", Kind: workflow.BlockKindFinish},
			},
		},
		SourceContract:        `syntax = "orq/v1";`,
		PublishedAt:           now,
		LastContractUpdatedAt: now,
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		next := filepath.Dir(dir)
		if next == dir {
			t.Fatal("could not find repo root")
		}
		dir = next
	}
}
