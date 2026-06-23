package runtime

import (
	"context"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/operator"
)

type Repository interface {
	BootstrapEmpty(ctx context.Context, status RuntimeStatus) error
	ListRequests(ctx context.Context, includeCompleted bool, limit int) ([]Request, error)
	SearchRequests(ctx context.Context, input operator.SearchInput) (operator.RequestsPage, error)
	RequestStatusCounts(ctx context.Context) (RequestStatusCounts, error)
	RequestWorkflowCommitSummaries(ctx context.Context) ([]WorkflowCommitSummary, error)
	ListDeployments(ctx context.Context, limit int) ([]WorkflowDeploymentSummary, error)
	GetRequest(ctx context.Context, requestID string) (Request, error)
	CreateRequest(ctx context.Context, request Request, events []RequestEvent) error
	UpdateRequest(ctx context.Context, request Request, events []RequestEvent, expectedRevision int64) error
	ClaimReadyExecutions(ctx context.Context, owner string, limit int, leaseExpiresAt time.Time, now time.Time) ([]WorkflowExecution, error)
	ReserveServiceCall(ctx context.Context, result ServiceCallResult) (ServiceCallResult, bool, error)
	CompleteServiceCall(ctx context.Context, result ServiceCallResult) error
	RuntimeQueue(ctx context.Context) (RuntimeQueueSummary, error)
	RuntimeWorkers(ctx context.Context) ([]RuntimeWorkerSummary, error)
	ListEvents(ctx context.Context, requestID string, limit int) ([]RequestEvent, error)
	ListRecentEvents(ctx context.Context, limit int) ([]RequestEvent, error)
	PublishSnapshot(ctx context.Context, snapshot WorkflowSnapshot, status RuntimeStatus) error
	PublishDeployment(ctx context.Context, snapshot WorkflowSnapshot, status RuntimeStatus, deployment WorkflowDeployment) error
	ActiveSnapshot(ctx context.Context) (WorkflowSnapshot, error)
	WorkflowSnapshot(ctx context.Context, snapshotID string) (WorkflowSnapshot, error)
	WorkflowSnapshotByCommitHash(ctx context.Context, commitHash string) (WorkflowSnapshot, error)
	LatestSnapshotRevision(ctx context.Context, sourceGraphHash string) (int, error)
	UpdateRuntimeStatus(ctx context.Context, status RuntimeStatus) error
	RuntimeStatus(ctx context.Context) (RuntimeStatus, error)
}
