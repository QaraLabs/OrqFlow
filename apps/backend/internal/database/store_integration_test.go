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
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/operator"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestPostgresIncidentQueriesIgnoreJSONNull(t *testing.T) {
	raw := os.Getenv("ORQFLOW_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("ORQFLOW_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	db, err := sql.Open("pgx", raw)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	schema := "orqflow_incident_" + uuid.NewString()
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := db.ExecContext(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = db.ExecContext(ctx, "DROP SCHEMA "+identifier+" CASCADE") }()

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
	store, err := Open(ctx, config.RuntimeConfig{DatabaseURL: parsed.String(), ProjectRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	now := time.Now().UTC()
	for _, request := range []workflow.Request{
		{RequestID: "completed", WorkflowName: "TestFlow", WorkflowSnapshotID: "snapshot", WorkflowCommitHash: "commit", Status: workflow.RequestStatusCompleted, Revision: 1, CreatedAt: now, UpdatedAt: now},
		{RequestID: "incident", WorkflowName: "TestFlow", WorkflowSnapshotID: "snapshot", WorkflowCommitHash: "commit", Status: workflow.RequestStatusIncidentRestartable, Incident: &workflow.Incident{ExecutionID: "execution", BlockID: "service", Reason: "failed", CreatedAt: now}, Revision: 1, CreatedAt: now, UpdatedAt: now},
	} {
		if err := store.CreateRequest(ctx, request, nil); err != nil {
			t.Fatal(err)
		}
	}

	page, err := store.SearchRequests(ctx, operator.SearchInput{Tab: operator.SearchTabIncidents})
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].RequestID != "incident" {
		t.Fatalf("incident search included JSON null: page=%+v err=%v", page, err)
	}
	counts, err := store.RequestStatusCounts(ctx)
	if err != nil || counts.Incident != 1 {
		t.Fatalf("incident count included JSON null: counts=%+v err=%v", counts, err)
	}
	summaries, err := store.RequestWorkflowCommitSummaries(ctx)
	if err != nil || len(summaries) != 1 || summaries[0].IncidentRequests != 1 {
		t.Fatalf("commit summary included JSON null: summaries=%+v err=%v", summaries, err)
	}
}
