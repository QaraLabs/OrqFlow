package runtime

import (
	"context"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/operator"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

type Repository interface {
	ListRequests(ctx context.Context, includeCompleted bool, limit int) ([]Request, error)
	SearchRequests(ctx context.Context, input operator.SearchInput) (operator.RequestsPage, error)
	RequestStatusCounts(ctx context.Context) (RequestStatusCounts, error)
	TaskRequestIDs(ctx context.Context, workflowID string, offset, limit int) ([]string, int, error)
	RequestWorkflowCommitSummaries(ctx context.Context) ([]WorkflowCommitSummary, error)
	ListDeployments(ctx context.Context, limit int) ([]WorkflowDeploymentSummary, error)
	GetRequest(ctx context.Context, requestID string) (Request, error)
	RequestByIdempotencyKey(ctx context.Context, workflowID, idempotencyKey string) (Request, error)
	FindWaitingExecutions(ctx context.Context, requestID, businessKey, topic string) ([]WorkflowExecution, error)
	CreateRequest(ctx context.Context, request Request, events []RequestEvent) error
	UpdateRequest(ctx context.Context, request Request, events []RequestEvent, expectedRevision int64) error
	CommitRequestTransition(ctx context.Context, request Request, events []RequestEvent, expectedRevision int64, jobWrites []ServiceJobWrite) error
	StoreInboxMessage(ctx context.Context, message InboxMessage) (InboxMessage, bool, error)
	InboxMessage(ctx context.Context, messageID string) (InboxMessage, error)
	PendingInboxMessage(ctx context.Context, workflowID, requestID, businessKey, topic string, now time.Time) (InboxMessage, error)
	ClaimReadyExecutions(ctx context.Context, owner string, limit int, leaseExpiresAt time.Time, now time.Time) ([]WorkflowExecution, error)
	ReserveServiceCall(ctx context.Context, result ServiceCallResult) (ServiceCallResult, bool, error)
	ServiceCall(ctx context.Context, jobID string) (ServiceCallResult, error)
	CompleteServiceCall(ctx context.Context, result ServiceCallResult) error
	ActivateServiceJobs(ctx context.Context, workerID string, topics []string, limit int, leaseExpiresAt, now time.Time) ([]ServiceCallResult, error)
	RefreshServiceJobInput(ctx context.Context, jobID, leaseToken string, input map[string]any, now time.Time) error
	CompleteServiceJob(ctx context.Context, jobID, leaseToken string, output map[string]any, now time.Time) (ServiceCallResult, error)
	FailServiceJob(ctx context.Context, jobID, leaseToken, failure, errorCode string, now time.Time) (ServiceCallResult, error)
	ExtendServiceJob(ctx context.Context, jobID, leaseToken string, leaseExpiresAt, now time.Time) (ServiceCallResult, error)
	ReleaseServiceJob(ctx context.Context, jobID, leaseToken string, now time.Time) (ServiceCallResult, error)
	RetryServiceJob(ctx context.Context, jobID string, availableAt, now time.Time) error
	ResetServiceJob(ctx context.Context, jobID string, now time.Time) error
	ListServiceJobs(ctx context.Context, limit int) ([]ServiceCallResult, error)
	ListEvents(ctx context.Context, requestID string, limit int) ([]RequestEvent, error)
	ListEventsPage(ctx context.Context, requestID string, offset, limit int) ([]RequestEvent, int, error)
	ListRecentEvents(ctx context.Context, limit int) ([]RequestEvent, error)
	PublishSnapshot(ctx context.Context, snapshot WorkflowSnapshot) error
	PublishDeployment(ctx context.Context, snapshot WorkflowSnapshot, deployment WorkflowDeployment) error
	ListActiveWorkflows(ctx context.Context) ([]WorkflowSnapshot, error)
	ActiveWorkflow(ctx context.Context, workflowID string) (WorkflowSnapshot, error)
	WorkflowSnapshot(ctx context.Context, snapshotID string) (WorkflowSnapshot, error)
	ListWorkflowSnapshots(ctx context.Context, workflowID string) ([]WorkflowSnapshot, error)
	WorkflowOverview(ctx context.Context, workflowID, snapshotID string) (workflow.WorkflowOverview, error)
	WorkflowSnapshotByCommitHash(ctx context.Context, commitHash string) (WorkflowSnapshot, error)
	LatestWorkflowSnapshotRevision(ctx context.Context, workflowID string) (int, error)
}

// ServiceJobWrite is a service-job mutation staged with a request transition.
// Keeping it in the same transaction as the request revision prevents a losing
// writer from leaving behind a reservation, retry, or restart side effect.
type ServiceJobWrite struct {
	Kind        ServiceJobWriteKind
	Result      ServiceCallResult
	AvailableAt time.Time
	Now         time.Time
	MessageID   string
	ExecutionID string
}

type ServiceJobWriteKind string

const (
	ServiceJobReserve      ServiceJobWriteKind = "reserve"
	ServiceJobRetry        ServiceJobWriteKind = "retry"
	ServiceJobReset        ServiceJobWriteKind = "reset"
	ServiceJobConsumeInbox ServiceJobWriteKind = "consume_inbox"
)

type InboxMessage struct {
	WorkflowID          string
	MessageID           string
	RequestID           string
	BusinessKey         string
	Topic               string
	Payload             map[string]any
	ReceivedAt          time.Time
	ExpiresAt           time.Time
	ConsumedAt          *time.Time
	ConsumedRequestID   string
	ConsumedExecutionID string
}

type MessageReceipt struct {
	MessageID  string           `json:"messageId"`
	Status     string           `json:"status"`
	ExpiresAt  time.Time        `json:"expiresAt"`
	ConsumedBy *MessageConsumer `json:"consumedBy,omitempty"`
}

type MessageConsumer struct {
	RequestID   string `json:"requestId"`
	ExecutionID string `json:"executionId"`
}

type MigrationInput struct {
	TargetSnapshotID string            `json:"targetSnapshotId"`
	Mapping          map[string]string `json:"mapping"`
	ExpectedRevision int64             `json:"expectedRevision"`
}

type MigrationPreview struct {
	SourceSnapshotID string           `json:"sourceSnapshotId"`
	TargetSnapshotID string           `json:"targetSnapshotId"`
	ExpectedRevision int64            `json:"expectedRevision"`
	CanMigrate       bool             `json:"canMigrate"`
	Issues           []orqgraph.Issue `json:"issues"`
	Diff             orqgraph.Diff    `json:"diff"`
}

type PublishMessageInput struct {
	WorkflowID  string
	RequestID   string
	BusinessKey string
	MessageID   string
	Topic       string
	Payload     map[string]any
	TTL         time.Duration
}
