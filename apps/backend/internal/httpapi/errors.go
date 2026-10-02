package httpapi

import (
	"errors"
	"net/http"

	appruntime "github.com/QaraLabs/OrqFlow/apps/backend/internal/runtime"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	body := APIError{Error: ErrorBody{Code: ErrorCodeInternalError, Message: err.Error()}}
	switch {
	case errors.Is(err, appruntime.ErrNoActiveWorkflow):
		status = http.StatusConflict
		body.Error = ErrorBody{Code: ErrorCodeNoActiveWorkflow, Message: err.Error()}
	case errors.Is(err, appruntime.ErrNotFound):
		status = http.StatusNotFound
		body.Error = ErrorBody{Code: ErrorCodeNotFound, Message: err.Error()}
	case errors.Is(err, appruntime.ErrConflict):
		status = http.StatusConflict
		body.Error = ErrorBody{Code: ErrorCodeConflict, Message: err.Error()}
	case errors.Is(err, appruntime.ErrInvalidOperator), errors.Is(err, appruntime.ErrInvalidReceiveState), errors.Is(err, appruntime.ErrInvalidTaskState), errors.Is(err, appruntime.ErrInvalidMessage), errors.Is(err, appruntime.ErrInvalidMigration):
		status = http.StatusBadRequest
		body.Error = ErrorBody{Code: ErrorCodeInvalidRequest, Message: err.Error()}
	default:
		var validation workflow.ValidationErrors
		if errors.As(err, &validation) {
			status = http.StatusBadRequest
			body.Error = ErrorBody{Code: ErrorCodeValidationFailed, Message: validation.Error()}
		}
	}
	writeJSON(w, status, body)
}
