package httpapi

type CreateRequestInput map[string]any

type ReceiveMessageInput struct {
	Payload map[string]any `json:"payload"`
}

type CompleteTaskInput struct {
	RequestID string         `json:"requestId"`
	TaskID    string         `json:"taskId"`
	Output    map[string]any `json:"output"`
}

type OperatorActionInput struct {
	Action           string `json:"action"`
	ExpectedRevision int64  `json:"expectedRevision"`
	ExecutionID      string `json:"executionId,omitempty"`
	BlockID          string `json:"blockId,omitempty"`
}

type TeleportRequestInput struct {
	TargetWorkflowSnapshotID string `json:"targetWorkflowSnapshotId,omitempty"`
	TargetWorkflowCommitHash string `json:"targetWorkflowCommitHash,omitempty"`
	TargetBlockID            string `json:"targetBlockId"`
}
