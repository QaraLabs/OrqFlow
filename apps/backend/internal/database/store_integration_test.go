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
	appruntime "github.com/QaraLabs/OrqFlow/apps/backend/internal/runtime"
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
		{RequestID: "task-request", WorkflowName: "TestFlow", WorkflowSnapshotID: "snapshot", WorkflowCommitHash: "commit", Status: workflow.RequestStatusActive, ActiveExecutions: []workflow.ExecutionState{{ExecutionID: "task-execution", BlockID: "review", Status: workflow.ExecutionStatusWaiting, TaskID: "task-1", TaskTopic: "review"}}, Revision: 1, CreatedAt: now, UpdatedAt: now},
	} {
		if err := store.CreateRequest(ctx, request, nil); err != nil {
			t.Fatal(err)
		}
	}
	taskIDs, taskTotal, err := store.TaskRequestIDs(ctx, "TestFlow", 0, 10)
	if err != nil || taskTotal != 1 || len(taskIDs) != 1 || taskIDs[0] != "task-request" {
		t.Fatalf("task request query = %v/%d, %v", taskIDs, taskTotal, err)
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

func TestPostgresRequestTransitionAtomicallyCommitsJobWrites(t *testing.T) {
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
	schema := "orqflow_transition_" + uuid.NewString()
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
	request := workflow.Request{RequestID: "atomic-request", WorkflowName: "AtomicFlow", WorkflowSnapshotID: "snapshot", WorkflowCommitHash: "commit", Status: workflow.RequestStatusActive, Context: map[string]any{}, Blocks: map[string]workflow.BlockState{}, Revision: 1, CreatedAt: now, UpdatedAt: now}
	if err := store.CreateRequest(ctx, request, nil); err != nil {
		t.Fatal(err)
	}
	job := workflow.ServiceCallResult{IdempotencyKey: "atomic-job", RequestID: request.RequestID, ExecutionID: "execution", BlockID: "service", Topic: "topic", Input: map[string]any{"value": "fresh"}, Status: workflow.ServiceCallStatusAvailable, CreatedAt: now, UpdatedAt: now}
	request.Revision = 2
	request.UpdatedAt = now.Add(time.Second)
	write := appruntime.ServiceJobWrite{Kind: appruntime.ServiceJobReserve, Result: job, Now: request.UpdatedAt}
	if err := store.CommitRequestTransition(ctx, request, nil, 0, []appruntime.ServiceJobWrite{write}); err != workflow.ErrConflict {
		t.Fatalf("expected request CAS conflict, got %v", err)
	}
	if _, err := store.ServiceCall(ctx, job.IdempotencyKey); err != workflow.ErrNotFound {
		t.Fatalf("losing request transition leaked reserved job: err=%v", err)
	}
	current, err := store.GetRequest(ctx, request.RequestID)
	if err != nil || current.Revision != 1 {
		t.Fatalf("conflict changed request: request=%+v err=%v", current, err)
	}
	broken := appruntime.ServiceJobWrite{Kind: "invalid"}
	if err := store.CommitRequestTransition(ctx, request, nil, 1, []appruntime.ServiceJobWrite{write, broken}); err == nil {
		t.Fatal("expected staged write failure")
	}
	if _, err := store.ServiceCall(ctx, job.IdempotencyKey); err != workflow.ErrNotFound {
		t.Fatalf("failed transaction leaked reserved job: err=%v", err)
	}
	current, err = store.GetRequest(ctx, request.RequestID)
	if err != nil || current.Revision != 1 {
		t.Fatalf("failed transaction changed request: request=%+v err=%v", current, err)
	}
	if err := store.CommitRequestTransition(ctx, request, nil, 1, []appruntime.ServiceJobWrite{write}); err != nil {
		t.Fatal(err)
	}
	reserved, err := store.ServiceCall(ctx, job.IdempotencyKey)
	if err != nil || reserved.Input["value"] != "fresh" {
		t.Fatalf("successful transition did not persist reservation: job=%+v err=%v", reserved, err)
	}
}

func TestPostgresInboxDedupScopeWakeAndAtomicConsumption(t *testing.T) {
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
	schema := "orqflow_inbox_" + uuid.NewString()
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
	now := time.Now().UTC().Truncate(time.Microsecond)
	request := workflow.Request{RequestID: "inbox-request", BusinessKey: "shared-key", WorkflowName: "ScopedFlow", WorkflowSnapshotID: "snapshot", WorkflowCommitHash: "commit", Status: workflow.RequestStatusActive, Context: map[string]any{}, Blocks: map[string]workflow.BlockState{}, ActiveExecutions: []workflow.ExecutionState{{ExecutionID: "inbox-execution", BlockID: "wait", Status: workflow.ExecutionStatusWaiting, WaitingTopic: "decision", StartedAt: now, UpdatedAt: now}}, Revision: 1, CreatedAt: now, UpdatedAt: now}
	if err := store.CreateRequest(ctx, request, nil); err != nil {
		t.Fatal(err)
	}
	message := appruntime.InboxMessage{WorkflowID: "ScopedFlow", MessageID: "inbox-message", BusinessKey: "shared-key", Topic: "decision", Payload: map[string]any{"approved": true}, ReceivedAt: now, ExpiresAt: now.Add(time.Hour)}
	stored, inserted, err := store.StoreInboxMessage(ctx, message)
	if err != nil || !inserted || stored.MessageID != message.MessageID {
		t.Fatalf("store message: inserted=%t stored=%+v err=%v", inserted, stored, err)
	}
	duplicate := message
	duplicate.ReceivedAt = now.Add(time.Second)
	duplicate.ExpiresAt = duplicate.ReceivedAt.Add(time.Hour)
	stored, inserted, err = store.StoreInboxMessage(ctx, duplicate)
	if err != nil || inserted || !stored.ExpiresAt.Equal(message.ExpiresAt) {
		t.Fatalf("duplicate did not return original receipt: inserted=%t stored=%+v err=%v", inserted, stored, err)
	}
	if _, err := store.PendingInboxMessage(ctx, "OtherFlow", request.RequestID, request.BusinessKey, message.Topic, now); err != workflow.ErrNotFound {
		t.Fatalf("pending inbox crossed workflow boundary: err=%v", err)
	}
	claimed, err := store.ClaimReadyExecutions(ctx, "test-worker", 4, now.Add(time.Minute), now)
	if err != nil || len(claimed) != 1 || claimed[0].ExecutionID != "inbox-execution" {
		t.Fatalf("inbox did not wake waiting receive execution: executions=%+v err=%v", claimed, err)
	}
	pending, err := store.PendingInboxMessage(ctx, "ScopedFlow", "", request.BusinessKey, message.Topic, now)
	if err != nil || pending.MessageID != message.MessageID {
		t.Fatalf("pending inbox lookup failed: message=%+v err=%v", pending, err)
	}
	request.Revision = 2
	request.UpdatedAt = now.Add(2 * time.Second)
	consume := appruntime.ServiceJobWrite{Kind: appruntime.ServiceJobConsumeInbox, MessageID: message.MessageID, ExecutionID: "inbox-execution", Now: request.UpdatedAt}
	if err := store.CommitRequestTransition(ctx, request, nil, 0, []appruntime.ServiceJobWrite{consume}); err != workflow.ErrConflict {
		t.Fatalf("expected request CAS conflict before inbox consumption, got %v", err)
	}
	if _, err := store.PendingInboxMessage(ctx, "ScopedFlow", "", request.BusinessKey, message.Topic, request.UpdatedAt); err != nil {
		t.Fatalf("CAS loser consumed inbox message: %v", err)
	}
	if err := store.CommitRequestTransition(ctx, request, nil, 1, []appruntime.ServiceJobWrite{consume}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.PendingInboxMessage(ctx, "ScopedFlow", "", request.BusinessKey, message.Topic, request.UpdatedAt); err != workflow.ErrNotFound {
		t.Fatalf("inbox message remained pending after atomic consume: %v", err)
	}
	stored, inserted, err = store.StoreInboxMessage(ctx, duplicate)
	if err != nil || inserted || stored.ConsumedAt == nil || stored.ConsumedRequestID != request.RequestID || stored.ConsumedExecutionID != "inbox-execution" {
		t.Fatalf("consumed receipt was not retained for deduplication: inserted=%t stored=%+v err=%v", inserted, stored, err)
	}
}

func TestPostgresServiceErrorCodePersistenceAndRetry(t *testing.T) {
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
	schema := "orqflow_service_errors_" + uuid.NewString()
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
	legacyDB, err := sql.Open("pgx", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacyDB.ExecContext(ctx, `CREATE TABLE service_call_results (
  idempotency_key TEXT PRIMARY KEY,
  request_id TEXT NOT NULL,
  execution_id TEXT NOT NULL,
  block_id TEXT NOT NULL,
  topic TEXT NOT NULL,
  input JSONB NOT NULL DEFAULT '{}'::jsonb,
  status TEXT NOT NULL,
  response JSONB,
  error TEXT,
  worker_id TEXT,
  lease_token TEXT,
  lease_expires_at TIMESTAMPTZ,
  attempt INTEGER NOT NULL DEFAULT 0,
  available_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
)`)
	_ = legacyDB.Close()
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	store, err := Open(ctx, config.RuntimeConfig{DatabaseURL: parsed.String(), ProjectRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := runMigrations(ctx, store.pool, root); err != nil {
		t.Fatalf("reapplying migrations should be safe: %v", err)
	}
	var errorCodeColumn bool
	if err := store.pool.QueryRow(ctx, `SELECT EXISTS (
  SELECT 1 FROM information_schema.columns
  WHERE table_schema = current_schema() AND table_name = 'service_call_results' AND column_name = 'error_code'
)`).Scan(&errorCodeColumn); err != nil || !errorCodeColumn {
		t.Fatalf("migration did not add error_code: exists=%t err=%v", errorCodeColumn, err)
	}

	now := time.Now().UTC()
	request := workflow.Request{
		RequestID:          "service-error-request",
		BusinessKey:        "business-1",
		WorkflowName:       "ServiceErrorFlow",
		WorkflowSnapshotID: "snapshot-1",
		WorkflowCommitHash: "commit-1",
		Status:             workflow.RequestStatusActive,
		Context:            map[string]any{},
		Blocks:             map[string]workflow.BlockState{},
		Revision:           1,
		CreatedAt:          now,
		UpdatedAt:          now,
		ActiveExecutions: []workflow.ExecutionState{
			{ExecutionID: "failed-execution", BlockID: "failed-service", Status: workflow.ExecutionStatusWaiting, WaitingTopic: "topic.failed", StartedAt: now},
			{ExecutionID: "completed-execution", BlockID: "completed-service", Status: workflow.ExecutionStatusWaiting, WaitingTopic: "topic.completed", StartedAt: now},
		},
	}
	if err := store.CreateRequest(ctx, request, nil); err != nil {
		t.Fatal(err)
	}
	for _, result := range []workflow.ServiceCallResult{
		{IdempotencyKey: "failed-job", RequestID: request.RequestID, ExecutionID: "failed-execution", BlockID: "failed-service", Topic: "topic.failed", Input: map[string]any{"amount": 5}, Status: workflow.ServiceCallStatusAvailable, CreatedAt: now, UpdatedAt: now},
		{IdempotencyKey: "completed-job", RequestID: request.RequestID, ExecutionID: "completed-execution", BlockID: "completed-service", Topic: "topic.completed", Input: map[string]any{"amount": 8}, Status: workflow.ServiceCallStatusAvailable, ErrorCode: "stale-code", CreatedAt: now, UpdatedAt: now},
		{IdempotencyKey: "compat-job", RequestID: request.RequestID, ExecutionID: "compat-execution", BlockID: "compat-service", Topic: "topic.compat", Input: map[string]any{}, Status: workflow.ServiceCallStatusAvailable, ErrorCode: "compat-stale-code", CreatedAt: now, UpdatedAt: now},
	} {
		reserved, inserted, err := store.ReserveServiceCall(ctx, result)
		if err != nil || !inserted {
			t.Fatalf("reserve %s: inserted=%t result=%+v err=%v", result.IdempotencyKey, inserted, reserved, err)
		}
		if result.IdempotencyKey == "completed-job" && reserved.ErrorCode != "stale-code" {
			t.Fatalf("upsert decoder dropped error code: %+v", reserved)
		}
	}
	processingAt := time.Now().UTC().Add(time.Second)
	if err := store.CompleteServiceCall(ctx, workflow.ServiceCallResult{IdempotencyKey: "compat-job", Status: workflow.ServiceCallStatusCompleted, Response: map[string]any{"ok": true}, UpdatedAt: processingAt}); err != nil {
		t.Fatal(err)
	}
	jobs, err := store.ActivateServiceJobs(ctx, "worker-1", []string{"topic.failed", "topic.completed"}, 2, processingAt.Add(time.Minute), processingAt)
	if err != nil || len(jobs) != 2 {
		executions, executionErr := store.queries.ListWorkflowExecutionsByRequest(ctx, request.RequestID)
		serviceJobs, jobsErr := store.ListServiceJobs(ctx, 10)
		t.Fatalf("activate jobs: jobs=%+v err=%v executions=%+v executionErr=%v serviceJobs=%+v jobsErr=%v", jobs, err, executions, executionErr, serviceJobs, jobsErr)
	}
	byID := map[string]workflow.ServiceCallResult{}
	for _, job := range jobs {
		byID[job.IdempotencyKey] = job
	}
	if byID["completed-job"].ErrorCode != "stale-code" {
		t.Fatalf("activation decoder dropped error code: %+v", byID["completed-job"])
	}
	failed, err := store.FailServiceJob(ctx, "failed-job", byID["failed-job"].LeaseToken, "gateway rejected payment", "CustomerDeclined", processingAt)
	if err != nil || failed.Error != "gateway rejected payment" || failed.ErrorCode != "CustomerDeclined" {
		t.Fatalf("failure discriminator not persisted separately: job=%+v err=%v", failed, err)
	}
	completed, err := store.CompleteServiceJob(ctx, "completed-job", byID["completed-job"].LeaseToken, map[string]any{"approved": true}, processingAt)
	if err != nil || completed.ErrorCode != "" || completed.Error != "" {
		t.Fatalf("completion did not clear prior error code: job=%+v err=%v", completed, err)
	}
	listed, err := store.ListServiceJobs(ctx, 10)
	if err != nil || len(listed) != 3 {
		t.Fatalf("list jobs: jobs=%+v err=%v", listed, err)
	}
	for _, job := range listed {
		if job.IdempotencyKey == "failed-job" && (job.Error != "gateway rejected payment" || job.ErrorCode != "CustomerDeclined") {
			t.Fatalf("list decoder lost failure fields: %+v", job)
		}
		if job.IdempotencyKey == "completed-job" && job.ErrorCode != "" {
			t.Fatalf("list decoder returned cleared error code: %+v", job)
		}
		if job.IdempotencyKey == "compat-job" && job.ErrorCode != "" {
			t.Fatalf("compat completion did not clear error code: %+v", job)
		}
	}
	if err := store.RetryServiceJob(ctx, "failed-job", processingAt.Add(time.Second), processingAt); err != nil {
		t.Fatal(err)
	}
	listed, err = store.ListServiceJobs(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, job := range listed {
		if job.IdempotencyKey == "failed-job" && (job.ErrorCode != "" || job.Error != "gateway rejected payment") {
			t.Fatalf("retry did not clear only the discriminator: %+v", job)
		}
	}
	if _, err := store.pool.Exec(ctx, `UPDATE service_call_results SET error_code = $1 WHERE idempotency_key = $2`, "reset-code", "failed-job"); err != nil {
		t.Fatal(err)
	}
	if err := store.ResetServiceJob(ctx, "failed-job", processingAt.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	listed, err = store.ListServiceJobs(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, job := range listed {
		if job.IdempotencyKey == "failed-job" && (job.ErrorCode != "" || job.Error != "") {
			t.Fatalf("reset did not clear error fields: %+v", job)
		}
	}
}
