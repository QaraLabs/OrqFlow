package workflow

import (
	"errors"
	"strings"
)

var (
	ErrNotFound            = errors.New("resource not found")
	ErrConflict            = errors.New("resource conflict")
	ErrNoActiveWorkflow    = errors.New("no active workflow deployed")
	ErrValidation          = errors.New("validation failed")
	ErrInvalidOperator     = errors.New("invalid operator action")
	ErrInvalidReceiveState = errors.New("request is not waiting for this receive topic")
	ErrInvalidTaskState    = errors.New("request is not waiting for this task")
	ErrInvalidMessage      = errors.New("invalid correlated message")
	ErrInvalidMigration    = errors.New("request cannot be migrated safely")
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

func MatchBlockError(block BlockSpec, message string) (CubeErrorSpec, bool) {
	message = strings.TrimSpace(message)
	message = strings.Trim(message, "\"")
	if message == "" {
		return CubeErrorSpec{}, false
	}
	for _, declared := range block.Errors {
		if declared.Name == "" {
			continue
		}
		fullName := block.Title + "." + declared.Name
		if message == declared.Name || message == fullName || strings.Contains(message, fullName) {
			return declared, true
		}
	}
	return CubeErrorSpec{}, false
}

func ErrorRouteTarget(block BlockSpec, errorName string) string {
	for _, route := range block.ErrorRoutes {
		if route.Error == errorName {
			return route.Target
		}
	}
	return ""
}
