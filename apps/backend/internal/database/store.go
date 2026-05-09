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
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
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

func (s *Store) Bootstrap(ctx context.Context, version workflow.WorkflowVersion, watcher workflow.WatcherStatus) error {
	if _, err := s.ActiveVersion(ctx); err == nil {
		return nil
	}
	return s.PublishVersion(ctx, version, watcher)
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
			RequestID:       request.RequestID,
			WorkflowName:    request.WorkflowName,
			WorkflowVersion: request.WorkflowVersion,
			Status:          string(request.Status),
			RequestContext:  encode(request.Context),
			Blocks:          encode(request.Blocks),
			Executions:      encode(request.ActiveExecutions),
			Incident:        encodeNullable(request.Incident),
			Metadata:        encode(request.Metadata),
			Revision:        request.Revision,
			CreatedAt:       pgtype.Timestamp{Time: request.CreatedAt, Valid: true},
			UpdatedAt:       pgtype.Timestamp{Time: request.UpdatedAt, Valid: true},
		}); err != nil {
			return err
		}
		return appendEvents(ctx, q, events)
	})
}

func (s *Store) UpdateRequest(ctx context.Context, request workflow.Request, events []workflow.RequestEvent, expectedRevision int64) error {
	return s.withTx(ctx, func(q *dbgen.Queries) error {
		affected, err := q.UpdateRequest(ctx, dbgen.UpdateRequestParams{
			RequestID:        request.RequestID,
			WorkflowName:     request.WorkflowName,
			WorkflowVersion:  request.WorkflowVersion,
			Status:           string(request.Status),
			RequestContext:   encode(request.Context),
			Blocks:           encode(request.Blocks),
			Executions:       encode(request.ActiveExecutions),
			Incident:         encodeNullable(request.Incident),
			Metadata:         encode(request.Metadata),
			Revision:         request.Revision,
			UpdatedAt:        pgtype.Timestamp{Time: request.UpdatedAt, Valid: true},
			ExpectedRevision: expectedRevision,
		})
		if err != nil {
			return err
		}
		if affected == 0 {
			return workflow.ErrConflict
		}
		return appendEvents(ctx, q, events)
	})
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

func (s *Store) PublishVersion(ctx context.Context, version workflow.WorkflowVersion, watcher workflow.WatcherStatus) error {
	return s.withTx(ctx, func(q *dbgen.Queries) error {
		if err := q.CreateWorkflowVersion(ctx, dbgen.CreateWorkflowVersionParams{
			Version:           version.Version,
			SourceVersion:     version.SourceVersion,
			Revision:          int32(version.Revision),
			Lifecycle:         string(version.Lifecycle),
			Definition:        encode(version.Definition),
			SourceContract:    version.SourceContract,
			Validation:        encode(version.ValidationIssues),
			PublishedAt:       pgtype.Timestamp{Time: version.PublishedAt, Valid: true},
			ContractVersion:   version.ContractVersion,
			ContractUpdatedAt: pgtype.Timestamp{Time: version.LastContractUpdatedAt, Valid: true},
		}); err != nil {
			return err
		}
		return q.UpsertWorkflowRuntime(ctx, dbgen.UpsertWorkflowRuntimeParams{ActiveVersion: version.Version, Watcher: encode(watcher)})
	})
}

func (s *Store) WorkflowVersion(ctx context.Context, versionID string) (workflow.WorkflowVersion, error) {
	return s.getVersion(ctx, versionID)
}

func (s *Store) LatestRevision(ctx context.Context, sourceVersion string) (int, error) {
	revision, err := s.queries.LatestRevision(ctx, sourceVersion)
	return int(revision), err
}

func (s *Store) ActiveVersion(ctx context.Context) (workflow.WorkflowVersion, error) {
	versionID, err := s.queries.ActiveVersionID(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return workflow.WorkflowVersion{}, workflow.ErrNotFound
	}
	if err != nil {
		return workflow.WorkflowVersion{}, err
	}
	return s.getVersion(ctx, versionID)
}

func (s *Store) UpdateWatcher(ctx context.Context, status workflow.WatcherStatus) error {
	return s.withTx(ctx, func(q *dbgen.Queries) error {
		versionID, err := q.ActiveVersionID(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return workflow.ErrNotFound
		}
		if err != nil {
			return err
		}
		return q.UpsertWorkflowRuntime(ctx, dbgen.UpsertWorkflowRuntimeParams{ActiveVersion: versionID, Watcher: encode(status)})
	})
}

func (s *Store) WatcherStatus(ctx context.Context) (workflow.WatcherStatus, error) {
	raw, err := s.queries.WatcherStatus(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return workflow.WatcherStatus{}, workflow.ErrNotFound
	}
	if err != nil {
		return workflow.WatcherStatus{}, err
	}
	var status workflow.WatcherStatus
	if err := json.Unmarshal(raw, &status); err != nil {
		return workflow.WatcherStatus{}, err
	}
	return status, nil
}

func (s *Store) getVersion(ctx context.Context, versionID string) (workflow.WorkflowVersion, error) {
	row, err := s.queries.GetWorkflowVersion(ctx, versionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return workflow.WorkflowVersion{}, workflow.ErrNotFound
	}
	if err != nil {
		return workflow.WorkflowVersion{}, err
	}
	return decodeVersion(row)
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

func decodeRequest(row dbgen.Request) (workflow.Request, error) {
	request := workflow.Request{
		RequestID:       row.RequestID,
		WorkflowName:    row.WorkflowName,
		WorkflowVersion: row.WorkflowVersion,
		Status:          workflow.RequestStatus(row.Status),
		Revision:        row.Revision,
		CreatedAt:       row.CreatedAt.Time,
		UpdatedAt:       row.UpdatedAt.Time,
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

func decodeVersion(row dbgen.WorkflowVersion) (workflow.WorkflowVersion, error) {
	version := workflow.WorkflowVersion{
		Version:               row.Version,
		SourceVersion:         row.SourceVersion,
		Revision:              int(row.Revision),
		Lifecycle:             workflow.WorkflowVersionLifecycle(row.Lifecycle),
		SourceContract:        row.SourceContract,
		PublishedAt:           row.PublishedAt.Time,
		ContractVersion:       row.ContractVersion,
		LastContractUpdatedAt: row.ContractUpdatedAt.Time,
	}
	if err := json.Unmarshal(row.Definition, &version.Definition); err != nil {
		return workflow.WorkflowVersion{}, fmt.Errorf("decode workflow definition: %w", err)
	}
	if err := json.Unmarshal(row.Validation, &version.ValidationIssues); err != nil {
		return workflow.WorkflowVersion{}, fmt.Errorf("decode workflow validation issues: %w", err)
	}
	return version, nil
}

var _ appruntime.Repository = (*Store)(nil)
