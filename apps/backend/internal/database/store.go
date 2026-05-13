// Package database persists OrqFlow runtime state.
package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/database/dbgen"
	appruntime "github.com/QaraLabs/OrqFlow/apps/backend/internal/runtime"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool    *pgxpool.Pool
	queries *dbgen.Queries
}

func Open(ctx context.Context, cfg config.Config) (*Store, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	if cfg.DBMaxConns > 0 {
		poolCfg.MaxConns = cfg.DBMaxConns
	}
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	if err := runMigrations(ctx, pool, cfg.ProjectRoot); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool, queries: dbgen.New(pool)}, nil
}

func (s *Store) Close() error {
	s.pool.Close()
	return nil
}

func runMigrations(ctx context.Context, pool *pgxpool.Pool, projectRoot string) error {
	migrationsDir := filepath.Join(projectRoot, "apps", "backend", "db", "migrations")
	files, err := os.ReadDir(migrationsDir)
	if err != nil {
		return err
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].Name() < files[j].Name()
	})
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	queries := dbgen.New(tx)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('orqflow.migrations'))"); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	if err := queries.EnsureSchemaMigrations(ctx); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	applied, err := queries.ListAppliedMigrations(ctx)
	if err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	seen := make(map[int64]bool, len(applied))
	for _, version := range applied {
		seen[version] = true
	}
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".sql") {
			continue
		}
		version, err := migrationVersion(file.Name())
		if err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if seen[version] {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(migrationsDir, file.Name()))
		if err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if _, err := tx.Exec(ctx, string(raw)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("apply migration %s: %w", file.Name(), err)
		}
		if err := queries.RecordMigration(ctx, dbgen.RecordMigrationParams{Version: version, Name: file.Name()}); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
	}
	return tx.Commit(ctx)
}

func migrationVersion(name string) (int64, error) {
	prefix, _, ok := strings.Cut(name, "_")
	if !ok {
		prefix = strings.TrimSuffix(name, ".sql")
	}
	version, err := strconv.ParseInt(prefix, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse migration version %q: %w", name, err)
	}
	return version, nil
}

func (s *Store) BootstrapEmpty(ctx context.Context, status workflow.RuntimeStatus) error {
	if _, err := s.queries.RuntimeStatus(ctx); err == nil {
		return nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return s.queries.UpsertWorkflowRuntime(ctx, dbgen.UpsertWorkflowRuntimeParams{
		ActiveSnapshotID: pgtype.Text{},
		ActiveCommitHash: pgtype.Text{},
		Status:           encode(status),
	})
}

func (s *Store) ListRequests(ctx context.Context, includeCompleted bool) ([]workflow.Request, error) {
	var (
		rows []dbgen.Request
		err  error
	)
	if includeCompleted {
		rows, err = s.queries.ListRequests(ctx)
	} else {
		rows, err = s.queries.ListActiveRequests(ctx)
	}
	if err != nil {
		return nil, err
	}
	requests := make([]workflow.Request, 0, len(rows))
	for _, row := range rows {
		request, err := decodeRequest(row)
		if err != nil {
			return nil, err
		}
		requests = append(requests, request)
	}
	return requests, nil
}

func (s *Store) ListDeployments(ctx context.Context, limit int) ([]workflow.WorkflowDeploymentSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.queries.ListWorkflowDeployments(ctx, int32(limit))
	if err != nil {
		return nil, err
	}
	items := make([]workflow.WorkflowDeploymentSummary, 0, len(rows))
	for _, row := range rows {
		item, err := decodeDeploymentSummary(row)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (s *Store) GetRequest(ctx context.Context, requestID string) (workflow.Request, error) {
	row, err := s.queries.GetRequest(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return workflow.Request{}, workflow.ErrNotFound
	}
	if err != nil {
		return workflow.Request{}, err
	}
	return decodeRequest(row)
}

func (s *Store) CreateRequest(ctx context.Context, request workflow.Request, events []workflow.RequestEvent) error {
	return s.withTx(ctx, func(q *dbgen.Queries) error {
		if err := q.CreateRequest(ctx, dbgen.CreateRequestParams{
			RequestID:               request.RequestID,
			WorkflowName:            request.WorkflowName,
			WorkflowSnapshotID:      request.WorkflowSnapshotID,
			WorkflowCommitHash:      request.WorkflowCommitHash,
			WorkflowShortCommitHash: request.WorkflowShortCommitHash,
			WorkflowSourceRef:       request.WorkflowSourceRef,
			Status:                  string(request.Status),
			RequestContext:          encode(request.Context),
			Blocks:                  encode(request.Blocks),
			Executions:              encode(request.ActiveExecutions),
			Incident:                encodeNullable(request.Incident),
			Metadata:                encode(request.Metadata),
			Revision:                request.Revision,
			CreatedAt:               pgtype.Timestamp{Time: request.CreatedAt, Valid: true},
			UpdatedAt:               pgtype.Timestamp{Time: request.UpdatedAt, Valid: true},
		}); err != nil {
			return err
		}
		if err := syncWorkflowExecutions(ctx, q, request); err != nil {
			return err
		}
		return appendEvents(ctx, q, events)
	})
}

func (s *Store) UpdateRequest(ctx context.Context, request workflow.Request, events []workflow.RequestEvent, expectedRevision int64) error {
	return s.withTx(ctx, func(q *dbgen.Queries) error {
		affected, err := q.UpdateRequest(ctx, dbgen.UpdateRequestParams{
			RequestID:               request.RequestID,
			WorkflowName:            request.WorkflowName,
			WorkflowSnapshotID:      request.WorkflowSnapshotID,
			WorkflowCommitHash:      request.WorkflowCommitHash,
			WorkflowShortCommitHash: request.WorkflowShortCommitHash,
			WorkflowSourceRef:       request.WorkflowSourceRef,
			Status:                  string(request.Status),
			RequestContext:          encode(request.Context),
			Blocks:                  encode(request.Blocks),
			Executions:              encode(request.ActiveExecutions),
			Incident:                encodeNullable(request.Incident),
			Metadata:                encode(request.Metadata),
			Revision:                request.Revision,
			UpdatedAt:               pgtype.Timestamp{Time: request.UpdatedAt, Valid: true},
			ExpectedRevision:        expectedRevision,
		})
		if err != nil {
			return err
		}
		if affected == 0 {
			return workflow.ErrConflict
		}
		if err := syncWorkflowExecutions(ctx, q, request); err != nil {
			return err
		}
		return appendEvents(ctx, q, events)
	})
}

func (s *Store) ClaimReadyExecutions(ctx context.Context, owner string, limit int, leaseExpiresAt time.Time, now time.Time) ([]workflow.WorkflowExecution, error) {
	if limit <= 0 {
		limit = 1
	}
	rows, err := s.queries.ClaimReadyWorkflowExecutions(ctx, dbgen.ClaimReadyWorkflowExecutionsParams{
		LeaseOwner:     pgtype.Text{String: owner, Valid: owner != ""},
		LeaseExpiresAt: pgtype.Timestamptz{Time: leaseExpiresAt, Valid: true},
		Now:            pgtype.Timestamptz{Time: now, Valid: true},
		LimitRows:      int32(limit),
	})
	if err != nil {
		return nil, err
	}
	executions := make([]workflow.WorkflowExecution, 0, len(rows))
	for _, row := range rows {
		executions = append(executions, decodeWorkflowExecution(row))
	}
	return executions, nil
}

func (s *Store) ReserveServiceCall(ctx context.Context, result workflow.ServiceCallResult) (workflow.ServiceCallResult, bool, error) {
	row, err := s.queries.UpsertServiceCallResult(ctx, dbgen.UpsertServiceCallResultParams{
		IdempotencyKey: result.IdempotencyKey,
		RequestID:      result.RequestID,
		ExecutionID:    result.ExecutionID,
		BlockID:        result.BlockID,
		Status:         string(result.Status),
		Response:       encode(result.Response),
		Error:          pgtype.Text{String: result.Error, Valid: result.Error != ""},
		CreatedAt:      pgtype.Timestamptz{Time: result.CreatedAt, Valid: true},
		UpdatedAt:      pgtype.Timestamptz{Time: result.UpdatedAt, Valid: true},
	})
	if err != nil {
		return workflow.ServiceCallResult{}, false, err
	}
	return decodeServiceCallResult(row), row.Inserted, nil
}

func (s *Store) CompleteServiceCall(ctx context.Context, result workflow.ServiceCallResult) error {
	return s.queries.CompleteServiceCallResult(ctx, dbgen.CompleteServiceCallResultParams{
		IdempotencyKey: result.IdempotencyKey,
		Status:         string(result.Status),
		Response:       encode(result.Response),
		Error:          pgtype.Text{String: result.Error, Valid: result.Error != ""},
		UpdatedAt:      pgtype.Timestamptz{Time: result.UpdatedAt, Valid: true},
	})
}

func (s *Store) RuntimeQueue(ctx context.Context) (workflow.RuntimeQueueSummary, error) {
	rows, err := s.queries.RuntimeQueueStatusCounts(ctx)
	if err != nil {
		return workflow.RuntimeQueueSummary{}, err
	}
	summary := workflow.RuntimeQueueSummary{Statuses: make([]workflow.RuntimeQueueStatus, 0, len(rows))}
	for _, row := range rows {
		summary.Statuses = append(summary.Statuses, workflow.RuntimeQueueStatus{
			Status:          workflow.WorkflowExecutionStatus(row.Status),
			Count:           int(row.Count),
			OldestRunAt:     anyTimePtr(row.OldestRunAt),
			NextLeaseExpiry: anyTimePtr(row.NextLeaseExpiry),
		})
	}
	return summary, nil
}

func (s *Store) RuntimeWorkers(ctx context.Context) ([]workflow.RuntimeWorkerSummary, error) {
	rows, err := s.queries.RuntimeWorkerLeases(ctx)
	if err != nil {
		return nil, err
	}
	workers := make([]workflow.RuntimeWorkerSummary, 0, len(rows))
	for _, row := range rows {
		workers = append(workers, workflow.RuntimeWorkerSummary{
			WorkerID:        row.LeaseOwner.String,
			LeasedCount:     int(row.LeasedCount),
			LastSeenAt:      anyTime(row.LastSeenAt),
			NextLeaseExpiry: anyTimePtr(row.NextLeaseExpiry),
		})
	}
	return workers, nil
}

func (s *Store) ListEvents(ctx context.Context, requestID string, limit int) ([]workflow.RequestEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.queries.ListEvents(ctx, dbgen.ListEventsParams{RequestID: requestID, LimitRows: int32(limit)})
	if err != nil {
		return nil, err
	}
	return decodeEvents(rows)
}

func (s *Store) ListRecentEvents(ctx context.Context, limit int) ([]workflow.RequestEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.queries.ListRecentEvents(ctx, int32(limit))
	if err != nil {
		return nil, err
	}
	return decodeEvents(rows)
}

func (s *Store) PublishSnapshot(ctx context.Context, snapshot workflow.WorkflowSnapshot, status workflow.RuntimeStatus) error {
	return s.withTx(ctx, func(q *dbgen.Queries) error {
		if err := q.CreateWorkflowSnapshot(ctx, dbgen.CreateWorkflowSnapshotParams{
			SnapshotID:        snapshot.SnapshotID,
			CommitHash:        snapshot.CommitHash,
			ShortCommitHash:   snapshot.ShortCommitHash,
			SourceRef:         snapshot.SourceRef,
			SourceGraphHash:   snapshot.SourceGraphHash,
			SourceGraph:       encode(snapshot.SourceGraph),
			Revision:          int32(snapshot.Revision),
			Lifecycle:         string(snapshot.Lifecycle),
			Definition:        encode(snapshot.Definition),
			SourceContract:    snapshot.SourceContract,
			Validation:        encode(snapshot.ValidationIssues),
			PublishedAt:       pgtype.Timestamp{Time: snapshot.PublishedAt, Valid: true},
			ContractUpdatedAt: pgtype.Timestamp{Time: snapshot.LastContractUpdatedAt, Valid: true},
		}); err != nil {
			return err
		}
		return q.UpsertWorkflowRuntime(ctx, dbgen.UpsertWorkflowRuntimeParams{
			ActiveSnapshotID: pgtype.Text{String: snapshot.SnapshotID, Valid: true},
			ActiveCommitHash: pgtype.Text{String: snapshot.CommitHash, Valid: true},
			Status:           encode(status),
		})
	})
}

func (s *Store) PublishDeployment(ctx context.Context, snapshot workflow.WorkflowSnapshot, status workflow.RuntimeStatus, deployment workflow.WorkflowDeployment) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	q := s.queries.WithTx(tx)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('orqflow.deploy.default'))"); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	if err := q.CreateWorkflowSnapshot(ctx, dbgen.CreateWorkflowSnapshotParams{
		SnapshotID:        snapshot.SnapshotID,
		CommitHash:        snapshot.CommitHash,
		ShortCommitHash:   snapshot.ShortCommitHash,
		SourceRef:         snapshot.SourceRef,
		SourceGraphHash:   snapshot.SourceGraphHash,
		SourceGraph:       encode(snapshot.SourceGraph),
		Revision:          int32(snapshot.Revision),
		Lifecycle:         string(snapshot.Lifecycle),
		Definition:        encode(snapshot.Definition),
		SourceContract:    snapshot.SourceContract,
		Validation:        encode(snapshot.ValidationIssues),
		PublishedAt:       pgtype.Timestamp{Time: snapshot.PublishedAt, Valid: true},
		ContractUpdatedAt: pgtype.Timestamp{Time: snapshot.LastContractUpdatedAt, Valid: true},
	}); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	if err := q.UpsertWorkflowRuntime(ctx, dbgen.UpsertWorkflowRuntimeParams{
		ActiveSnapshotID: pgtype.Text{String: snapshot.SnapshotID, Valid: true},
		ActiveCommitHash: pgtype.Text{String: snapshot.CommitHash, Valid: true},
		Status:           encode(status),
	}); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	if err := q.CreateWorkflowDeployment(ctx, dbgen.CreateWorkflowDeploymentParams{
		DeploymentID:       deployment.DeploymentID,
		Status:             string(deployment.Status),
		SnapshotID:         snapshot.SnapshotID,
		Source:             encode(deployment.Source),
		Ci:                 encode(deployment.CI),
		Actor:              deployment.Actor,
		CommitHash:         deployment.Source.CommitHash,
		WorkflowPath:       deployment.Source.Path,
		SnapshotCommitHash: snapshot.CommitHash,
		CreatedAt:          pgtype.Timestamp{Time: deployment.CreatedAt, Valid: true},
	}); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) WorkflowSnapshot(ctx context.Context, snapshotID string) (workflow.WorkflowSnapshot, error) {
	return s.getSnapshot(ctx, snapshotID)
}

func (s *Store) WorkflowSnapshotByCommitHash(ctx context.Context, commitHash string) (workflow.WorkflowSnapshot, error) {
	row, err := s.queries.GetWorkflowSnapshotByCommitHash(ctx, commitHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return workflow.WorkflowSnapshot{}, workflow.ErrNotFound
	}
	if err != nil {
		return workflow.WorkflowSnapshot{}, err
	}
	return decodeSnapshot(row)
}

func (s *Store) LatestSnapshotRevision(ctx context.Context, sourceGraphHash string) (int, error) {
	revision, err := s.queries.LatestSnapshotRevision(ctx, sourceGraphHash)
	return int(revision), err
}

func (s *Store) ActiveSnapshot(ctx context.Context) (workflow.WorkflowSnapshot, error) {
	snapshotID, err := s.queries.ActiveSnapshotID(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return workflow.WorkflowSnapshot{}, workflow.ErrNoActiveWorkflow
	}
	if err != nil {
		return workflow.WorkflowSnapshot{}, err
	}
	if !snapshotID.Valid || snapshotID.String == "" {
		return workflow.WorkflowSnapshot{}, workflow.ErrNoActiveWorkflow
	}
	return s.getSnapshot(ctx, snapshotID.String)
}

func (s *Store) UpdateRuntimeStatus(ctx context.Context, status workflow.RuntimeStatus) error {
	return s.withTx(ctx, func(q *dbgen.Queries) error {
		snapshotID, err := q.ActiveSnapshotID(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return workflow.ErrNoActiveWorkflow
		}
		if err != nil {
			return err
		}
		return q.UpsertWorkflowRuntime(ctx, dbgen.UpsertWorkflowRuntimeParams{
			ActiveSnapshotID: snapshotID,
			ActiveCommitHash: pgtype.Text{String: status.CommitHash, Valid: status.CommitHash != ""},
			Status:           encode(status),
		})
	})
}

func (s *Store) RuntimeStatus(ctx context.Context) (workflow.RuntimeStatus, error) {
	raw, err := s.queries.RuntimeStatus(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return workflow.RuntimeStatus{}, workflow.ErrNoActiveWorkflow
	}
	if err != nil {
		return workflow.RuntimeStatus{}, err
	}
	var status workflow.RuntimeStatus
	if err := json.Unmarshal(raw, &status); err != nil {
		return workflow.RuntimeStatus{}, err
	}
	return status, nil
}

func (s *Store) getSnapshot(ctx context.Context, snapshotID string) (workflow.WorkflowSnapshot, error) {
	row, err := s.queries.GetWorkflowSnapshot(ctx, snapshotID)
	if errors.Is(err, pgx.ErrNoRows) {
		return workflow.WorkflowSnapshot{}, workflow.ErrNotFound
	}
	if err != nil {
		return workflow.WorkflowSnapshot{}, err
	}
	return decodeSnapshot(row)
}

func (s *Store) withTx(ctx context.Context, fn func(*dbgen.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	if err := fn(s.queries.WithTx(tx)); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

func appendEvents(ctx context.Context, q *dbgen.Queries, events []workflow.RequestEvent) error {
	for _, event := range events {
		if err := q.CreateRequestEvent(ctx, dbgen.CreateRequestEventParams{
			EventID:       event.EventID,
			RequestID:     event.RequestID,
			ExecutionID:   pgtype.Text{String: event.ExecutionID, Valid: event.ExecutionID != ""},
			Type:          event.Type,
			Message:       event.Message,
			Payload:       encode(event.Payload),
			CorrelationID: pgtype.Text{String: event.Correlation, Valid: event.Correlation != ""},
			OccurredAt:    pgtype.Timestamp{Time: event.OccurredAt, Valid: true},
		}); err != nil {
			return err
		}
	}
	return nil
}

func syncWorkflowExecutions(ctx context.Context, q *dbgen.Queries, request workflow.Request) error {
	now := request.UpdatedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if status, ok := terminalWorkflowExecutionStatus(request.Status); ok {
		if err := q.MarkRequestWorkflowExecutionsTerminal(ctx, dbgen.MarkRequestWorkflowExecutionsTerminalParams{
			RequestID: request.RequestID,
			Status:    string(status),
			UpdatedAt: pgtype.Timestamptz{Time: now, Valid: true},
		}); err != nil {
			return err
		}
	}
	for _, execution := range request.ActiveExecutions {
		queue := workflowExecutionFromRequest(request, execution, now)
		if err := q.UpsertWorkflowExecution(ctx, dbgen.UpsertWorkflowExecutionParams{
			ExecutionID:        queue.ExecutionID,
			RequestID:          queue.RequestID,
			WorkflowSnapshotID: queue.WorkflowSnapshotID,
			BlockID:            queue.BlockID,
			Status:             string(queue.Status),
			RunAt:              pgtype.Timestamptz{Time: queue.RunAt, Valid: true},
			WaitingTopic:       pgtype.Text{String: queue.WaitingTopic, Valid: queue.WaitingTopic != ""},
			LeaseOwner:         pgtype.Text{String: queue.LeaseOwner, Valid: queue.LeaseOwner != ""},
			LeaseExpiresAt:     timePtrTimestamptz(queue.LeaseExpiresAt),
			Attempt:            int32(queue.Attempt),
			IdempotencyKey:     queue.IdempotencyKey,
			CreatedAt:          pgtype.Timestamptz{Time: queue.CreatedAt, Valid: true},
			UpdatedAt:          pgtype.Timestamptz{Time: queue.UpdatedAt, Valid: true},
		}); err != nil {
			return err
		}
	}
	return nil
}

func terminalWorkflowExecutionStatus(status workflow.RequestStatus) (workflow.WorkflowExecutionStatus, bool) {
	switch status {
	case workflow.RequestStatusCompleted:
		return workflow.WorkflowExecutionStatusCompleted, true
	case workflow.RequestStatusCancelled:
		return workflow.WorkflowExecutionStatusCancelled, true
	case workflow.RequestStatusFailed:
		return workflow.WorkflowExecutionStatusIncident, true
	default:
		return "", false
	}
}

func workflowExecutionFromRequest(request workflow.Request, execution workflow.ExecutionState, now time.Time) workflow.WorkflowExecution {
	var status workflow.WorkflowExecutionStatus
	runAt := now
	waitingTopic := execution.WaitingTopic
	switch execution.Status {
	case workflow.ExecutionStatusWaiting:
		if execution.WakeUpAt != nil {
			runAt = *execution.WakeUpAt
			status = workflow.WorkflowExecutionStatusReady
		} else {
			status = workflow.WorkflowExecutionStatusWaiting
		}
	case workflow.ExecutionStatusCompleted, workflow.ExecutionStatusKilled:
		status = workflow.WorkflowExecutionStatusCompleted
	case workflow.ExecutionStatusCancelled:
		status = workflow.WorkflowExecutionStatusCancelled
	case workflow.ExecutionStatusIncident:
		status = workflow.WorkflowExecutionStatusIncident
	default:
		status = workflow.WorkflowExecutionStatusReady
	}
	createdAt := execution.StartedAt
	if createdAt.IsZero() {
		createdAt = request.CreatedAt
	}
	if createdAt.IsZero() {
		createdAt = now
	}
	updatedAt := execution.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = now
	}
	return workflow.WorkflowExecution{
		ExecutionID:        execution.ExecutionID,
		RequestID:          request.RequestID,
		WorkflowSnapshotID: request.WorkflowSnapshotID,
		BlockID:            execution.BlockID,
		Status:             status,
		RunAt:              runAt,
		WaitingTopic:       waitingTopic,
		Attempt:            execution.Attempts,
		IdempotencyKey:     serviceCallID(request.RequestID, execution.ExecutionID, execution.BlockID),
		CreatedAt:          createdAt,
		UpdatedAt:          updatedAt,
	}
}

func serviceCallID(requestID, executionID, blockID string) string {
	return requestID + ":" + executionID + ":" + blockID
}

func timePtrTimestamptz(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *value, Valid: true}
}

func decodeRequest(row dbgen.Request) (workflow.Request, error) {
	request := workflow.Request{
		RequestID:               row.RequestID,
		WorkflowName:            row.WorkflowName,
		WorkflowSnapshotID:      row.WorkflowSnapshotID,
		WorkflowCommitHash:      row.WorkflowCommitHash,
		WorkflowShortCommitHash: row.WorkflowShortCommitHash,
		WorkflowSourceRef:       row.WorkflowSourceRef,
		Status:                  workflow.RequestStatus(row.Status),
		Revision:                row.Revision,
		CreatedAt:               row.CreatedAt.Time,
		UpdatedAt:               row.UpdatedAt.Time,
	}
	if err := json.Unmarshal(row.Context, &request.Context); err != nil {
		return workflow.Request{}, fmt.Errorf("decode request context: %w", err)
	}
	if err := json.Unmarshal(row.Blocks, &request.Blocks); err != nil {
		return workflow.Request{}, fmt.Errorf("decode request blocks: %w", err)
	}
	if err := json.Unmarshal(row.Executions, &request.ActiveExecutions); err != nil {
		return workflow.Request{}, fmt.Errorf("decode request executions: %w", err)
	}
	if err := json.Unmarshal(row.Incident, &request.Incident); err != nil {
		return workflow.Request{}, fmt.Errorf("decode request incident: %w", err)
	}
	if err := json.Unmarshal(row.Metadata, &request.Metadata); err != nil {
		return workflow.Request{}, fmt.Errorf("decode request metadata: %w", err)
	}
	return request, nil
}

func decodeEvents(rows []dbgen.RequestEvent) ([]workflow.RequestEvent, error) {
	events := make([]workflow.RequestEvent, 0, len(rows))
	for _, row := range rows {
		event := workflow.RequestEvent{
			EventID:    row.EventID,
			RequestID:  row.RequestID,
			Type:       row.Type,
			Message:    row.Message,
			OccurredAt: row.OccurredAt.Time,
		}
		if row.ExecutionID.Valid {
			event.ExecutionID = row.ExecutionID.String
		}
		if row.CorrelationID.Valid {
			event.Correlation = row.CorrelationID.String
		}
		if err := json.Unmarshal(row.Payload, &event.Payload); err != nil {
			return nil, fmt.Errorf("decode request event payload: %w", err)
		}
		events = append(events, event)
	}
	return events, nil
}

func decodeDeploymentSummary(row dbgen.WorkflowDeployment) (workflow.WorkflowDeploymentSummary, error) {
	var source workflow.DeploymentSource
	if len(row.Source) > 0 {
		if err := json.Unmarshal(row.Source, &source); err != nil {
			return workflow.WorkflowDeploymentSummary{}, fmt.Errorf("decode workflow deployment source: %w", err)
		}
	}
	commitHash := firstNonEmpty(row.SnapshotCommitHash, row.CommitHash, source.CommitHash)
	shortCommitHash := firstNonEmpty(source.ShortCommitHash, workflow.ShortCommit(commitHash))
	return workflow.WorkflowDeploymentSummary{
		DeploymentID:       row.DeploymentID,
		Status:             workflow.WorkflowDeploymentStatus(row.Status),
		SnapshotID:         row.SnapshotID,
		CommitHash:         commitHash,
		ShortCommitHash:    shortCommitHash,
		SourceRef:          deploymentSourceRef(source, row.WorkflowPath),
		WorkflowPath:       row.WorkflowPath,
		SnapshotCommitHash: commitHash,
		CreatedAt:          row.CreatedAt.Time,
	}, nil
}

func deploymentSourceRef(source workflow.DeploymentSource, workflowPath string) string {
	path := firstNonEmpty(source.Path, workflowPath)
	switch source.Type {
	case "local":
		return workflow.SourcePrefixLocal + path
	case "git":
		if source.Remote != "" && source.CommitHash != "" && path != "" {
			return fmt.Sprintf("git+%s@%s:%s", source.Remote, source.CommitHash, path)
		}
	}
	return path
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func decodeWorkflowExecution(row dbgen.WorkflowExecution) workflow.WorkflowExecution {
	return workflow.WorkflowExecution{
		ExecutionID:        row.ExecutionID,
		RequestID:          row.RequestID,
		WorkflowSnapshotID: row.WorkflowSnapshotID,
		BlockID:            row.BlockID,
		Status:             workflow.WorkflowExecutionStatus(row.Status),
		RunAt:              row.RunAt.Time,
		WaitingTopic:       row.WaitingTopic.String,
		LeaseOwner:         row.LeaseOwner.String,
		LeaseExpiresAt:     timestamptzPtr(row.LeaseExpiresAt),
		Attempt:            int(row.Attempt),
		IdempotencyKey:     row.IdempotencyKey,
		CreatedAt:          row.CreatedAt.Time,
		UpdatedAt:          row.UpdatedAt.Time,
	}
}

func decodeServiceCallResult(row dbgen.UpsertServiceCallResultRow) workflow.ServiceCallResult {
	var response map[string]any
	_ = json.Unmarshal(row.Response, &response)
	return workflow.ServiceCallResult{
		IdempotencyKey: row.IdempotencyKey,
		RequestID:      row.RequestID,
		ExecutionID:    row.ExecutionID,
		BlockID:        row.BlockID,
		Status:         workflow.ServiceCallStatus(row.Status),
		Response:       response,
		Error:          row.Error.String,
		CreatedAt:      row.CreatedAt.Time,
		UpdatedAt:      row.UpdatedAt.Time,
	}
}

func timestamptzPtr(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}

func anyTime(value any) time.Time {
	if parsed, ok := value.(time.Time); ok {
		return parsed
	}
	return time.Time{}
}

func anyTimePtr(value any) *time.Time {
	parsed := anyTime(value)
	if parsed.IsZero() {
		return nil
	}
	return &parsed
}

func decodeSnapshot(row dbgen.WorkflowSnapshot) (workflow.WorkflowSnapshot, error) {
	snapshot := workflow.WorkflowSnapshot{
		SnapshotID:            row.SnapshotID,
		CommitHash:            row.CommitHash,
		ShortCommitHash:       row.ShortCommitHash,
		SourceRef:             row.SourceRef,
		SourceGraphHash:       row.SourceGraphHash,
		Revision:              int(row.Revision),
		Lifecycle:             workflow.WorkflowSnapshotLifecycle(row.Lifecycle),
		SourceContract:        row.SourceContract,
		PublishedAt:           row.PublishedAt.Time,
		LastContractUpdatedAt: row.ContractUpdatedAt.Time,
	}
	if err := json.Unmarshal(row.SourceGraph, &snapshot.SourceGraph); err != nil {
		return workflow.WorkflowSnapshot{}, fmt.Errorf("decode workflow source graph: %w", err)
	}
	if err := json.Unmarshal(row.Definition, &snapshot.Definition); err != nil {
		return workflow.WorkflowSnapshot{}, fmt.Errorf("decode workflow definition: %w", err)
	}
	if err := json.Unmarshal(row.Validation, &snapshot.ValidationIssues); err != nil {
		return workflow.WorkflowSnapshot{}, fmt.Errorf("decode workflow validation issues: %w", err)
	}
	return snapshot, nil
}

var _ appruntime.Repository = (*Store)(nil)
