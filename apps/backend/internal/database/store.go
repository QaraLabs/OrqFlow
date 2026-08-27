// Package database persists OrqFlow runtime state.
package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/database/dbgen"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/operator"
	appruntime "github.com/QaraLabs/OrqFlow/apps/backend/internal/runtime"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool    *pgxpool.Pool
	queries *dbgen.Queries
}

func Open(ctx context.Context, cfg config.RuntimeConfig) (*Store, error) {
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
	raw, err := os.ReadFile(filepath.Join(projectRoot, "apps", "backend", "db", "migrations", "001_init.sql"))
	if err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", "orqflow.schema"); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, string(raw)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) BootstrapEmpty(ctx context.Context, status workflow.RuntimeStatus) error {
	if _, err := s.queries.RuntimeStatus(ctx, workflow.DefaultRuntimeName); err == nil {
		return nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return s.queries.UpsertWorkflowRuntime(ctx, dbgen.UpsertWorkflowRuntimeParams{
		RuntimeName:      workflow.DefaultRuntimeName,
		ActiveSnapshotID: pgtype.Text{},
		ActiveCommitHash: pgtype.Text{},
		Status:           encode(status),
	})
}

func (s *Store) ListRequests(ctx context.Context, includeCompleted bool, limit int) ([]workflow.Request, error) {
	if limit < 0 {
		limit = 2147483647
	} else if limit == 0 || limit > operator.MaxPageSize {
		limit = operator.MaxPageSize
	}
	var (
		rows []dbgen.Request
		err  error
	)
	if includeCompleted {
		rows, err = s.queries.ListRequests(ctx, int32(limit))
	} else {
		rows, err = s.queries.ListActiveRequests(ctx, dbgen.ListActiveRequestsParams{
			TerminalStatuses: requestTerminalStatuses(),
			LimitRows:        int32(limit),
		})
	}
	if err != nil {
		return nil, err
	}
	return decodeRequests(rows)
}

func (s *Store) SearchRequests(ctx context.Context, input operator.SearchInput) (operator.RequestsPage, error) {
	page := operator.Positive(input.Page, operator.DefaultPage)
	pageSize := operator.Positive(input.PageSize, operator.DefaultPageSize)
	if pageSize > operator.MaxPageSize {
		pageSize = operator.MaxPageSize
	}
	params := dbgen.SearchRequestsParams{
		WorkflowCommitHash: strings.TrimSpace(input.WorkflowCommitHash),
		AllFilter:          operator.SearchAll,
		Tab:                strings.TrimSpace(input.Tab),
		ActiveTab:          operator.SearchTabActive,
		IncidentsTab:       operator.SearchTabIncidents,
		HistoryTab:         operator.SearchTabHistory,
		IncidentStatus:     string(workflow.RequestStatusIncidentRestartable),
		TerminalStatuses:   requestTerminalStatuses(),
		RequestSearch:      strings.ToLower(strings.TrimSpace(input.RequestSearch)),
		ExecutionSearch:    strings.ToLower(strings.TrimSpace(input.ExecutionSearch)),
		LimitRows:          int32(pageSize),
		OffsetRows:         int32((page - 1) * pageSize),
	}
	rows, err := s.queries.SearchRequests(ctx, params)
	if err != nil {
		return operator.RequestsPage{}, err
	}
	total, err := s.queries.CountSearchRequests(ctx, dbgen.CountSearchRequestsParams{
		WorkflowCommitHash: params.WorkflowCommitHash,
		AllFilter:          params.AllFilter,
		Tab:                params.Tab,
		ActiveTab:          params.ActiveTab,
		IncidentsTab:       params.IncidentsTab,
		HistoryTab:         params.HistoryTab,
		IncidentStatus:     params.IncidentStatus,
		TerminalStatuses:   params.TerminalStatuses,
		RequestSearch:      params.RequestSearch,
		ExecutionSearch:    params.ExecutionSearch,
	})
	if err != nil {
		return operator.RequestsPage{}, err
	}
	requests, err := decodeRequests(rows)
	if err != nil {
		return operator.RequestsPage{}, err
	}
	return operator.RequestsPage{Items: requests, Total: int(total), Page: page, PageSize: pageSize}, nil
}

func (s *Store) RequestStatusCounts(ctx context.Context) (workflow.RequestStatusCounts, error) {
	row, err := s.queries.RequestStatusCounts(ctx, dbgen.RequestStatusCountsParams{
		ActiveStatus:     string(workflow.RequestStatusActive),
		TerminalStatuses: requestTerminalStatuses(),
		IncidentStatus:   string(workflow.RequestStatusIncidentRestartable),
	})
	if err != nil {
		return workflow.RequestStatusCounts{}, err
	}
	return workflow.RequestStatusCounts{Active: int(row.Active), Completed: int(row.Completed), Incident: int(row.Incident)}, nil
}

func (s *Store) RequestWorkflowCommitSummaries(ctx context.Context) ([]workflow.WorkflowCommitSummary, error) {
	rows, err := s.queries.RequestWorkflowCommitSummaries(ctx, dbgen.RequestWorkflowCommitSummariesParams{
		TerminalStatuses: requestTerminalStatuses(),
		IncidentStatus:   string(workflow.RequestStatusIncidentRestartable),
	})
	if err != nil {
		return nil, err
	}
	summaries := make([]workflow.WorkflowCommitSummary, 0, len(rows))
	for _, row := range rows {
		summaries = append(summaries, workflow.WorkflowCommitSummary{
			CommitHash:        row.WorkflowCommitHash,
			ShortCommitHash:   row.WorkflowShortCommitHash,
			SourceRef:         row.WorkflowSourceRef,
			LatestRequestAt:   row.LatestRequestAt.Time,
			ActiveRequests:    int(row.ActiveRequests),
			CompletedRequests: int(row.CompletedRequests),
			IncidentRequests:  int(row.IncidentRequests),
			TotalRequests:     int(row.TotalRequests),
		})
	}
	return summaries, nil
}

func (s *Store) ListDeployments(ctx context.Context, limit int) ([]workflow.WorkflowDeploymentSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.queries.ListWorkflowDeployments(ctx, int32(limit))
	if err != nil {
		return nil, err
	}
	deployments := make([]workflow.WorkflowDeploymentSummary, len(rows))
	for i, row := range rows {
		deployments[i], err = decodeDeploymentSummary(row)
		if err != nil {
			return nil, err
		}
	}
	return deployments, nil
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

func (s *Store) FindWaitingExecutions(ctx context.Context, requestID, businessKey, topic string) ([]workflow.WorkflowExecution, error) {
	rows, err := s.queries.FindWaitingExecutions(ctx, dbgen.FindWaitingExecutionsParams{
		WaitingStatuses: []string{string(workflow.WorkflowExecutionStatusWaiting), string(workflow.WorkflowExecutionStatusReady)},
		RequestID:       requestID,
		BusinessKey:     businessKey,
		Topic:           pgtype.Text{String: topic, Valid: topic != ""},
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

func (s *Store) CreateRequest(ctx context.Context, request workflow.Request, events []workflow.RequestEvent) error {
	return s.withTx(ctx, func(q *dbgen.Queries) error {
		if err := q.CreateRequest(ctx, dbgen.CreateRequestParams{
			RequestID:               request.RequestID,
			BusinessKey:             request.BusinessKey,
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
			BusinessKey:             request.BusinessKey,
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
		ReadyStatus:    string(workflow.WorkflowExecutionStatusReady),
		LeasedStatus:   string(workflow.WorkflowExecutionStatusLeased),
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
		Topic:          result.Topic,
		Input:          encode(result.Input),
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

func (s *Store) ActivateServiceJobs(ctx context.Context, workerID string, topics []string, limit int, leaseExpiresAt, now time.Time) ([]workflow.ServiceCallResult, error) {
	if limit < 1 {
		limit = 1
	}
	rows, err := s.queries.ActivateServiceJobs(ctx, dbgen.ActivateServiceJobsParams{
		WaitingExecutionStatus: string(workflow.WorkflowExecutionStatusWaiting),
		AvailableStatus:        string(workflow.ServiceCallStatusAvailable),
		LeasedStatus:           string(workflow.ServiceCallStatusLeased),
		WorkerID:               pgtype.Text{String: workerID, Valid: workerID != ""},
		LeaseToken:             pgtype.Text{String: uuid.NewString(), Valid: true},
		LeaseExpiresAt:         pgtype.Timestamptz{Time: leaseExpiresAt, Valid: true},
		Now:                    pgtype.Timestamptz{Time: now, Valid: true},
		Topics:                 topics,
		LimitRows:              int32(limit),
	})
	if err != nil {
		return nil, err
	}
	jobs := make([]workflow.ServiceCallResult, 0, len(rows))
	for _, row := range rows {
		jobs = append(jobs, decodeServiceJob(row.IdempotencyKey, row.RequestID, row.ExecutionID, row.BlockID, row.Topic, row.Input, row.Status, row.Response, row.Error, row.WorkerID, row.LeaseToken, row.LeaseExpiresAt, row.Attempt, row.AvailableAt, row.CreatedAt, row.UpdatedAt))
	}
	return jobs, nil
}

func (s *Store) CompleteServiceJob(ctx context.Context, jobID, leaseToken string, output map[string]any, now time.Time) (workflow.ServiceCallResult, error) {
	row, err := s.queries.CompleteServiceJob(ctx, dbgen.CompleteServiceJobParams{
		IdempotencyKey:  jobID,
		LeaseToken:      pgtype.Text{String: leaseToken, Valid: leaseToken != ""},
		Response:        encode(output),
		Now:             pgtype.Timestamptz{Time: now, Valid: true},
		CompletedStatus: string(workflow.ServiceCallStatusCompleted),
		LeasedStatus:    string(workflow.ServiceCallStatusLeased),
		WaitingStatus:   string(workflow.WorkflowExecutionStatusWaiting),
		ReadyStatus:     string(workflow.WorkflowExecutionStatusReady),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return s.terminalServiceJob(ctx, jobID, leaseToken, workflow.ServiceCallStatusCompleted)
	}
	if err != nil {
		return workflow.ServiceCallResult{}, err
	}
	return decodeServiceJob(row.IdempotencyKey, row.RequestID, row.ExecutionID, row.BlockID, row.Topic, row.Input, row.Status, row.Response, row.Error, row.WorkerID, row.LeaseToken, row.LeaseExpiresAt, row.Attempt, row.AvailableAt, row.CreatedAt, row.UpdatedAt), nil
}

func (s *Store) FailServiceJob(ctx context.Context, jobID, leaseToken, failure string, now time.Time) (workflow.ServiceCallResult, error) {
	row, err := s.queries.FailServiceJob(ctx, dbgen.FailServiceJobParams{
		IdempotencyKey: jobID,
		LeaseToken:     pgtype.Text{String: leaseToken, Valid: leaseToken != ""},
		Error:          pgtype.Text{String: failure, Valid: failure != ""},
		Now:            pgtype.Timestamptz{Time: now, Valid: true},
		FailedStatus:   string(workflow.ServiceCallStatusFailed),
		LeasedStatus:   string(workflow.ServiceCallStatusLeased),
		WaitingStatus:  string(workflow.WorkflowExecutionStatusWaiting),
		ReadyStatus:    string(workflow.WorkflowExecutionStatusReady),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return s.terminalServiceJob(ctx, jobID, leaseToken, workflow.ServiceCallStatusFailed)
	}
	if err != nil {
		return workflow.ServiceCallResult{}, err
	}
	return decodeServiceJob(row.IdempotencyKey, row.RequestID, row.ExecutionID, row.BlockID, row.Topic, row.Input, row.Status, row.Response, row.Error, row.WorkerID, row.LeaseToken, row.LeaseExpiresAt, row.Attempt, row.AvailableAt, row.CreatedAt, row.UpdatedAt), nil
}

func (s *Store) terminalServiceJob(ctx context.Context, jobID, leaseToken string, status workflow.ServiceCallStatus) (workflow.ServiceCallResult, error) {
	row, err := s.queries.GetServiceJob(ctx, jobID)
	if err != nil {
		return workflow.ServiceCallResult{}, workflow.ErrConflict
	}
	job := decodeDBServiceJob(row)
	if job.Status != status || job.LeaseToken != leaseToken {
		return workflow.ServiceCallResult{}, workflow.ErrConflict
	}
	return job, nil
}

func (s *Store) ExtendServiceJob(ctx context.Context, jobID, leaseToken string, leaseExpiresAt, now time.Time) (workflow.ServiceCallResult, error) {
	row, err := s.queries.ExtendServiceJob(ctx, dbgen.ExtendServiceJobParams{IdempotencyKey: jobID, LeaseToken: pgtype.Text{String: leaseToken, Valid: leaseToken != ""}, LeaseExpiresAt: pgtype.Timestamptz{Time: leaseExpiresAt, Valid: true}, Now: pgtype.Timestamptz{Time: now, Valid: true}, LeasedStatus: string(workflow.ServiceCallStatusLeased)})
	if errors.Is(err, pgx.ErrNoRows) {
		return workflow.ServiceCallResult{}, workflow.ErrConflict
	}
	if err != nil {
		return workflow.ServiceCallResult{}, err
	}
	return decodeDBServiceJob(row), nil
}

func (s *Store) ReleaseServiceJob(ctx context.Context, jobID, leaseToken string, now time.Time) (workflow.ServiceCallResult, error) {
	row, err := s.queries.ReleaseServiceJob(ctx, dbgen.ReleaseServiceJobParams{IdempotencyKey: jobID, LeaseToken: pgtype.Text{String: leaseToken, Valid: leaseToken != ""}, Now: pgtype.Timestamptz{Time: now, Valid: true}, AvailableStatus: string(workflow.ServiceCallStatusAvailable), LeasedStatus: string(workflow.ServiceCallStatusLeased)})
	if errors.Is(err, pgx.ErrNoRows) {
		return workflow.ServiceCallResult{}, workflow.ErrConflict
	}
	if err != nil {
		return workflow.ServiceCallResult{}, err
	}
	return decodeDBServiceJob(row), nil
}

func (s *Store) RetryServiceJob(ctx context.Context, jobID string, availableAt, now time.Time) error {
	return s.queries.RetryServiceJob(ctx, dbgen.RetryServiceJobParams{IdempotencyKey: jobID, AvailableAt: pgtype.Timestamptz{Time: availableAt, Valid: true}, Now: pgtype.Timestamptz{Time: now, Valid: true}, AvailableStatus: string(workflow.ServiceCallStatusAvailable), FailedStatus: string(workflow.ServiceCallStatusFailed)})
}

func (s *Store) ListServiceJobs(ctx context.Context, limit int) ([]workflow.ServiceCallResult, error) {
	if limit < 1 {
		limit = 100
	}
	rows, err := s.queries.ListServiceJobs(ctx, int32(limit))
	if err != nil {
		return nil, err
	}
	jobs := make([]workflow.ServiceCallResult, 0, len(rows))
	for _, row := range rows {
		jobs = append(jobs, decodeDBServiceJob(row))
	}
	return jobs, nil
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
		if err := ensureWorkflowSnapshot(ctx, q, snapshot); err != nil {
			return err
		}
		return q.UpsertWorkflowRuntime(ctx, dbgen.UpsertWorkflowRuntimeParams{
			RuntimeName:      workflow.DefaultRuntimeName,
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
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", "orqflow.deploy."+workflow.DefaultRuntimeName); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	if err := ensureWorkflowSnapshot(ctx, q, snapshot); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	if err := q.UpsertWorkflowRuntime(ctx, dbgen.UpsertWorkflowRuntimeParams{
		RuntimeName:      workflow.DefaultRuntimeName,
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
	snapshotID, err := s.queries.ActiveSnapshotID(ctx, workflow.DefaultRuntimeName)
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
		snapshotID, err := q.ActiveSnapshotID(ctx, workflow.DefaultRuntimeName)
		if errors.Is(err, pgx.ErrNoRows) {
			return workflow.ErrNoActiveWorkflow
		}
		if err != nil {
			return err
		}
		return q.UpsertWorkflowRuntime(ctx, dbgen.UpsertWorkflowRuntimeParams{
			RuntimeName:      workflow.DefaultRuntimeName,
			ActiveSnapshotID: snapshotID,
			ActiveCommitHash: pgtype.Text{String: status.CommitHash, Valid: status.CommitHash != ""},
			Status:           encode(status),
		})
	})
}

func (s *Store) RuntimeStatus(ctx context.Context) (workflow.RuntimeStatus, error) {
	raw, err := s.queries.RuntimeStatus(ctx, workflow.DefaultRuntimeName)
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

func ensureWorkflowSnapshot(ctx context.Context, q *dbgen.Queries, snapshot workflow.WorkflowSnapshot) error {
	_, err := q.CreateWorkflowSnapshot(ctx, workflowSnapshotParams(snapshot))
	return err
}

func workflowSnapshotParams(snapshot workflow.WorkflowSnapshot) dbgen.CreateWorkflowSnapshotParams {
	return dbgen.CreateWorkflowSnapshotParams{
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
	}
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
			LiveStatuses: []string{
				string(workflow.WorkflowExecutionStatusReady),
				string(workflow.WorkflowExecutionStatusLeased),
				string(workflow.WorkflowExecutionStatusWaiting),
			},
		}); err != nil {
			return err
		}
		if err := q.CancelRequestServiceJobs(ctx, dbgen.CancelRequestServiceJobsParams{
			RequestID:       request.RequestID,
			UpdatedAt:       pgtype.Timestamptz{Time: now, Valid: true},
			CancelledStatus: string(workflow.ServiceCallStatusCancelled),
			LiveStatuses: []string{
				string(workflow.ServiceCallStatusAvailable),
				string(workflow.ServiceCallStatusLeased),
			},
		}); err != nil {
			return err
		}
	}
	activeExecutionIDs := make([]string, 0, len(request.ActiveExecutions))
	for _, execution := range request.ActiveExecutions {
		activeExecutionIDs = append(activeExecutionIDs, execution.ExecutionID)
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
			ClearLeaseStatuses: []string{
				string(workflow.WorkflowExecutionStatusReady),
				string(workflow.WorkflowExecutionStatusWaiting),
				string(workflow.WorkflowExecutionStatusCompleted),
				string(workflow.WorkflowExecutionStatusCancelled),
				string(workflow.WorkflowExecutionStatusIncident),
			},
		}); err != nil {
			return err
		}
	}
	if err := q.CancelMissingRequestWorkflowExecutions(ctx, dbgen.CancelMissingRequestWorkflowExecutionsParams{
		RequestID:          request.RequestID,
		CancelledStatus:    string(workflow.WorkflowExecutionStatusCancelled),
		UpdatedAt:          pgtype.Timestamptz{Time: now, Valid: true},
		LiveStatuses:       []string{string(workflow.WorkflowExecutionStatusReady), string(workflow.WorkflowExecutionStatusLeased), string(workflow.WorkflowExecutionStatusWaiting)},
		ActiveExecutionIds: activeExecutionIDs,
	}); err != nil {
		return err
	}
	return q.CancelServiceJobsForCancelledExecutions(ctx, dbgen.CancelServiceJobsForCancelledExecutionsParams{
		RequestID:                request.RequestID,
		CancelledExecutionStatus: string(workflow.WorkflowExecutionStatusCancelled),
		CancelledStatus:          string(workflow.ServiceCallStatusCancelled),
		UpdatedAt:                pgtype.Timestamptz{Time: now, Valid: true},
		LiveStatuses:             []string{string(workflow.ServiceCallStatusAvailable), string(workflow.ServiceCallStatusLeased)},
	})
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

func requestTerminalStatuses() []string {
	return []string{
		string(workflow.RequestStatusCompleted),
		string(workflow.RequestStatusFailed),
		string(workflow.RequestStatusCancelled),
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

func decodeRequests(rows []dbgen.Request) ([]workflow.Request, error) {
	requests := make([]workflow.Request, len(rows))
	for i, row := range rows {
		request, err := decodeRequest(row)
		if err != nil {
			return nil, err
		}
		requests[i] = request
	}
	return requests, nil
}

func decodeRequest(row dbgen.Request) (workflow.Request, error) {
	request := workflow.Request{
		RequestID:               row.RequestID,
		BusinessKey:             row.BusinessKey,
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
	commitHash := row.SnapshotCommitHash
	if commitHash == "" {
		commitHash = row.CommitHash
	}
	if commitHash == "" {
		commitHash = source.CommitHash
	}
	shortCommitHash := source.ShortCommitHash
	if shortCommitHash == "" {
		shortCommitHash = workflow.ShortCommit(commitHash)
	}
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
	path := source.Path
	if path == "" {
		path = workflowPath
	}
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
	var input map[string]any
	_ = json.Unmarshal(row.Response, &response)
	_ = json.Unmarshal(row.Input, &input)
	return workflow.ServiceCallResult{
		IdempotencyKey: row.IdempotencyKey,
		RequestID:      row.RequestID,
		ExecutionID:    row.ExecutionID,
		BlockID:        row.BlockID,
		Topic:          row.Topic,
		Input:          input,
		Status:         workflow.ServiceCallStatus(row.Status),
		Response:       response,
		Error:          row.Error.String,
		CreatedAt:      row.CreatedAt.Time,
		UpdatedAt:      row.UpdatedAt.Time,
	}
}

func decodeDBServiceJob(row dbgen.ServiceCallResult) workflow.ServiceCallResult {
	return decodeServiceJob(row.IdempotencyKey, row.RequestID, row.ExecutionID, row.BlockID, row.Topic, row.Input, row.Status, row.Response, row.Error, row.WorkerID, row.LeaseToken, row.LeaseExpiresAt, row.Attempt, row.AvailableAt, row.CreatedAt, row.UpdatedAt)
}

func decodeServiceJob(jobID, requestID, executionID, blockID, topic string, input []byte, status string, response []byte, failure, workerID, leaseToken pgtype.Text, leaseExpiresAt pgtype.Timestamptz, attempt int32, availableAt, createdAt, updatedAt pgtype.Timestamptz) workflow.ServiceCallResult {
	job := workflow.ServiceCallResult{IdempotencyKey: jobID, RequestID: requestID, ExecutionID: executionID, BlockID: blockID, Topic: topic, Status: workflow.ServiceCallStatus(status), Error: failure.String, WorkerID: workerID.String, LeaseToken: leaseToken.String, LeaseExpiresAt: timestamptzPtr(leaseExpiresAt), Attempt: int(attempt), AvailableAt: availableAt.Time, CreatedAt: createdAt.Time, UpdatedAt: updatedAt.Time}
	_ = json.Unmarshal(input, &job.Input)
	_ = json.Unmarshal(response, &job.Response)
	return job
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
