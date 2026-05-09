package workflow

import "errors"

var (
	ErrNotFound            = errors.New("resource not found")
	ErrConflict            = errors.New("resource conflict")
	ErrNoActiveWorkflow    = errors.New("no active workflow deployed")
	ErrValidation          = errors.New("validation failed")
	ErrInvalidOperator     = errors.New("invalid operator action")
	ErrInvalidReceiveState = errors.New("request is not waiting for this receive topic")
)

type ValidationIssue struct {
	Type    string `json:"type"`
	Path    string `json:"path"`
	Value   string `json:"value,omitempty"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

func (v ValidationIssue) Error() string {
	return v.Message
}

type ValidationErrors struct {
	Issues []ValidationIssue
}

func (v ValidationErrors) Error() string {
	if len(v.Issues) == 0 {
		return ErrValidation.Error()
	}
	return v.Issues[0].Message
}
