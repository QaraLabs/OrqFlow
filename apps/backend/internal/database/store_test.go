//go:build e2e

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
		SnapshotID:      snapshot.SnapshotID,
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
		WorkflowSnapshotID:      snapshot.SnapshotID,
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
	status.SnapshotID = snapshot2.SnapshotID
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
	sameCommitSnapshot := storeTestSnapshot("def67890", 3)
	sameCommitSnapshot.SnapshotID = "same-commit-other-graph"
	sameCommitSnapshot.SourceGraphHash = sameCommitSnapshot.SnapshotID
	sameCommitSnapshot.SourceGraph = []workflow.SourceGraphFile{{Ref: "other.orq", Hash: "other-source"}}
	sameCommitSnapshot.SourceRef = "other.orq"
	status.SnapshotID = sameCommitSnapshot.SnapshotID
	if err := store.PublishDeployment(ctx, sameCommitSnapshot, status, workflow.WorkflowDeployment{
		DeploymentID: "deployment-dup",
		Status:       workflow.WorkflowDeploymentStatusActive,
		SnapshotID:   sameCommitSnapshot.SnapshotID,
		Source:       workflow.DeploymentSource{Type: "git", CommitHash: sameCommitSnapshot.CommitHash, ShortCommitHash: sameCommitSnapshot.ShortCommitHash, Path: "other.orq"},
		Snapshot:     sameCommitSnapshot,
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if loadedSameCommit, err := store.WorkflowSnapshot(ctx, sameCommitSnapshot.SnapshotID); err != nil || loadedSameCommit.CommitHash != snapshot2.CommitHash || loadedSameCommit.SourceRef != "other.orq" {
		t.Fatalf("same commit snapshots should coexist, snapshot=%+v err=%v", loadedSameCommit, err)
	}
	failedSnapshot := storeTestSnapshot("fail67890", 4)
	failedSnapshot.SnapshotID = "failed-graph"
	failedSnapshot.SourceGraphHash = failedSnapshot.SnapshotID
	status.SnapshotID = failedSnapshot.SnapshotID
	status.CommitHash = failedSnapshot.CommitHash
	status.ShortCommitHash = failedSnapshot.ShortCommitHash
	if err := store.PublishDeployment(ctx, failedSnapshot, status, workflow.WorkflowDeployment{
		DeploymentID: "deployment-dup",
		Status:       workflow.WorkflowDeploymentStatusActive,
		SnapshotID:   failedSnapshot.SnapshotID,
		Source:       workflow.DeploymentSource{Type: "git", CommitHash: failedSnapshot.CommitHash, ShortCommitHash: failedSnapshot.ShortCommitHash, Path: "failed.orq"},
		Snapshot:     failedSnapshot,
		CreatedAt:    time.Now().UTC(),
	}); err == nil {
		t.Fatal("expected duplicate deployment insert to fail")
	}
	active, err = store.ActiveSnapshot(ctx)
	if err != nil || active.SnapshotID != sameCommitSnapshot.SnapshotID {
		t.Fatalf("failed deployment should not switch active snapshot: snapshot=%+v err=%v", active, err)
	}
	status.SnapshotID = active.SnapshotID
	status.CommitHash = active.CommitHash
	status.ShortCommitHash = active.ShortCommitHash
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

func TestPostgresStoreCreatesQueryIndexes(t *testing.T) {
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

	rows, err := store.pool.Query(ctx, `
SELECT indexname
FROM pg_indexes
WHERE schemaname = current_schema()
  AND tablename IN ('requests', 'request_events', 'workflow_snapshots', 'workflow_deployments')
`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	indexes := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		indexes[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{
		"idx_requests_updated_at",
		"idx_requests_active_updated_at",
		"idx_request_events_request_id_occurred_at",
		"idx_request_events_occurred_at",
		"idx_workflow_snapshots_commit_hash",
		"idx_workflow_snapshots_source_graph_hash_revision",
	} {
		if !indexes[name] {
			t.Fatalf("expected migration to create index %s", name)
		}
	}
	for _, name := range []string{
		"idx_requests_status_updated_at",
		"idx_requests_workflow_snapshot_id",
		"idx_requests_workflow_commit_hash",
		"idx_workflow_deployments_created_at",
	} {
		if indexes[name] {
			t.Fatalf("migration should not create unreferenced index %s", name)
		}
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
		SnapshotID:      commitHash + "-graph",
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
