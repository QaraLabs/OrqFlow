//go:build e2e

package database

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/operator"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestPostgresStorePersistsWorkflowRequestsAndEvents(t *testing.T) {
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

	if _, err := store.ActiveWorkflow(ctx, "StoreFlow"); err != workflow.ErrNoActiveWorkflow {
		t.Fatalf("empty runtime should not have active workflow, got %v", err)
	}

	snapshot := storeTestSnapshot("abc12345", 1)
	if err := store.PublishSnapshot(ctx, snapshot); err != nil {
		t.Fatal(err)
	}
	active, err := store.ActiveWorkflow(ctx, "StoreFlow")
	if err != nil {
		t.Fatal(err)
	}
	if active.CommitHash != "abc12345" {
		t.Fatalf("unexpected active snapshot: %+v", active)
	}
	other := storeTestSnapshot("other1234", 1)
	other.Definition.Name = "OtherFlow"
	if err := store.PublishSnapshot(ctx, other); err != nil {
		t.Fatal(err)
	}
	if active, err := store.ActiveWorkflow(ctx, "StoreFlow"); err != nil || active.CommitHash != "abc12345" {
		t.Fatalf("publishing another workflow changed StoreFlow: snapshot=%+v err=%v", active, err)
	}
	workflows, err := store.ListActiveWorkflows(ctx)
	if err != nil || len(workflows) != 2 {
		t.Fatalf("expected two active workflows, workflows=%+v err=%v", workflows, err)
	}
	revision, err := store.LatestSnapshotRevision(ctx, snapshot.SourceGraphHash)
	if err != nil || revision != 1 {
		t.Fatalf("unexpected latest revision: revision=%d err=%v", revision, err)
	}

	now := time.Now().UTC()
	request := workflow.Request{
		RequestID:               "req-1",
		BusinessKey:             "customer-1",
		IdempotencyKey:          "customer-1",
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
	if loaded.Context["customer_id"] != "customer-1" || loaded.Metadata["source"] != "test" || loaded.BusinessKey != "customer-1" || loaded.IdempotencyKey != "customer-1" {
		t.Fatalf("unexpected loaded request: %+v", loaded)
	}
	if byKey, err := store.RequestByIdempotencyKey(ctx, "StoreFlow", "customer-1"); err != nil || byKey.RequestID != "req-1" {
		t.Fatalf("unexpected idempotency lookup: request=%+v err=%v", byKey, err)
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
	page, err := store.SearchRequests(ctx, operator.SearchInput{WorkflowID: "StoreFlow", Page: 1, PageSize: 10})
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].WorkflowID != "StoreFlow" {
		t.Fatalf("unexpected workflow search result: page=%+v err=%v", page, err)
	}
	page, err = store.SearchRequests(ctx, operator.SearchInput{WorkflowID: "storeflow", Page: 1, PageSize: 10})
	if err != nil || page.Total != 0 {
		t.Fatalf("workflow search should be exact: page=%+v err=%v", page, err)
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
	if err := store.PublishSnapshot(ctx, snapshot2); err != nil {
		t.Fatal(err)
	}
	active, err = store.ActiveWorkflow(ctx, "StoreFlow")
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
	if err := store.PublishDeployment(ctx, sameCommitSnapshot, workflow.WorkflowDeployment{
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
	if err := store.PublishSnapshot(ctx, changedSnapshot); err != nil {
		t.Fatal(err)
	}
	unchanged, err := store.WorkflowSnapshot(ctx, sameCommitSnapshot.SnapshotID)
	if err != nil || unchanged.SourceRef != "other.orq" {
		t.Fatalf("content-addressed snapshot must stay immutable: snapshot=%+v err=%v", unchanged, err)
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
	if err := store.PublishDeployment(ctx, failedSnapshot, workflow.WorkflowDeployment{
		DeploymentID: "deployment-dup",
		Status:       workflow.WorkflowDeploymentStatusActive,
		SnapshotID:   failedSnapshot.SnapshotID,
		Source:       workflow.DeploymentSource{Type: "git", CommitHash: failedSnapshot.CommitHash, ShortCommitHash: failedSnapshot.ShortCommitHash, Path: "failed.orq"},
		Snapshot:     failedSnapshot,
		CreatedAt:    time.Now().UTC(),
	}); err == nil {
		t.Fatal("expected duplicate deployment insert to fail")
	}
	active, err = store.ActiveWorkflow(ctx, "StoreFlow")
	if err != nil || active.SnapshotID != sameCommitSnapshot.SnapshotID {
		t.Fatalf("failed deployment should not switch active snapshot: snapshot=%+v err=%v", active, err)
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
		"idx_requests_business_key",
		"idx_requests_workflow_idempotency_key",
		"idx_requests_status_updated_at",
		"idx_request_events_request_id_occurred_at",
		"idx_request_events_occurred_at",
		"idx_workflow_executions_status_run_at",
		"idx_workflow_executions_status_lease_expiry",
		"idx_workflow_executions_request",
		"idx_workflow_executions_status_waiting_topic",
		"idx_service_jobs_activation",
		"idx_workflow_snapshots_commit_hash",
		"idx_workflow_snapshots_source_graph_hash_revision",
		"idx_workflow_snapshots_workflow_graph_revision",
		"idx_workflow_deployments_workflow_created_at",
	} {
		if !indexes[name] {
			t.Fatalf("expected migration to create index %s", name)
		}
	}
	for _, name := range []string{
		"idx_requests_workflow_snapshot_id",
		"idx_requests_workflow_commit_hash",
		"idx_workflow_deployments_created_at",
	} {
		if indexes[name] {
			t.Fatalf("migration should not create unreferenced index %s", name)
		}
	}
}

func TestPostgresStoreMigrationIsIdempotent(t *testing.T) {
	ctx := context.Background()
	cfg := postgresTestConfig(t)

	store, err := Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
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
SELECT 'completed-' || g, 'request-' || g, 'snapshot-1', 'done', $1, now(), NULL::text, NULL::text, NULL::timestamptz, 0, 'completed-' || g, now(), now()
FROM generate_series(1, 3000) AS g
UNION ALL
SELECT 'ready-' || g, 'ready-request-' || g, 'snapshot-1', 'start', $2, now() - interval '1 second', NULL::text, NULL::text, NULL::timestamptz, 0, 'ready-' || g, now() - interval '1 second', now()
FROM generate_series(1, 100) AS g
UNION ALL
SELECT 'leased-' || g, 'leased-request-' || g, 'snapshot-1', 'start', $3, now() - interval '1 second', NULL::text, 'worker-old', now() - interval '1 second', 1, 'leased-' || g, now() - interval '1 second', now()
FROM generate_series(1, 100) AS g
UNION ALL
SELECT 'waiting-' || g, 'waiting-request-' || g, 'snapshot-1', 'approval', $4, now(), 'approval-received', NULL::text, NULL::timestamptz, 0, 'waiting-' || g, now(), now()
FROM generate_series(1, 100) AS g
`, workflow.WorkflowExecutionStatusCompleted, workflow.WorkflowExecutionStatusReady, workflow.WorkflowExecutionStatusLeased, workflow.WorkflowExecutionStatusWaiting); err != nil {
		t.Fatal(err)
	}

	assertExplainUsesIndex(t, ctx, store, "idx_workflow_executions_status_run_at", `
EXPLAIN (ANALYZE, BUFFERS)
SELECT execution_id
FROM workflow_executions
WHERE status = $1
  AND run_at <= now()
ORDER BY run_at, created_at
LIMIT 10
FOR UPDATE SKIP LOCKED
`, workflow.WorkflowExecutionStatusReady)
	assertExplainUsesIndex(t, ctx, store, "idx_workflow_executions_status_lease_expiry", `
EXPLAIN (ANALYZE, BUFFERS)
SELECT execution_id
FROM workflow_executions
WHERE status = $1
  AND lease_expires_at < now()
LIMIT 10
FOR UPDATE SKIP LOCKED
`, workflow.WorkflowExecutionStatusLeased)
	assertExplainUsesIndex(t, ctx, store, "idx_workflow_executions_status_waiting_topic", `
EXPLAIN (ANALYZE, BUFFERS)
SELECT execution_id
FROM workflow_executions
WHERE status = $1
  AND waiting_topic = $2
ORDER BY updated_at
LIMIT 10
`, workflow.WorkflowExecutionStatusWaiting, "approval-received")
	assertExplainUsesIndex(t, ctx, store, "idx_workflow_executions_request", `
EXPLAIN (ANALYZE, BUFFERS)
SELECT execution_id
FROM workflow_executions
WHERE request_id = 'ready-request-1'
ORDER BY created_at
`)
}

func assertExplainUsesIndex(t *testing.T, ctx context.Context, store *Store, indexName, query string, args ...any) {
	t.Helper()
	rows, err := store.pool.Query(ctx, query, args...)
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
