package database

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/database/dbgen"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/operator"
	appruntime "github.com/QaraLabs/OrqFlow/apps/backend/internal/runtime"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A disconnected store must never turn a database failure into success, an
// empty operator view, a missing workflow fallback, or an acknowledged job.
func TestClosedStorePropagatesDatabaseFailure(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, "postgres://test@127.0.0.1:1/unavailable?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	pool.Close() // No connection is established: pgxpool connects lazily.
	store := &Store{pool: pool, queries: dbgen.New(pool)}
	now := time.Now().UTC()
	tests := []struct {
		name string
		call func() error
	}{
		{"requests", func() error { _, err := store.ListRequests(ctx, false, 0); return err }},
		{"all requests", func() error { _, err := store.ListRequests(ctx, true, 10); return err }},
		{"search", func() error { _, err := store.SearchRequests(ctx, operator.SearchInput{}); return err }},
		{"counts", func() error { _, err := store.RequestStatusCounts(ctx); return err }},
		{"commits", func() error { _, err := store.RequestWorkflowCommitSummaries(ctx); return err }},
		{"deployments", func() error { _, err := store.ListDeployments(ctx, 10); return err }},
		{"request", func() error { _, err := store.GetRequest(ctx, "r"); return err }},
		{"idempotency", func() error { _, err := store.RequestByIdempotencyKey(ctx, "w", "key"); return err }},
		{"waiting executions", func() error { _, err := store.FindWaitingExecutions(ctx, "r", "", "topic"); return err }},
		{"create request", func() error { return store.CreateRequest(ctx, workflow.Request{RequestID: "r"}, nil) }},
		{"update request", func() error { return store.UpdateRequest(ctx, workflow.Request{RequestID: "r"}, nil, 1) }},
		{"inbox write", func() error {
			_, _, err := store.StoreInboxMessage(ctx, appruntime.InboxMessage{MessageID: "m"})
			return err
		}},
		{"inbox lookup", func() error { _, err := store.InboxMessage(ctx, "m"); return err }},
		{"inbox pending", func() error { _, err := store.PendingInboxMessage(ctx, "w", "r", "", "topic", now); return err }},
		{"claim executions", func() error {
			_, err := store.ClaimReadyExecutions(ctx, "engine", 10, now.Add(time.Minute), now)
			return err
		}},
		{"reserve job", func() error {
			_, _, err := store.ReserveServiceCall(ctx, workflow.ServiceCallResult{IdempotencyKey: "job", CreatedAt: now})
			return err
		}},
		{"lookup job", func() error { _, err := store.ServiceCall(ctx, "job"); return err }},
		{"save job", func() error { return store.CompleteServiceCall(ctx, workflow.ServiceCallResult{IdempotencyKey: "job"}) }},
		{"activate job", func() error {
			_, err := store.ActivateServiceJobs(ctx, "worker", []string{"topic"}, 10, now.Add(time.Minute), now)
			return err
		}},
		{"complete job", func() error {
			_, err := store.CompleteServiceJob(ctx, "job", "lease", map[string]any{}, now)
			return err
		}},
		{"fail job", func() error { _, err := store.FailServiceJob(ctx, "job", "lease", "failed", "", now); return err }},
		{"extend job", func() error {
			_, err := store.ExtendServiceJob(ctx, "job", "lease", now.Add(time.Minute), now)
			return err
		}},
		{"release job", func() error { _, err := store.ReleaseServiceJob(ctx, "job", "lease", now); return err }},
		{"retry job", func() error { return store.RetryServiceJob(ctx, "job", now, now) }},
		{"reset job", func() error { return store.ResetServiceJob(ctx, "job", now) }},
		{"list jobs", func() error { _, err := store.ListServiceJobs(ctx, 0); return err }},
		{"events", func() error { _, err := store.ListEvents(ctx, "r", 0); return err }},
		{"recent events", func() error { _, err := store.ListRecentEvents(ctx, 0); return err }},
		{"snapshot publication", func() error { return store.PublishSnapshot(ctx, workflow.WorkflowSnapshot{SnapshotID: "s"}) }},
		{"deployment publication", func() error {
			return store.PublishDeployment(ctx, workflow.WorkflowSnapshot{SnapshotID: "s"}, workflow.WorkflowDeployment{})
		}},
		{"snapshot", func() error { _, err := store.WorkflowSnapshot(ctx, "s"); return err }},
		{"snapshot by commit", func() error { _, err := store.WorkflowSnapshotByCommitHash(ctx, "c"); return err }},
		{"latest revision", func() error { _, err := store.LatestWorkflowSnapshotRevision(ctx, "w"); return err }},
		{"active workflows", func() error { _, err := store.ListActiveWorkflows(ctx); return err }},
		{"active workflow", func() error { _, err := store.ActiveWorkflow(ctx, "w"); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call()
			if err == nil || !strings.Contains(err.Error(), "closed pool") {
				t.Fatalf("database failure not propagated: %v", err)
			}
		})
	}
}
