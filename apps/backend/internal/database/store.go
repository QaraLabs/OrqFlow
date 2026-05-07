package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	appruntime "github.com/QaraLabs/OrqFlow/apps/backend/internal/runtime"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

type Store struct {
	db     *sql.DB
	driver config.StorageDriver
}

func Open(ctx context.Context, cfg config.Config) (*Store, error) {
	var (
		db  *sql.DB
		err error
	)

	switch cfg.StorageDriver {
	case config.StorageDriverSQLite:
		if err := os.MkdirAll(filepath.Dir(cfg.SQLitePath), 0o755); err != nil {
			return nil, fmt.Errorf("create sqlite directory: %w", err)
		}
		dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", cfg.SQLitePath)
		db, err = sql.Open("sqlite", dsn)
	case config.StorageDriverPostgres:
		db, err = sql.Open("pgx", cfg.DatabaseURL)
	default:
		return nil, fmt.Errorf("unsupported storage driver %q", cfg.StorageDriver)
	}
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		return nil, err
	}
	if cfg.StorageDriver == config.StorageDriverSQLite {
		db.SetMaxOpenConns(1)
	}
	store := &Store{db: db, driver: cfg.StorageDriver}
	if err := store.runMigrations(cfg.ProjectRoot); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) runMigrations(projectRoot string) error {
	migrationsDir := filepath.Join(projectRoot, "apps", "backend", "db", "migrations", string(s.driver))
	if s.driver == config.StorageDriverPostgres {
		if err := goose.SetDialect("postgres"); err != nil {
			return err
		}
	} else {
		if err := goose.SetDialect("sqlite3"); err != nil {
			return err
		}
	}
	return goose.Up(s.db, migrationsDir)
}

func (s *Store) Bootstrap(ctx context.Context, version workflow.WorkflowVersion, watcher workflow.WatcherStatus) error {
	if _, err := s.ActiveVersion(ctx); err == nil {
		return nil
	}
	return s.PublishVersion(ctx, version, watcher)
}

func (s *Store) ListRequests(ctx context.Context, includeCompleted bool) ([]workflow.Request, error) {
	query := fmt.Sprintf(`SELECT request_id, workflow_name, workflow_version, status, %s, %s, %s, %s, %s, revision, created_at, updated_at FROM requests`, s.jsonColumn("context"), s.jsonColumn("blocks"), s.jsonColumn("executions"), s.jsonColumn("incident"), s.jsonColumn("metadata"))
	if !includeCompleted {
		query += ` WHERE status != 'completed'`
	}
	query += ` ORDER BY updated_at DESC`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	requests := make([]workflow.Request, 0)
	for rows.Next() {
		request, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		requests = append(requests, request)
	}
	return requests, rows.Err()
}

func (s *Store) GetRequest(ctx context.Context, requestID string) (workflow.Request, error) {
	row := s.db.QueryRowContext(ctx, s.bind(fmt.Sprintf(`SELECT request_id, workflow_name, workflow_version, status, %s, %s, %s, %s, %s, revision, created_at, updated_at FROM requests WHERE request_id = ?`, s.jsonColumn("context"), s.jsonColumn("blocks"), s.jsonColumn("executions"), s.jsonColumn("incident"), s.jsonColumn("metadata"))), requestID)
	request, err := scanRequest(row)
	if err == sql.ErrNoRows {
		return workflow.Request{}, workflow.ErrNotFound
	}
	return request, err
}

func (s *Store) CreateRequest(ctx context.Context, request workflow.Request, events []workflow.RequestEvent) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		query := fmt.Sprintf(`INSERT INTO requests (request_id, workflow_name, workflow_version, status, context, blocks, executions, incident, metadata, revision, created_at, updated_at) VALUES (?, ?, ?, ?, %s, %s, %s, %s, %s, ?, ?, ?)`, s.jsonParam(), s.jsonParam(), s.jsonParam(), s.jsonParam(), s.jsonParam())
		if _, err := tx.ExecContext(ctx, s.bind(query), request.RequestID, request.WorkflowName, request.WorkflowVersion, request.Status, encode(request.Context), encode(request.Blocks), encode(request.ActiveExecutions), encodeNullable(request.Incident), encode(request.Metadata), request.Revision, request.CreatedAt, request.UpdatedAt); err != nil {
			return err
		}
		return s.appendEventsTx(ctx, tx, events)
	})
}

func (s *Store) UpdateRequest(ctx context.Context, request workflow.Request, events []workflow.RequestEvent, expectedRevision int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		query := fmt.Sprintf(`UPDATE requests SET workflow_name = ?, workflow_version = ?, status = ?, context = %s, blocks = %s, executions = %s, incident = %s, metadata = %s, revision = ?, updated_at = ? WHERE request_id = ? AND revision = ?`, s.jsonParam(), s.jsonParam(), s.jsonParam(), s.jsonParam(), s.jsonParam())
		result, err := tx.ExecContext(ctx, s.bind(query), request.WorkflowName, request.WorkflowVersion, request.Status, encode(request.Context), encode(request.Blocks), encode(request.ActiveExecutions), encodeNullable(request.Incident), encode(request.Metadata), request.Revision, request.UpdatedAt, request.RequestID, expectedRevision)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return workflow.ErrConflict
		}
		return s.appendEventsTx(ctx, tx, events)
	})
}

func (s *Store) appendEventsTx(ctx context.Context, tx *sql.Tx, events []workflow.RequestEvent) error {
	for _, event := range events {
		query := fmt.Sprintf(`INSERT INTO request_events (event_id, request_id, execution_id, type, message, payload, correlation_id, occurred_at) VALUES (?, ?, ?, ?, ?, %s, ?, ?)`, s.jsonParam())
		if _, err := tx.ExecContext(ctx, s.bind(query), event.EventID, event.RequestID, event.ExecutionID, event.Type, event.Message, encode(event.Payload), event.Correlation, event.OccurredAt); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ListEvents(ctx context.Context, requestID string, limit int) ([]workflow.RequestEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, s.bind(fmt.Sprintf(`SELECT event_id, request_id, execution_id, type, message, %s, correlation_id, occurred_at FROM request_events WHERE request_id = ? ORDER BY occurred_at DESC LIMIT ?`, s.jsonColumn("payload"))), requestID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]workflow.RequestEvent, 0)
	for rows.Next() {
		var event workflow.RequestEvent
		var payload string
		if err := rows.Scan(&event.EventID, &event.RequestID, &event.ExecutionID, &event.Type, &event.Message, &payload, &event.Correlation, &event.OccurredAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(payload), &event.Payload)
		items = append(items, event)
	}
	return items, rows.Err()
}

func (s *Store) ListRecentEvents(ctx context.Context, limit int) ([]workflow.RequestEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, s.bind(fmt.Sprintf(`SELECT event_id, request_id, execution_id, type, message, %s, correlation_id, occurred_at FROM request_events ORDER BY occurred_at DESC LIMIT ?`, s.jsonColumn("payload"))), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]workflow.RequestEvent, 0)
	for rows.Next() {
		var event workflow.RequestEvent
		var payload string
		if err := rows.Scan(&event.EventID, &event.RequestID, &event.ExecutionID, &event.Type, &event.Message, &payload, &event.Correlation, &event.OccurredAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(payload), &event.Payload)
		items = append(items, event)
	}
	return items, rows.Err()
}

func (s *Store) PublishVersion(ctx context.Context, version workflow.WorkflowVersion, watcher workflow.WatcherStatus) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		versionQuery := fmt.Sprintf(`INSERT INTO workflow_versions (version, source_version, revision, lifecycle, definition, source_contract, validation, published_at, contract_version, contract_updated_at) VALUES (?, ?, ?, ?, %s, ?, %s, ?, ?, ?)`, s.jsonParam(), s.jsonParam())
		if _, err := tx.ExecContext(ctx, s.bind(versionQuery), version.Version, version.SourceVersion, version.Revision, version.Lifecycle, encode(version.Definition), version.SourceContract, encode(version.ValidationIssues), version.PublishedAt, version.ContractVersion, version.LastContractUpdatedAt); err != nil {
			return err
		}
		runtimeQuery := fmt.Sprintf(`INSERT INTO workflow_runtime (name, active_version, watcher) VALUES ('default', ?, %s) ON CONFLICT (name) DO UPDATE SET active_version = EXCLUDED.active_version, watcher = EXCLUDED.watcher`, s.jsonParam())
		if _, err := tx.ExecContext(ctx, s.bind(runtimeQuery), version.Version, encode(watcher)); err != nil {
			return err
		}
		return nil
	})
}

func (s *Store) WorkflowVersion(ctx context.Context, versionID string) (workflow.WorkflowVersion, error) {
	return s.getVersion(ctx, versionID)
}

func (s *Store) LatestRevision(ctx context.Context, sourceVersion string) (int, error) {
	row := s.db.QueryRowContext(ctx, s.bind(`SELECT COALESCE(MAX(revision), 0) FROM workflow_versions WHERE source_version = ?`), sourceVersion)
	var revision int
	if err := row.Scan(&revision); err != nil {
		return 0, err
	}
	return revision, nil
}

func (s *Store) getVersion(ctx context.Context, versionID string) (workflow.WorkflowVersion, error) {
	row := s.db.QueryRowContext(ctx, s.bind(fmt.Sprintf(`SELECT version, source_version, revision, lifecycle, %s, source_contract, %s, published_at, contract_version, contract_updated_at FROM workflow_versions WHERE version = ?`, s.jsonColumn("definition"), s.jsonColumn("validation"))), versionID)
	version, err := scanVersion(row)
	if err == sql.ErrNoRows {
		return workflow.WorkflowVersion{}, workflow.ErrNotFound
	}
	return version, err
}

func (s *Store) ActiveVersion(ctx context.Context) (workflow.WorkflowVersion, error) {
	var versionID string
	row := s.db.QueryRowContext(ctx, `SELECT active_version FROM workflow_runtime WHERE name = 'default'`)
	if err := row.Scan(&versionID); err != nil {
		if err == sql.ErrNoRows {
			return workflow.WorkflowVersion{}, workflow.ErrNotFound
		}
		return workflow.WorkflowVersion{}, err
	}
	return s.getVersion(ctx, versionID)
}

func (s *Store) UpdateWatcher(ctx context.Context, status workflow.WatcherStatus) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var versionID string
		row := tx.QueryRowContext(ctx, `SELECT active_version FROM workflow_runtime WHERE name = 'default'`)
		if err := row.Scan(&versionID); err != nil {
			if err == sql.ErrNoRows {
				return workflow.ErrNotFound
			}
			return err
		}
		query := fmt.Sprintf(`INSERT INTO workflow_runtime (name, active_version, watcher) VALUES ('default', ?, %s) ON CONFLICT (name) DO UPDATE SET active_version = EXCLUDED.active_version, watcher = EXCLUDED.watcher`, s.jsonParam())
		_, err := tx.ExecContext(ctx, s.bind(query), versionID, encode(status))
		return err
	})
}

func (s *Store) WatcherStatus(ctx context.Context) (workflow.WatcherStatus, error) {
	row := s.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT %s FROM workflow_runtime WHERE name = 'default'`, s.jsonColumn("watcher")))
	var raw string
	if err := row.Scan(&raw); err != nil {
		if err == sql.ErrNoRows {
			return workflow.WatcherStatus{}, workflow.ErrNotFound
		}
		return workflow.WatcherStatus{}, err
	}
	var status workflow.WatcherStatus
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		return workflow.WatcherStatus{}, err
	}
	return status, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanRequest(row scanner) (workflow.Request, error) {
	var request workflow.Request
	var contextJSON, blocksJSON, executionsJSON, incidentJSON, metadataJSON string
	if err := row.Scan(&request.RequestID, &request.WorkflowName, &request.WorkflowVersion, &request.Status, &contextJSON, &blocksJSON, &executionsJSON, &incidentJSON, &metadataJSON, &request.Revision, &request.CreatedAt, &request.UpdatedAt); err != nil {
		return workflow.Request{}, err
	}
	if err := json.Unmarshal([]byte(contextJSON), &request.Context); err != nil {
		return workflow.Request{}, fmt.Errorf("decode request context: %w", err)
	}
	if err := json.Unmarshal([]byte(blocksJSON), &request.Blocks); err != nil {
		return workflow.Request{}, fmt.Errorf("decode request blocks: %w", err)
	}
	if err := json.Unmarshal([]byte(executionsJSON), &request.ActiveExecutions); err != nil {
		return workflow.Request{}, fmt.Errorf("decode request executions: %w", err)
	}
	if err := json.Unmarshal([]byte(incidentJSON), &request.Incident); err != nil {
		return workflow.Request{}, fmt.Errorf("decode request incident: %w", err)
	}
	if err := json.Unmarshal([]byte(metadataJSON), &request.Metadata); err != nil {
		return workflow.Request{}, fmt.Errorf("decode request metadata: %w", err)
	}
	return request, nil
}

func scanVersion(row scanner) (workflow.WorkflowVersion, error) {
	var version workflow.WorkflowVersion
	var definitionJSON, validationJSON string
	if err := row.Scan(&version.Version, &version.SourceVersion, &version.Revision, &version.Lifecycle, &definitionJSON, &version.SourceContract, &validationJSON, &version.PublishedAt, &version.ContractVersion, &version.LastContractUpdatedAt); err != nil {
		return workflow.WorkflowVersion{}, err
	}
	if err := json.Unmarshal([]byte(definitionJSON), &version.Definition); err != nil {
		return workflow.WorkflowVersion{}, fmt.Errorf("decode workflow definition: %w", err)
	}
	if err := json.Unmarshal([]byte(validationJSON), &version.ValidationIssues); err != nil {
		return workflow.WorkflowVersion{}, fmt.Errorf("decode workflow validation issues: %w", err)
	}
	return version, nil
}

var _ appruntime.Repository = (*Store)(nil)
