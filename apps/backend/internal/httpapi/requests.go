package httpapi

type CreateRequestInput map[string]any

type ReceiveMessageInput struct {
	MessageID string         `json:"messageId"`
	Payload   map[string]any `json:"payload"`
}

type CorrelateMessageInput struct {
	WorkflowID  string         `json:"workflowId,omitempty"`
	RequestID   string         `json:"requestId,omitempty"`
	BusinessKey string         `json:"businessKey,omitempty"`
	MessageID   string         `json:"messageId"`
	TTLSeconds  int64          `json:"ttlSeconds,omitempty"`
	Payload     map[string]any `json:"payload"`
}

type PublishMessageInput struct {
	WorkflowID  string         `json:"workflowId"`
	MessageID   string         `json:"messageId"`
	RequestID   string         `json:"requestId,omitempty"`
	BusinessKey string         `json:"businessKey,omitempty"`
	Payload     map[string]any `json:"payload"`
	TTLSeconds  int64          `json:"ttlSeconds,omitempty"`
}

type CompleteTaskInput struct {
	RequestID string         `json:"requestId"`
	TaskID    string         `json:"taskId"`
	Output    map[string]any `json:"output"`
}

type ClaimTaskInput struct {
	ExpectedRevision int64   `json:"expectedRevision"`
	Assignee         *string `json:"assignee"`
}

type OperatorActionInput struct {
	Action           string `json:"action"`
	ExpectedRevision int64  `json:"expectedRevision"`
	ExecutionID      string `json:"executionId,omitempty"`
	BlockID          string `json:"blockId,omitempty"`
}
