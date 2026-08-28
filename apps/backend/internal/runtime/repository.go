package runtime

import (
	"context"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/operator"
)

type Repository interface {
	ListRequests(ctx context.Context, includeCompleted bool, limit int) ([]Request, error)
	SearchRequests(ctx context.Context, input operator.SearchInput) (operator.RequestsPage, error)
	RequestStatusCounts(ctx context.Context) (RequestStatusCounts, error)
	RequestWorkflowCommitSummaries(ctx context.Context) ([]WorkflowCommitSummary, error)
	ListDeployments(ctx context.Context, limit int) ([]WorkflowDeploymentSummary, error)
	GetRequest(ctx context.Context, requestID string) (Request, error)
	RequestByIdempotencyKey(ctx context.Context, workflowID, idempotencyKey string) (Request, error)
	FindWaitingExecutions(ctx context.Context, requestID, businessKey, topic string) ([]WorkflowExecution, error)
	CreateRequest(ctx context.Context, request Request, events []RequestEvent) error
	UpdateRequest(ctx context.Context, request Request, events []RequestEvent, expectedRevision int64) error
	ClaimReadyExecutions(ctx context.Context, owner string, limit int, leaseExpiresAt time.Time, now time.Time) ([]WorkflowExecution, error)
	ReserveServiceCall(ctx context.Context, result ServiceCallResult) (ServiceCallResult, bool, error)
	CompleteServiceCall(ctx context.Context, result ServiceCallResult) error
	ActivateServiceJobs(ctx context.Context, workerID string, topics []string, limit int, leaseExpiresAt, now time.Time) ([]ServiceCallResult, error)
	CompleteServiceJob(ctx context.Context, jobID, leaseToken string, output map[string]any, now time.Time) (ServiceCallResult, error)
	FailServiceJob(ctx context.Context, jobID, leaseToken, failure string, now time.Time) (ServiceCallResult, error)
	ExtendServiceJob(ctx context.Context, jobID, leaseToken string, leaseExpiresAt, now time.Time) (ServiceCallResult, error)
	ReleaseServiceJob(ctx context.Context, jobID, leaseToken string, now time.Time) (ServiceCallResult, error)
	RetryServiceJob(ctx context.Context, jobID string, availableAt, now time.Time) error
	ResetServiceJob(ctx context.Context, jobID string, now time.Time) error
	ListServiceJobs(ctx context.Context, limit int) ([]ServiceCallResult, error)
	ListEvents(ctx context.Context, requestID string, limit int) ([]RequestEvent, error)
	ListRecentEvents(ctx context.Context, limit int) ([]RequestEvent, error)
	PublishSnapshot(ctx context.Context, snapshot WorkflowSnapshot) error
	PublishDeployment(ctx context.Context, snapshot WorkflowSnapshot, deployment WorkflowDeployment) error
	ListActiveWorkflows(ctx context.Context) ([]WorkflowSnapshot, error)
	ActiveWorkflow(ctx context.Context, workflowID string) (WorkflowSnapshot, error)
	WorkflowSnapshot(ctx context.Context, snapshotID string) (WorkflowSnapshot, error)
	WorkflowSnapshotByCommitHash(ctx context.Context, commitHash string) (WorkflowSnapshot, error)
	LatestSnapshotRevision(ctx context.Context, sourceGraphHash string) (int, error)
}
