package httpapi

import (
	"errors"
	"net/http"

	appruntime "github.com/QaraLabs/OrqFlow/apps/backend/internal/runtime"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	body := APIError{Error: ErrorBody{Code: "internal_error", Message: err.Error()}}
	switch {
	case errors.Is(err, appruntime.ErrNoActiveWorkflow):
		status = http.StatusConflict
		body.Error = ErrorBody{Code: "no_active_workflow", Message: err.Error()}
	case errors.Is(err, appruntime.ErrNotFound):
		status = http.StatusNotFound
		body.Error = ErrorBody{Code: "not_found", Message: err.Error()}
	case errors.Is(err, appruntime.ErrConflict):
		status = http.StatusConflict
		body.Error = ErrorBody{Code: "conflict", Message: err.Error()}
	case errors.Is(err, appruntime.ErrInvalidOperator), errors.Is(err, appruntime.ErrInvalidReceiveState):
		status = http.StatusBadRequest
		body.Error = ErrorBody{Code: "invalid_request", Message: err.Error()}
	default:
		var validation workflow.ValidationErrors
		if errors.As(err, &validation) {
			status = http.StatusBadRequest
			body.Error = ErrorBody{Code: "validation_failed", Message: validation.Error()}
		}
	}
	writeJSON(w, status, body)
}
