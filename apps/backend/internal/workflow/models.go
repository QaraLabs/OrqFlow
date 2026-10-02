package workflow

import "time"

type RequestStatus string

const (
	RequestStatusActive              RequestStatus = "active"
	RequestStatusCompleted           RequestStatus = "completed"
	RequestStatusCancelled           RequestStatus = "cancelled"
	RequestStatusFailed              RequestStatus = "failed"
	RequestStatusIncidentRestartable RequestStatus = "incident_restartable"
)

type BlockRuntimeStatus string

const (
	BlockRuntimeStatusActive    BlockRuntimeStatus = "active"
	BlockRuntimeStatusWaiting   BlockRuntimeStatus = "waiting"
	BlockRuntimeStatusCompleted BlockRuntimeStatus = "completed"
	BlockRuntimeStatusCancelled BlockRuntimeStatus = "cancelled"
)

type WorkflowSnapshotLifecycle string

const (
	WorkflowSnapshotLifecycleActive WorkflowSnapshotLifecycle = "active"
)

type WorkflowDeploymentStatus string

const (
	WorkflowDeploymentStatusActive    WorkflowDeploymentStatus = "active"
	WorkflowDeploymentStatusUnchanged WorkflowDeploymentStatus = "unchanged"
)

type ExecutionStatus string

const (
	ExecutionStatusActive    ExecutionStatus = "active"
	ExecutionStatusWaiting   ExecutionStatus = "waiting"
	ExecutionStatusCompleted ExecutionStatus = "completed"
	ExecutionStatusIncident  ExecutionStatus = "incident"
	ExecutionStatusCancelled ExecutionStatus = "cancelled"
	ExecutionStatusKilled    ExecutionStatus = "killed"
)

type WorkflowExecutionStatus string

const (
	WorkflowExecutionStatusReady     WorkflowExecutionStatus = "ready"
	WorkflowExecutionStatusLeased    WorkflowExecutionStatus = "leased"
	WorkflowExecutionStatusWaiting   WorkflowExecutionStatus = "waiting"
	WorkflowExecutionStatusCompleted WorkflowExecutionStatus = "completed"
	WorkflowExecutionStatusCancelled WorkflowExecutionStatus = "cancelled"
	WorkflowExecutionStatusIncident  WorkflowExecutionStatus = "incident"
)

type WorkflowExecution struct {
	ExecutionID        string                  `json:"executionId"`
	RequestID          string                  `json:"requestId"`
	WorkflowSnapshotID string                  `json:"workflowSnapshotId"`
	BlockID            string                  `json:"blockId"`
	Status             WorkflowExecutionStatus `json:"status"`
	RunAt              time.Time               `json:"runAt"`
	WaitingTopic       string                  `json:"waitingTopic,omitempty"`
	LeaseOwner         string                  `json:"leaseOwner,omitempty"`
	LeaseExpiresAt     *time.Time              `json:"leaseExpiresAt,omitempty"`
	Attempt            int                     `json:"attempt"`
	IdempotencyKey     string                  `json:"idempotencyKey"`
	CreatedAt          time.Time               `json:"createdAt"`
	UpdatedAt          time.Time               `json:"updatedAt"`
}

type ServiceCallStatus string

const (
	ServiceCallStatusAvailable ServiceCallStatus = "available"
	ServiceCallStatusLeased    ServiceCallStatus = "leased"
	ServiceCallStatusCompleted ServiceCallStatus = "completed"
	ServiceCallStatusFailed    ServiceCallStatus = "failed"
	ServiceCallStatusCancelled ServiceCallStatus = "cancelled"
	ServiceCallStatusInFlight                    = ServiceCallStatusAvailable
)

type ServiceCallResult struct {
	IdempotencyKey string            `json:"idempotencyKey"`
	RequestID      string            `json:"requestId"`
	ExecutionID    string            `json:"executionId"`
	BlockID        string            `json:"blockId"`
	Topic          string            `json:"topic"`
	Input          map[string]any    `json:"input"`
	Status         ServiceCallStatus `json:"status"`
	Response       map[string]any    `json:"response,omitempty"`
	Error          string            `json:"error,omitempty"`
	ErrorCode      string            `json:"errorCode,omitempty"`
	WorkerID       string            `json:"workerId,omitempty"`
	LeaseToken     string            `json:"leaseToken,omitempty"`
	LeaseExpiresAt *time.Time        `json:"leaseExpiresAt,omitempty"`
	Attempt        int               `json:"attempt"`
	AvailableAt    time.Time         `json:"availableAt"`
	CreatedAt      time.Time         `json:"createdAt"`
	UpdatedAt      time.Time         `json:"updatedAt"`
}

type ActivateJobsInput struct {
	WorkerID       string        `json:"workerId"`
	Topics         []string      `json:"topics"`
	MaxJobs        int           `json:"maxJobs"`
	LeaseDuration  time.Duration `json:"-"`
	RequestTimeout time.Duration `json:"-"`
}

type CompleteJobInput struct {
	LeaseToken string         `json:"leaseToken"`
	Output     map[string]any `json:"output"`
}

type FailJobInput struct {
	LeaseToken string `json:"leaseToken"`
	ErrorCode  string `json:"errorCode,omitempty"`
	Error      string `json:"error"`
}

type LeaseJobInput struct {
	LeaseToken    string        `json:"leaseToken"`
	LeaseDuration time.Duration `json:"-"`
}

type UpdateVariablesInput struct {
	ExpectedRevision int64          `json:"expectedRevision"`
	Set              map[string]any `json:"set,omitempty"`
	Delete           []string       `json:"delete,omitempty"`
}

type RequestStatusCounts struct {
	Active    int
	Completed int
	Incident  int
}

type Request struct {
	RequestID               string                `json:"requestId"`
	BusinessKey             string                `json:"businessKey,omitempty"`
	IdempotencyKey          string                `json:"idempotencyKey,omitempty"`
	WorkflowID              string                `json:"workflowId"`
	WorkflowName            string                `json:"workflowName"`
	WorkflowSnapshotID      string                `json:"workflowSnapshotId,omitempty"`
	WorkflowCommitHash      string                `json:"workflowCommitHash"`
	WorkflowShortCommitHash string                `json:"workflowShortCommitHash"`
	WorkflowSourceRef       string                `json:"workflowSourceRef,omitempty"`
	Status                  RequestStatus         `json:"status"`
	Context                 map[string]any        `json:"context"`
	Blocks                  map[string]BlockState `json:"blocks"`
	ActiveExecutions        []ExecutionState      `json:"activeExecutions"`
	Revision                int64                 `json:"revision"`
	CreatedAt               time.Time             `json:"createdAt"`
	UpdatedAt               time.Time             `json:"updatedAt"`
	Incident                *Incident             `json:"incident,omitempty"`
	Metadata                map[string]string     `json:"metadata,omitempty"`
	Events                  []RequestEvent        `json:"events,omitempty"`
}

type ExecutionState struct {
	ExecutionID        string          `json:"executionId"`
	ParentExecutionID  string          `json:"parentExecutionId,omitempty"`
	BlockID            string          `json:"blockId"`
	Status             ExecutionStatus `json:"status"`
	WaitingTopic       string          `json:"waitingTopic,omitempty"`
	WakeUpAt           *time.Time      `json:"wakeUpAt,omitempty"`
	TaskID             string          `json:"taskId,omitempty"`
	TaskTopic          string          `json:"taskTopic,omitempty"`
	Assignee           string          `json:"assignee,omitempty"`
	HumanTask          *HumanTaskState `json:"humanTask,omitempty"`
	ArrivalID          string          `json:"arrivalId,omitempty"`
	DelayedTarget      string          `json:"delayedTarget,omitempty"`
	DelayedEdgeID      string          `json:"delayedEdgeId,omitempty"`
	RaceGroupID        string          `json:"raceGroupId,omitempty"`
	RaceTarget         string          `json:"raceTarget,omitempty"`
	RaceEdgeID         string          `json:"raceEdgeId,omitempty"`
	ScopeID            string          `json:"scopeId,omitempty"`
	ScopeInterruptID   string          `json:"scopeInterruptId,omitempty"`
	ScopeExecutionID   string          `json:"scopeExecutionId,omitempty"`
	ThrowKind          string          `json:"throwKind,omitempty"`
	ThrowCode          string          `json:"throwCode,omitempty"`
	ActivationSequence int             `json:"activationSequence,omitempty"`
	LocalVariables     map[string]any  `json:"localVariables,omitempty"`
	ActivityVariables  map[string]any  `json:"activityVariables,omitempty"`
	Attempts           int             `json:"attempts,omitempty"`
	UpdatedAt          time.Time       `json:"updatedAt"`
	StartedAt          time.Time       `json:"startedAt"`
}

// HumanTaskState captures metadata evaluated once when the task is created.
// Assignment is stored separately on ExecutionState so an explicit unassignment
// remains empty instead of reverting to the definition's initial assignee.
type HumanTaskState struct {
	CandidateUsers  []string   `json:"candidateUsers,omitempty"`
	CandidateGroups []string   `json:"candidateGroups,omitempty"`
	FormKey         string     `json:"formKey,omitempty"`
	DueAt           *time.Time `json:"dueAt,omitempty"`
	FollowUpAt      *time.Time `json:"followUpAt,omitempty"`
}

type BlockState struct {
	BlockID      string             `json:"blockId"`
	Status       BlockRuntimeStatus `json:"status"`
	ExecutionID  string             `json:"executionId,omitempty"`
	ActivatedAt  *time.Time         `json:"activatedAt,omitempty"`
	CompletedAt  *time.Time         `json:"completedAt,omitempty"`
	WakeUpAt     *time.Time         `json:"wakeUpAt,omitempty"`
	LastError    string             `json:"lastError,omitempty"`
	WaitingTopic string             `json:"waitingTopic,omitempty"`
	TaskID       string             `json:"taskId,omitempty"`
	TaskTopic    string             `json:"taskTopic,omitempty"`
}

type Incident struct {
	ExecutionID string    `json:"executionId"`
	BlockID     string    `json:"blockId"`
	Reason      string    `json:"reason"`
	CreatedAt   time.Time `json:"createdAt"`
}

type RequestEvent struct {
	EventID     string         `json:"eventId"`
	RequestID   string         `json:"requestId"`
	ExecutionID string         `json:"executionId,omitempty"`
	Type        string         `json:"type"`
	Message     string         `json:"message"`
	Payload     map[string]any `json:"payload,omitempty"`
	Correlation string         `json:"correlationId,omitempty"`
	OccurredAt  time.Time      `json:"occurredAt"`
}

type RequestEventPage struct {
	Items    []RequestEvent `json:"items"`
	Total    int            `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"pageSize"`
}

type WorkflowOverview struct {
	Counts    WorkflowOverviewCounts  `json:"counts"`
	Activity  []WorkflowActivityCount `json:"activity"`
	Snapshots []WorkflowSnapshotCount `json:"snapshots"`
}

type WorkflowOverviewCounts struct {
	Active    int `json:"active"`
	Incidents int `json:"incidents"`
	History   int `json:"history"`
}
type WorkflowActivityCount struct {
	BlockID   string `json:"blockId"`
	Active    int    `json:"active"`
	Waiting   int    `json:"waiting"`
	Incidents int    `json:"incidents"`
}
type WorkflowSnapshotCount struct {
	SnapshotID string `json:"snapshotId"`
	Count      int    `json:"count"`
}

type OperatorAction struct {
	Action           string `json:"action"`
	ExpectedRevision int64  `json:"expectedRevision"`
	ExecutionID      string `json:"executionId,omitempty"`
	BlockID          string `json:"blockId,omitempty"`
	CorrelationID    string `json:"correlationId,omitempty"`
}

type TaskCompletionInput struct {
	RequestID        string         `json:"requestId,omitempty"`
	TaskID           string         `json:"taskId"`
	Topic            string         `json:"topic,omitempty"`
	ExpectedRevision int64          `json:"expectedRevision,omitempty"`
	Output           map[string]any `json:"output,omitempty"`
}

type TaskClaimInput struct {
	TaskID           string `json:"taskId,omitempty"`
	ExpectedRevision int64  `json:"expectedRevision"`
	Assignee         string `json:"assignee"`
}

type TaskListItem struct {
	TaskID             string     `json:"taskId"`
	RequestID          string     `json:"requestId"`
	ExecutionID        string     `json:"executionId"`
	WorkflowID         string     `json:"workflowId"`
	WorkflowSnapshotID string     `json:"workflowSnapshotId"`
	BlockID            string     `json:"blockId"`
	Topic              string     `json:"topic"`
	Title              string     `json:"title"`
	Assignee           string     `json:"assignee,omitempty"`
	CandidateUsers     []string   `json:"candidateUsers,omitempty"`
	CandidateGroups    []string   `json:"candidateGroups,omitempty"`
	FormKey            string     `json:"formKey,omitempty"`
	DueAt              *time.Time `json:"dueAt,omitempty"`
	FollowUpAt         *time.Time `json:"followUpAt,omitempty"`
	Revision           int64      `json:"revision"`
}

type TaskListPage struct {
	Items    []TaskListItem `json:"items"`
	Total    int            `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"pageSize"`
}

type WorkflowSnapshot struct {
	SnapshotID            string                    `json:"snapshotId"`
	CommitHash            string                    `json:"commitHash"`
	ShortCommitHash       string                    `json:"shortCommitHash"`
	SourceRef             string                    `json:"sourceRef"`
	SourceGraphHash       string                    `json:"sourceGraphHash"`
	SourceGraph           []SourceGraphFile         `json:"sourceGraph,omitempty"`
	Revision              int                       `json:"revision"`
	Lifecycle             WorkflowSnapshotLifecycle `json:"lifecycle"`
	Definition            WorkflowDefinition        `json:"definition"`
	SourceContract        string                    `json:"sourceContract"`
	PublishedAt           time.Time                 `json:"publishedAt"`
	ValidationIssues      []ValidationIssue         `json:"validationIssues,omitempty"`
	LastContractUpdatedAt time.Time                 `json:"lastContractUpdatedAt"`
}

type SourceGraphFile struct {
	Ref  string `json:"ref"`
	Hash string `json:"hash"`
}

type DeploymentSource struct {
	Type            string `json:"type"`
	Remote          string `json:"remote"`
	CommitHash      string `json:"commitHash"`
	ShortCommitHash string `json:"shortCommitHash,omitempty"`
	Branch          string `json:"branch,omitempty"`
	Path            string `json:"path"`
	Content         string `json:"content,omitempty"`
}

type DeploymentCI struct {
	Provider string `json:"provider,omitempty"`
	RunID    string `json:"runId,omitempty"`
	RunURL   string `json:"runUrl,omitempty"`
	Job      string `json:"job,omitempty"`
}

type CreateDeploymentInput struct {
	Activate bool             `json:"activate"`
	Source   DeploymentSource `json:"source"`
	CI       DeploymentCI     `json:"ci"`
	Actor    string           `json:"actor,omitempty"`
}

type WorkflowDeployment struct {
	DeploymentID string                   `json:"deploymentId"`
	Status       WorkflowDeploymentStatus `json:"status"`
	SnapshotID   string                   `json:"snapshotId,omitempty"`
	Source       DeploymentSource         `json:"source"`
	CI           DeploymentCI             `json:"ci"`
	Actor        string                   `json:"actor,omitempty"`
	Snapshot     WorkflowSnapshot         `json:"snapshot"`
	CreatedAt    time.Time                `json:"createdAt"`
}

type WorkflowDeploymentSummary struct {
	DeploymentID       string                   `json:"deploymentId"`
	Status             WorkflowDeploymentStatus `json:"status"`
	SnapshotID         string                   `json:"snapshotId,omitempty"`
	CommitHash         string                   `json:"commitHash"`
	ShortCommitHash    string                   `json:"shortCommitHash,omitempty"`
	SourceRef          string                   `json:"sourceRef,omitempty"`
	WorkflowPath       string                   `json:"workflowPath,omitempty"`
	SnapshotCommitHash string                   `json:"snapshotCommitHash"`
	CreatedAt          time.Time                `json:"createdAt"`
}

type RuntimeSummary struct {
	System             RuntimeSystem               `json:"system"`
	Deployments        []WorkflowDeploymentSummary `json:"deployments,omitempty"`
	WorkflowCommits    []WorkflowCommitSummary     `json:"workflowCommits,omitempty"`
	ActiveRequests     int                         `json:"activeRequests"`
	CompletedRequests  int                         `json:"completedRequests"`
	IncidentRequests   int                         `json:"incidentRequests"`
	ServiceTopics      []string                    `json:"serviceTopics"`
	RecentEvents       []RequestEvent              `json:"recentEvents"`
	WorkflowDefinition WorkflowDefinition          `json:"workflowDefinition"`
	WorkflowValidation []ValidationIssue           `json:"workflowValidation,omitempty"`
	LatestRequestByID  map[string]Request          `json:"latestRequestById,omitempty"`
}

type WorkflowCommitSummary struct {
	CommitHash        string    `json:"commitHash"`
	ShortCommitHash   string    `json:"shortCommitHash,omitempty"`
	SourceRef         string    `json:"sourceRef,omitempty"`
	LatestRequestAt   time.Time `json:"latestRequestAt"`
	ActiveRequests    int       `json:"activeRequests"`
	CompletedRequests int       `json:"completedRequests"`
	IncidentRequests  int       `json:"incidentRequests"`
	TotalRequests     int       `json:"totalRequests"`
}

type RuntimeSystem struct {
	Now time.Time `json:"now"`
}
