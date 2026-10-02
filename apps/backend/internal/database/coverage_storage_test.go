//go:build e2e

package database

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/operator"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func coverageStore(t *testing.T) (*Store, context.Context) {
	t.Helper()
	raw := os.Getenv("ORQFLOW_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("ORQFLOW_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	schema := "coverage_" + uuid.NewString()
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	store, err := Open(ctx, config.RuntimeConfig{DatabaseURL: parsed.String(), ProjectRoot: root, DBMaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = store.Close()
		_, _ = admin.Exec(ctx, "DROP SCHEMA "+identifier+" CASCADE")
		_ = admin.Close(ctx)
	})
	return store, ctx
}

func coverageRequest(id string, now time.Time) workflow.Request {
	return workflow.Request{RequestID: id, WorkflowID: "Approval", WorkflowName: "Approval", WorkflowSnapshotID: "snapshot", WorkflowCommitHash: "commit12345678", WorkflowShortCommitHash: "commit12", WorkflowSourceRef: "local:flow.orq", Status: workflow.RequestStatusActive, Context: map[string]any{"order_id": "order-" + id}, Blocks: map[string]workflow.BlockState{}, ActiveExecutions: []workflow.ExecutionState{}, Revision: 1, CreatedAt: now, UpdatedAt: now}
}

func coverageExec(t *testing.T, store *Store, ctx context.Context, sql string, args ...any) {
	t.Helper()
	if _, err := store.pool.Exec(ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
}

func TestCoverageRequestPaginationNotFoundCASAndEvents(t *testing.T) {
	store, ctx := coverageStore(t)
	now := time.Now().UTC()
	for i, id := range []string{"first", "second", "third"} {
		r := coverageRequest(id, now.Add(time.Duration(i)*time.Second))
		r.IdempotencyKey = "key-" + id
		if id == "third" {
			r.Status = workflow.RequestStatusCompleted
		}
		if err := store.CreateRequest(ctx, r, []workflow.RequestEvent{{EventID: "event-" + id, RequestID: id, Type: "created", Message: id, Payload: map[string]any{"id": id}, OccurredAt: r.CreatedAt}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.GetRequest(ctx, "missing"); !errors.Is(err, workflow.ErrNotFound) {
		t.Fatalf("missing request: %v", err)
	}
	if _, err := store.RequestByIdempotencyKey(ctx, "Approval", "missing"); !errors.Is(err, workflow.ErrNotFound) {
		t.Fatalf("missing key: %v", err)
	}
	r, err := store.RequestByIdempotencyKey(ctx, "Approval", "key-first")
	if err != nil || r.RequestID != "first" {
		t.Fatalf("idempotency lookup: %+v %v", r, err)
	}
	r.Revision++
	r.Context["approved"] = true
	if err := store.UpdateRequest(ctx, r, nil, 5); !errors.Is(err, workflow.ErrConflict) {
		t.Fatalf("stale CAS: %v", err)
	}
	saved, _ := store.GetRequest(ctx, "first")
	if saved.Revision != 1 || saved.Context["approved"] != nil {
		t.Fatalf("CAS leaked state: %+v", saved)
	}
	if err := store.UpdateRequest(ctx, r, nil, 1); err != nil {
		t.Fatal(err)
	}
	for _, include := range []bool{true, false} {
		for _, limit := range []int{-1, 0, 1000} {
			list, err := store.ListRequests(ctx, include, limit)
			want := 3
			if !include {
				want = 2
			}
			if err != nil || len(list) != want {
				t.Fatalf("list include=%v limit=%d: %+v %v", include, limit, list, err)
			}
		}
	}
	page, err := store.SearchRequests(ctx, operator.SearchInput{WorkflowID: " Approval ", Tab: operator.SearchTabActive, Page: 2, PageSize: 1})
	if err != nil || page.Total != 2 || len(page.Items) != 1 || page.Items[0].RequestID != "first" {
		t.Fatalf("stable second page: %+v %v", page, err)
	}
	page, err = store.SearchRequests(ctx, operator.SearchInput{WorkflowID: "Other", Page: 1, PageSize: 30})
	if err != nil || page.Total != 0 || len(page.Items) != 0 {
		t.Fatalf("workflow isolation: %+v %v", page, err)
	}
	for _, call := range []func() error{func() error { _, _, err := store.ListEventsPage(ctx, "first", -1, 1); return err }, func() error { _, _, err := store.ListEventsPage(ctx, "first", 0, 0); return err }, func() error { _, _, err := store.TaskRequestIDs(ctx, "Approval", -1, 1); return err }, func() error { _, _, err := store.TaskRequestIDs(ctx, "Approval", 0, 0); return err }} {
		if err := call(); err == nil {
			t.Fatal("invalid page accepted")
		}
	}
	events, total, err := store.ListEventsPage(ctx, "first", 0, 1)
	if err != nil || total != 1 || len(events) != 1 || events[0].Message != "first" {
		t.Fatalf("events page: %+v %d %v", events, total, err)
	}
	events, total, err = store.ListEventsPage(ctx, "first", 1, 1)
	if err != nil || total != 1 || len(events) != 0 {
		t.Fatalf("event offset: %+v %d %v", events, total, err)
	}
	recent, err := store.ListRecentEvents(ctx, 0)
	if err != nil || len(recent) != 3 || recent[0].RequestID != "third" {
		t.Fatalf("recent order: %+v %v", recent, err)
	}
	ids, total, err := store.TaskRequestIDs(ctx, "Approval", 0, 30)
	if err != nil || total != 0 || len(ids) != 0 {
		t.Fatalf("empty task index: %+v %d %v", ids, total, err)
	}
}

func TestCoverageSnapshotPublicationAndCorruptReadRejection(t *testing.T) {
	store, ctx := coverageStore(t)
	now := time.Now().UTC()
	snapshot := workflow.WorkflowSnapshot{SnapshotID: "snapshot1", CommitHash: "commit-one", ShortCommitHash: "commit-o", SourceRef: "local:flow.orq", SourceGraphHash: "graph1", SourceGraph: []workflow.SourceGraphFile{}, Revision: 1, Lifecycle: workflow.WorkflowSnapshotLifecycleActive, Definition: workflow.WorkflowDefinition{Name: "Approval", Blocks: []workflow.BlockSpec{}}, ValidationIssues: []workflow.ValidationIssue{}, PublishedAt: now, LastContractUpdatedAt: now}
	if _, err := store.WorkflowSnapshotByCommitHash(ctx, "missing"); !errors.Is(err, workflow.ErrNotFound) {
		t.Fatalf("missing commit: %v", err)
	}
	if _, err := store.ActiveWorkflow(ctx, "Approval"); !errors.Is(err, workflow.ErrNoActiveWorkflow) {
		t.Fatalf("empty active registry: %v", err)
	}
	if err := store.PublishSnapshot(ctx, snapshot); err != nil {
		t.Fatal(err)
	}
	versions, err := store.ListWorkflowSnapshots(ctx, "Approval")
	if err != nil || len(versions) != 1 || versions[0].SnapshotID != "snapshot1" {
		t.Fatalf("version list: %+v %v", versions, err)
	}
	snapshots, err := store.ListActiveWorkflows(ctx)
	if err != nil || len(snapshots) != 1 || snapshots[0].SnapshotID != "snapshot1" {
		t.Fatalf("published snapshots: %+v %v", snapshots, err)
	}
	got, err := store.WorkflowSnapshotByCommitHash(ctx, "commit-one")
	if err != nil || got.SnapshotID != "snapshot1" {
		t.Fatalf("commit snapshot: %+v %v", got, err)
	}
	deployed := workflow.WorkflowDeployment{DeploymentID: "deployment1", Status: workflow.WorkflowDeploymentStatus("activated"), Source: workflow.DeploymentSource{Type: "local", Path: "flow.orq"}, CreatedAt: now}
	if err := store.PublishDeployment(ctx, snapshot, deployed); err != nil {
		t.Fatal(err)
	}
	deployments, err := store.ListDeployments(ctx, 0)
	if err != nil || len(deployments) != 1 || deployments[0].SourceRef != "local:flow.orq" {
		t.Fatalf("deployment history: %+v %v", deployments, err)
	}
	coverageExec(t, store, ctx, `UPDATE workflow_deployments SET source='[]'::jsonb WHERE deployment_id=$1`, deployed.DeploymentID)
	if _, err := store.ListDeployments(ctx, 1); err == nil {
		t.Fatal("corrupt deployment source accepted")
	}
	coverageExec(t, store, ctx, `UPDATE workflow_snapshots SET definition='[]'::jsonb WHERE snapshot_id=$1`, snapshot.SnapshotID)
	if _, err := store.ListActiveWorkflows(ctx); err == nil {
		t.Fatal("corrupt active graph accepted")
	}
	if _, err := store.ListWorkflowSnapshots(ctx, "Approval"); err == nil {
		t.Fatal("corrupt version graph accepted")
	}
}

func TestCoverageCorruptRequestAndEventRowsRejectOperatorPages(t *testing.T) {
	store, ctx := coverageStore(t)
	now := time.Now().UTC()
	r := coverageRequest("corrupt", now)
	if err := store.CreateRequest(ctx, r, []workflow.RequestEvent{{EventID: "event", RequestID: r.RequestID, OccurredAt: now, Payload: map[string]any{}}}); err != nil {
		t.Fatal(err)
	}
	coverageExec(t, store, ctx, `UPDATE requests SET metadata='[]'::jsonb WHERE request_id=$1`, r.RequestID)
	if _, err := store.SearchRequests(ctx, operator.SearchInput{WorkflowID: "Approval", Tab: operator.SearchTabActive}); err == nil {
		t.Fatal("operator page accepted corrupt metadata")
	}
	coverageExec(t, store, ctx, `UPDATE request_events SET payload='[]'::jsonb WHERE event_id='event'`)
	if _, _, err := store.ListEventsPage(ctx, r.RequestID, 0, 10); err == nil {
		t.Fatal("event history accepted corrupt payload")
	}
}

func TestCoverageNilExecutionsAreNotHumanTaskCandidates(t *testing.T) {
	s, ctx := coverageStore(t)
	r := coverageRequest("legacy", time.Now().UTC())
	r.ActiveExecutions = nil
	if err := s.CreateRequest(ctx, r, nil); err != nil {
		t.Fatal(err)
	}
	ids, total, err := s.TaskRequestIDs(ctx, "Approval", 0, 10)
	if err != nil || total != 0 || len(ids) != 0 {
		t.Fatalf("legacy nil execution list must behave as empty: %v %d %v", ids, total, err)
	}
}
