package httpapi

type CreateRequestInput map[string]any

type ReceiveTopicInput struct {
	Payload map[string]any `json:"payload"`
}

type OperatorActionInput struct {
	Action           string `json:"action"`
	ExpectedRevision int64  `json:"expectedRevision"`
	ExecutionID      string `json:"executionId,omitempty"`
	BlockID          string `json:"blockId,omitempty"`
}

type TeleportRequestInput struct {
	TargetWorkflowVersion string `json:"targetWorkflowVersion,omitempty"`
	TargetBlockID         string `json:"targetBlockId"`
}

type MockActionInput struct {
	Action string `json:"action"`
}
