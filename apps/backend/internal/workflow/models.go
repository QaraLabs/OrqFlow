package workflow

import "time"

type RequestStatus string

const (
	RequestStatusActive              RequestStatus = "active"
	RequestStatusCompleted           RequestStatus = "completed"
	RequestStatusCancelled           RequestStatus = "cancelled"
	RequestStatusIncidentRestartable RequestStatus = "incident_restartable"
)

type BlockRuntimeStatus string

const (
	BlockRuntimeStatusActive    BlockRuntimeStatus = "active"
	BlockRuntimeStatusWaiting   BlockRuntimeStatus = "waiting"
	BlockRuntimeStatusCompleted BlockRuntimeStatus = "completed"
)

type WorkflowVersionLifecycle string

const (
	WorkflowVersionLifecycleActive WorkflowVersionLifecycle = "active"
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

type Request struct {
	RequestID        string                `json:"requestId"`
	WorkflowName     string                `json:"workflowName"`
	WorkflowVersion  string                `json:"workflowVersion"`
	Status           RequestStatus         `json:"status"`
	Context          map[string]any        `json:"context"`
	Blocks           map[string]BlockState `json:"blocks"`
	ActiveExecutions []ExecutionState      `json:"activeExecutions"`
	Revision         int64                 `json:"revision"`
	CreatedAt        time.Time             `json:"createdAt"`
	UpdatedAt        time.Time             `json:"updatedAt"`
	Incident         *Incident             `json:"incident,omitempty"`
	Metadata         map[string]string     `json:"metadata,omitempty"`
	Events           []RequestEvent        `json:"events,omitempty"`
}

type ExecutionState struct {
	ExecutionID       string          `json:"executionId"`
	ParentExecutionID string          `json:"parentExecutionId,omitempty"`
	BlockID           string          `json:"blockId"`
	Status            ExecutionStatus `json:"status"`
	WaitingTopic      string          `json:"waitingTopic,omitempty"`
	WakeUpAt          *time.Time      `json:"wakeUpAt,omitempty"`
	Attempts          int             `json:"attempts,omitempty"`
	UpdatedAt         time.Time       `json:"updatedAt"`
	StartedAt         time.Time       `json:"startedAt"`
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

type OperatorAction struct {
	Action           string `json:"action"`
	ExpectedRevision int64  `json:"expectedRevision"`
	ExecutionID      string `json:"executionId,omitempty"`
	BlockID          string `json:"blockId,omitempty"`
	CorrelationID    string `json:"correlationId,omitempty"`
}

type TeleportInput struct {
	TargetWorkflowVersion string `json:"targetWorkflowVersion,omitempty"`
	TargetBlockID         string `json:"targetBlockId"`
}

type TopicUsage struct {
	Topic            string   `json:"topic"`
	Kind             string   `json:"kind"`
	Name             string   `json:"name"`
	Deprecated       string   `json:"deprecated,omitempty"`
	ActiveRequests   int      `json:"activeRequests"`
	WaitingRequests  int      `json:"waitingRequests"`
	WorkflowVersions []string `json:"workflowVersions,omitempty"`
	SafeToRemove     bool     `json:"safeToRemove"`
}

type WorkflowVersion struct {
	Version               string                   `json:"version"`
	SourceVersion         string                   `json:"sourceVersion"`
	Revision              int                      `json:"revision"`
	Lifecycle             WorkflowVersionLifecycle `json:"lifecycle"`
	Definition            WorkflowDefinition       `json:"definition"`
	SourceContract        string                   `json:"sourceContract"`
	PublishedAt           time.Time                `json:"publishedAt"`
	ValidationIssues      []ValidationIssue        `json:"validationIssues,omitempty"`
	LastContractUpdatedAt time.Time                `json:"lastContractUpdatedAt"`
	ContractVersion       string                   `json:"contractVersion"`
}

type WatcherStatus struct {
	ObservedAt        time.Time         `json:"observedAt"`
	Healthy           bool              `json:"healthy"`
	SourceVersion     string            `json:"sourceVersion"`
	EffectiveVersion  string            `json:"effectiveVersion,omitempty"`
	LastError         string            `json:"lastError,omitempty"`
	ValidationIssues  []ValidationIssue `json:"validationIssues,omitempty"`
	ContractVersion   string            `json:"contractVersion,omitempty"`
	ContractUpdatedAt *time.Time        `json:"contractUpdatedAt,omitempty"`
}

type RuntimeSummary struct {
	System                        map[string]any     `json:"system"`
	Watcher                       WatcherStatus      `json:"watcher"`
	ActiveRequests                int                `json:"activeRequests"`
	CompletedRequests             int                `json:"completedRequests"`
	IncidentRequests              int                `json:"incidentRequests"`
	MockEnabled                   bool               `json:"mockEnabled"`
	MockState                     MockState          `json:"mockState"`
	MockTopics                    []string           `json:"mockTopics"`
	RecentEvents                  []RequestEvent     `json:"recentEvents"`
	RecentLogs                    []LogEntry         `json:"recentLogs,omitempty"`
	WorkflowDefinition            WorkflowDefinition `json:"workflowDefinition"`
	WorkflowValidation            []ValidationIssue  `json:"workflowValidation,omitempty"`
	LatestRequestByID             map[string]Request `json:"latestRequestById,omitempty"`
	OperatorCreateRequestsEnabled bool               `json:"operatorCreateRequestsEnabled"`
}

type MockState struct {
	Addr      string `json:"addr"`
	Enabled   bool   `json:"enabled"`
	Running   bool   `json:"running"`
	Reachable bool   `json:"reachable"`
	LastError string `json:"lastError,omitempty"`
}

type LogEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
}
