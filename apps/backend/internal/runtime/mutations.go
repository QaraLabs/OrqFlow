package runtime

import (
	"fmt"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

type invalidMutationError struct {
	err error
}

func (e invalidMutationError) Error() string {
	return e.err.Error()
}

func (e invalidMutationError) Unwrap() error {
	return e.err
}

func validateServiceMutations(mutations map[string]any) error {
	if err := workflow.ValidateUserContextMutations(mutations); err != nil {
		return invalidMutationError{err: fmt.Errorf("service result contains invalid context mutations: %w", err)}
	}
	return nil
}
