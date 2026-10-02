//go:build e2e

package database

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/database/dbgen"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/operator"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type coverageRejectedRow struct{ err error }

func (r coverageRejectedRow) Scan(...any) error { return r.err }

type coverageQueryFailure struct {
	db   dbgen.DBTX
	name string
}

func (db coverageQueryFailure) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return db.db.Exec(ctx, sql, args...)
}

func (db coverageQueryFailure) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "-- name: "+db.name+" ") {
		return nil, errors.New("injected query failure")
	}
	return db.db.Query(ctx, sql, args...)
}

func (db coverageQueryFailure) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "-- name: "+db.name+" ") {
		return coverageRejectedRow{errors.New("injected query failure")}
	}
	return db.db.QueryRow(ctx, sql, args...)
}

func TestCoverageOperatorPagesPropagateEachQueryPhaseFailure(t *testing.T) {
	s, ctx := coverageStore(t)
	for _, tt := range []struct {
		name string
		call func() error
	}{
		{"CountSearchRequests", func() error { _, err := s.SearchRequests(ctx, operator.SearchInput{}); return err }},
		{"CountTaskRequests", func() error { _, _, err := s.TaskRequestIDs(ctx, "Approval", 0, 10); return err }},
		{"ListTaskRequestIDs", func() error { _, _, err := s.TaskRequestIDs(ctx, "Approval", 0, 10); return err }},
		{"CountRequestEvents", func() error { _, _, err := s.ListEventsPage(ctx, "request", 0, 10); return err }},
		{"ListRequestEventsPage", func() error { _, _, err := s.ListEventsPage(ctx, "request", 0, 10); return err }},
		{"ListWorkflowSnapshots", func() error { _, err := s.ListWorkflowSnapshots(ctx, "Approval"); return err }},
		{"WorkflowOverviewCounts", func() error { _, err := s.WorkflowOverview(ctx, "Approval", "snapshot"); return err }},
		{"WorkflowSnapshotRequestCounts", func() error { _, err := s.WorkflowOverview(ctx, "Approval", "snapshot"); return err }},
		{"WorkflowExecutionActivity", func() error { _, err := s.WorkflowOverview(ctx, "Approval", "snapshot"); return err }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s.queries = dbgen.New(coverageQueryFailure{db: s.pool, name: tt.name})
			if err := tt.call(); err == nil || err.Error() != "injected query failure" {
				t.Fatalf("query phase incorrectly acknowledged: %v", err)
			}
		})
	}
}

func TestCoverageOpenRejectsInvalidConnectionAndMigrationSources(t *testing.T) {
	if _, err := Open(context.Background(), config.RuntimeConfig{DatabaseURL: "postgres://%invalid"}); err == nil {
		t.Fatal("invalid connection string accepted")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := Open(ctx, config.RuntimeConfig{DatabaseURL: "postgres://test@127.0.0.1:1/unavailable?sslmode=disable"}); err == nil {
		t.Fatal("unreachable database acknowledged")
	}
	s, ctx := coverageStore(t)
	if _, err := Open(ctx, config.RuntimeConfig{DatabaseURL: s.pool.Config().ConnString(), ProjectRoot: t.TempDir()}); err == nil {
		t.Fatal("missing migration source accepted")
	}
	for _, tt := range []struct{ name, sql string }{
		{"invalid SQL", "THIS IS NOT SQL"},
		{"deferred commit failure", `CREATE TABLE missing_parent(id int PRIMARY KEY); CREATE TABLE missing_child(id int REFERENCES missing_parent(id) DEFERRABLE INITIALLY DEFERRED); INSERT INTO missing_child VALUES(1);`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "apps", "backend", "db", "migrations")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "001_init.sql"), []byte(tt.sql), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := runMigrations(ctx, s.pool, root); err == nil {
				t.Fatal("invalid migration transaction committed")
			}
			var exists *string
			if err := s.pool.QueryRow(ctx, `SELECT to_regclass('missing_parent')::text`).Scan(&exists); err != nil || exists != nil {
				t.Fatalf("failed migration leaked schema: %v %v", exists, err)
			}
		})
	}
}

func TestCoverageDeploymentRollbackPreservesPreviousActivation(t *testing.T) {
	for _, phase := range []string{"snapshot", "activation", "deployment"} {
		t.Run(phase, func(t *testing.T) {
			s, ctx := coverageStore(t)
			now := time.Now().UTC()
			before := workflow.WorkflowSnapshot{SnapshotID: "before", CommitHash: "old", Revision: 1, Lifecycle: workflow.WorkflowSnapshotLifecycleActive, Definition: workflow.WorkflowDefinition{Name: "Approval"}, PublishedAt: now, LastContractUpdatedAt: now}
			if err := s.PublishSnapshot(ctx, before); err != nil {
				t.Fatal(err)
			}
			after := before
			after.SnapshotID = "after"
			after.CommitHash = "new"
			after.Revision = 2
			switch phase {
			case "snapshot":
				coverageRejectWrites(t, s, ctx, "workflow_snapshots", "INSERT", "")
			case "activation":
				coverageRejectWrites(t, s, ctx, "active_workflows", "INSERT OR UPDATE", "")
			case "deployment":
				coverageRejectWrites(t, s, ctx, "workflow_deployments", "INSERT", "")
			}
			if err := s.PublishDeployment(ctx, after, workflow.WorkflowDeployment{DeploymentID: "deployment", Source: workflow.DeploymentSource{Type: "local", Path: "flow.orq"}, CreatedAt: now}); err == nil {
				t.Fatal("failed deployment acknowledged")
			}
			active, err := s.ActiveWorkflow(ctx, "Approval")
			if err != nil || active.SnapshotID != "before" {
				t.Fatalf("failed deployment replaced activation: %+v %v", active, err)
			}
			if _, err := s.WorkflowSnapshot(ctx, "after"); !errors.Is(err, workflow.ErrNotFound) {
				t.Fatalf("failed deployment persisted snapshot: %v", err)
			}
			if phase == "snapshot" {
				if err := s.PublishSnapshot(ctx, after); err == nil {
					t.Fatal("snapshot publication swallowed write failure")
				}
			}
		})
	}
}
