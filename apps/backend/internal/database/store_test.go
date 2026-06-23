//go:build e2e

package database

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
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
	claimed, err := store.ClaimReadyExecutions(ctx, "worker-a", 1, now.Add(time.Minute), now)
	if err != nil || len(claimed) != 1 || claimed[0].ExecutionID != "exec-1" || claimed[0].Status != workflow.WorkflowExecutionStatusLeased || claimed[0].LeaseOwner != "worker-a" {
		t.Fatalf("unexpected claimed execution: executions=%+v err=%v", claimed, err)
	}
	claimedAgain, err := store.ClaimReadyExecutions(ctx, "worker-b", 1, now.Add(time.Minute), now)
	if err != nil || len(claimedAgain) != 0 {
		t.Fatalf("active lease should block duplicate claim: executions=%+v err=%v", claimedAgain, err)
	}
	result, inserted, err := store.ReserveServiceCall(ctx, workflow.ServiceCallResult{
		IdempotencyKey: "req-1:exec-1:start",
		RequestID:      "req-1",
		ExecutionID:    "exec-1",
		BlockID:        "start",
		Status:         workflow.ServiceCallStatusInFlight,
		Response:       map[string]any{},
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	if err != nil || !inserted || result.Status != workflow.ServiceCallStatusInFlight {
		t.Fatalf("unexpected reserved service call: result=%+v inserted=%v err=%v", result, inserted, err)
	}
	if err := store.CompleteServiceCall(ctx, workflow.ServiceCallResult{IdempotencyKey: "req-1:exec-1:start", Status: workflow.ServiceCallStatusCompleted, Response: map[string]any{"ok": true}, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	result, inserted, err = store.ReserveServiceCall(ctx, workflow.ServiceCallResult{IdempotencyKey: "req-1:exec-1:start", Status: workflow.ServiceCallStatusInFlight, CreatedAt: now, UpdatedAt: now})
	if err != nil || inserted || result.Status != workflow.ServiceCallStatusCompleted || result.Response["ok"] != true {
		t.Fatalf("expected completed service call reuse: result=%+v inserted=%v err=%v", result, inserted, err)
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
	activeRequests, err := store.ListRequests(ctx, false, 100)
	if err != nil || len(activeRequests) != 0 {
		t.Fatalf("completed request should be filtered, requests=%+v err=%v", activeRequests, err)
	}
	allRequests, err := store.ListRequests(ctx, true, 100)
	if err != nil || len(allRequests) != 1 || allRequests[0].Status != workflow.RequestStatusCompleted {
		t.Fatalf("unexpected request list: requests=%+v err=%v", allRequests, err)
	}
	cancelled := request
	cancelled.RequestID = "req-cancelled"
	cancelled.Status = workflow.RequestStatusCancelled
	cancelled.Revision = 1
	cancelled.CreatedAt = now.Add(2 * time.Second)
	cancelled.UpdatedAt = now.Add(2 * time.Second)
	cancelled.ActiveExecutions[0].ExecutionID = "exec-cancelled"
	cancelled.ActiveExecutions[0].Status = workflow.ExecutionStatusCancelled
	if err := store.CreateRequest(ctx, cancelled, nil); err != nil {
		t.Fatal(err)
	}
	activeRequests, err = store.ListRequests(ctx, false, 100)
	if err != nil || len(activeRequests) != 0 {
		t.Fatalf("cancelled request should be filtered, requests=%+v err=%v", activeRequests, err)
	}
	counts, err := store.RequestStatusCounts(ctx)
	if err != nil || counts.Completed != 2 {
		t.Fatalf("unexpected status counts: counts=%+v err=%v", counts, err)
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
	changedSnapshot := sameCommitSnapshot
	changedSnapshot.SourceRef = "rewritten.orq"
	if err := store.PublishSnapshot(ctx, changedSnapshot, status); !errors.Is(err, workflow.ErrConflict) {
		t.Fatalf("expected snapshot overwrite to conflict, got %v", err)
	}
	deployments, err := store.ListDeployments(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(deployments) != 1 || deployments[0].CommitHash != sameCommitSnapshot.CommitHash || deployments[0].WorkflowPath != "other.orq" {
		t.Fatalf("unexpected deployments: %+v", deployments)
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
  AND tablename IN ('requests', 'request_events', 'workflow_executions', 'service_call_results', 'workflow_snapshots', 'workflow_deployments')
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
		"idx_workflow_executions_ready",
		"idx_workflow_executions_expired_leases",
		"idx_workflow_executions_request",
		"idx_workflow_executions_waiting_topic",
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

func TestPostgresStoreRejectsChangedAppliedMigration(t *testing.T) {
	ctx := context.Background()
	cfg := postgresTestConfig(t)
	cfg.ProjectRoot = copyMigrationsToTempProject(t)

	store, err := Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(cfg.ProjectRoot, "apps", "backend", "db", "migrations", "001_init.sql")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, []byte("\n-- changed after apply\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if store, err = Open(ctx, cfg); err == nil {
		_ = store.Close()
		t.Fatal("expected changed applied migration to fail startup")
	} else if !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch, got %v", err)
	}
}

func TestPostgresWorkflowExecutionIndexesSupportHotPathQueries(t *testing.T) {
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

	if _, err := store.pool.Exec(ctx, `
INSERT INTO workflow_executions (
  execution_id,
  request_id,
  workflow_snapshot_id,
  block_id,
  status,
  run_at,
  waiting_topic,
  lease_owner,
  lease_expires_at,
  attempt,
  idempotency_key,
  created_at,
  updated_at
)
SELECT 'completed-' || g, 'request-' || g, 'snapshot-1', 'done', 'completed', now(), NULL::text, NULL::text, NULL::timestamptz, 0, 'completed-' || g, now(), now()
FROM generate_series(1, 3000) AS g
UNION ALL
SELECT 'ready-' || g, 'ready-request-' || g, 'snapshot-1', 'start', 'ready', now() - interval '1 second', NULL::text, NULL::text, NULL::timestamptz, 0, 'ready-' || g, now() - interval '1 second', now()
FROM generate_series(1, 100) AS g
UNION ALL
SELECT 'leased-' || g, 'leased-request-' || g, 'snapshot-1', 'start', 'leased', now() - interval '1 second', NULL::text, 'worker-old', now() - interval '1 second', 1, 'leased-' || g, now() - interval '1 second', now()
FROM generate_series(1, 100) AS g
UNION ALL
SELECT 'waiting-' || g, 'waiting-request-' || g, 'snapshot-1', 'approval', 'waiting', now(), 'approval-received', NULL::text, NULL::timestamptz, 0, 'waiting-' || g, now(), now()
FROM generate_series(1, 100) AS g
`); err != nil {
		t.Fatal(err)
	}

	assertExplainUsesIndex(t, ctx, store, "idx_workflow_executions_ready", `
EXPLAIN (ANALYZE, BUFFERS)
SELECT execution_id
FROM workflow_executions
WHERE status = 'ready'
  AND run_at <= now()
ORDER BY run_at, created_at
LIMIT 10
FOR UPDATE SKIP LOCKED
`)
	assertExplainUsesIndex(t, ctx, store, "idx_workflow_executions_expired_leases", `
EXPLAIN (ANALYZE, BUFFERS)
SELECT execution_id
FROM workflow_executions
WHERE status = 'leased'
  AND lease_expires_at < now()
LIMIT 10
FOR UPDATE SKIP LOCKED
`)
	assertExplainUsesIndex(t, ctx, store, "idx_workflow_executions_waiting_topic", `
EXPLAIN (ANALYZE, BUFFERS)
SELECT execution_id
FROM workflow_executions
WHERE status = 'waiting'
  AND waiting_topic = 'approval-received'
ORDER BY updated_at
LIMIT 10
`)
	assertExplainUsesIndex(t, ctx, store, "idx_workflow_executions_request", `
EXPLAIN (ANALYZE, BUFFERS)
SELECT execution_id
FROM workflow_executions
WHERE request_id = 'ready-request-1'
ORDER BY created_at
`)
}

func assertExplainUsesIndex(t *testing.T, ctx context.Context, store *Store, indexName, query string) {
	t.Helper()
	rows, err := store.pool.Query(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	planLines := []string{}
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		planLines = append(planLines, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	plan := strings.Join(planLines, "\n")
	if !strings.Contains(plan, indexName) {
		t.Fatalf("expected plan to use %s, got:\n%s", indexName, plan)
	}
}

func postgresTestConfig(t *testing.T) config.RuntimeConfig {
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
	return config.RuntimeConfig{DatabaseURL: parsed.String(), ProjectRoot: repoRoot(t)}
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

func copyMigrationsToTempProject(t *testing.T) string {
	t.Helper()
	root := repoRoot(t)
	dir := t.TempDir()
	sourceDir := filepath.Join(root, "apps", "backend", "db", "migrations")
	targetDir := filepath.Join(dir, "apps", "backend", "db", "migrations")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(sourceDir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(targetDir, entry.Name()), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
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
