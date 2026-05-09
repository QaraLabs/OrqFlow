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

func TestPostgresStorePersistsWorkflowRequestsEventsAndWatcher(t *testing.T) {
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

	version := storeTestVersion("v1.0.0", 1)
	watcher := workflow.WatcherStatus{
		ObservedAt:       time.Now().UTC(),
		Healthy:          true,
		SourceVersion:    "v1.0.0",
		EffectiveVersion: "v1.0.0",
		ContractVersion:  "v1.0.0",
	}
	if err := store.Bootstrap(ctx, version, watcher); err != nil {
		t.Fatal(err)
	}
	if err := store.Bootstrap(ctx, version, watcher); err != nil {
		t.Fatalf("bootstrap should be idempotent: %v", err)
	}
	active, err := store.ActiveVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if active.Version != "v1.0.0" {
		t.Fatalf("unexpected active version: %+v", active)
	}
	revision, err := store.LatestRevision(ctx, "v1.0.0")
	if err != nil || revision != 1 {
		t.Fatalf("unexpected latest revision: revision=%d err=%v", revision, err)
	}

	now := time.Now().UTC()
	request := workflow.Request{
		RequestID:       "req-1",
		WorkflowName:    "StoreFlow",
		WorkflowVersion: "v1.0.0",
		Status:          workflow.RequestStatusActive,
		Context:         map[string]any{"customer_id": "customer-1"},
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

	version2 := storeTestVersion("v1.0.0-2", 2)
	if err := store.PublishVersion(ctx, version2, watcher); err != nil {
		t.Fatal(err)
	}
	active, err = store.ActiveVersion(ctx)
	if err != nil || active.Version != "v1.0.0-2" {
		t.Fatalf("unexpected active version after publish: version=%+v err=%v", active, err)
	}
	if _, err := store.WorkflowVersion(ctx, "missing"); err != workflow.ErrNotFound {
		t.Fatalf("expected missing version to map to ErrNotFound, got %v", err)
	}
	watcher.Healthy = false
	watcher.LastError = "reload failed"
	if err := store.UpdateWatcher(ctx, watcher); err != nil {
		t.Fatal(err)
	}
	loadedWatcher, err := store.WatcherStatus(ctx)
	if err != nil || loadedWatcher.LastError != "reload failed" {
		t.Fatalf("unexpected watcher status: watcher=%+v err=%v", loadedWatcher, err)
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

func storeTestVersion(version string, revision int) workflow.WorkflowVersion {
	now := time.Now().UTC()
	return workflow.WorkflowVersion{
		Version:       version,
		SourceVersion: "v1.0.0",
		Revision:      revision,
		Lifecycle:     workflow.WorkflowVersionLifecycleActive,
		Definition: workflow.WorkflowDefinition{
			Name:    "StoreFlow",
			Version: "v1.0.0",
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
		ContractVersion:       version,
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
