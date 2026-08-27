package httpapi

type APIErrorCode string

const (
	ErrorCodeInternalError     APIErrorCode = "internal_error"
	ErrorCodeNoActiveWorkflow  APIErrorCode = "no_active_workflow"
	ErrorCodeNotFound          APIErrorCode = "not_found"
	ErrorCodeConflict          APIErrorCode = "conflict"
	ErrorCodeInvalidRequest    APIErrorCode = "invalid_request"
	ErrorCodeValidationFailed  APIErrorCode = "validation_failed"
	ErrorCodeInvalidDeployment APIErrorCode = "invalid_deployment"
	ErrorCodeUnauthorized      APIErrorCode = "unauthorized"
)

type APIError struct {
	Error ErrorBody `json:"error"`
}

type ErrorBody struct {
	Code    APIErrorCode `json:"code"`
	Message string       `json:"message"`
}

type healthResponse struct {
	Status string `json:"status"`
}

type readinessResponse struct {
	Status         string                  `json:"status"`
	Store          readinessStore          `json:"store"`
	ActiveWorkflow readinessActiveWorkflow `json:"activeWorkflow"`
}

type readinessStore struct {
	OK bool `json:"ok"`
}

type readinessActiveWorkflow struct {
	OK              bool   `json:"ok"`
	CommitHash      string `json:"commitHash,omitempty"`
	ShortCommitHash string `json:"shortCommitHash,omitempty"`
	Error           string `json:"error,omitempty"`
}
