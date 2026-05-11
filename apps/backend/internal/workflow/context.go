package workflow

import (
	"fmt"
	"strings"
)

const (
	SystemContextKey = "_orqflow"

	SystemPathRequestID               = "request.requestId"
	SystemPathWorkflowCommitHash      = "workflow.commitHash"
	SystemPathWorkflowShortCommitHash = "workflow.shortCommitHash"
	SystemPathWorkflowSourceRef       = "workflow.sourceRef"
	SystemPathWorkflowSnapshotID      = "workflow.snapshotId"
)

func Get(input map[string]any, path string) (any, bool) {
	parts := strings.Split(path, ".")
	current := any(input)
	for _, part := range parts {
		mapping, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		value, ok := mapping[part]
		if !ok {
			return nil, false
		}
		current = value
	}
	return current, true
}

func Set(input map[string]any, path string, value any) error {
	parts, err := validateUserContextPath(path)
	if err != nil {
		return err
	}
	current := input
	for idx, part := range parts {
		if idx == len(parts)-1 {
			current[part] = value
			return nil
		}
		next, ok := current[part]
		if !ok {
			child := map[string]any{}
			current[part] = child
			current = child
			continue
		}
		child, ok := next.(map[string]any)
		if !ok {
			return fmt.Errorf("path %q points through a non-object value", path)
		}
		current = child
	}
	return nil
}

func Delete(input map[string]any, path string) error {
	parts, err := validateUserContextPath(path)
	if err != nil {
		return err
	}
	current := input
	for idx, part := range parts {
		if idx == len(parts)-1 {
			delete(current, part)
			return nil
		}
		next, ok := current[part].(map[string]any)
		if !ok {
			return fmt.Errorf("path %q does not exist", path)
		}
		current = next
	}
	return nil
}

func SetSystemValue(input map[string]any, path string, value any) {
	root, _ := input[SystemContextKey].(map[string]any)
	if root == nil {
		root = map[string]any{}
		input[SystemContextKey] = root
	}
	current := root
	parts := strings.Split(path, ".")
	for idx, part := range parts {
		if idx == len(parts)-1 {
			current[part] = value
			return
		}
		next, _ := current[part].(map[string]any)
		if next == nil {
			next = map[string]any{}
			current[part] = next
		}
		current = next
	}
}

func SetRequestSystemMetadata(input map[string]any, requestID string) {
	SetSystemValue(input, SystemPathRequestID, requestID)
}

func SetWorkflowSystemMetadata(input map[string]any, snapshot WorkflowSnapshot) {
	SetSystemValue(input, SystemPathWorkflowCommitHash, snapshot.CommitHash)
	SetSystemValue(input, SystemPathWorkflowShortCommitHash, snapshot.ShortCommitHash)
	SetSystemValue(input, SystemPathWorkflowSourceRef, snapshot.SourceRef)
	SetSystemValue(input, SystemPathWorkflowSnapshotID, snapshot.SnapshotID)
}

func ValidateUserContextMutations(mutations map[string]any) error {
	for path := range mutations {
		if _, err := validateUserContextPath(path); err != nil {
			return fmt.Errorf("invalid mutation path %q: %w", path, err)
		}
	}
	return nil
}

func IsReservedTopLevelKey(key string) bool {
	return strings.HasPrefix(key, "_")
}

func validateUserContextPath(path string) ([]string, error) {
	parts := strings.Split(path, ".")
	if len(parts) == 0 || parts[0] == "" {
		return nil, fmt.Errorf("path is required")
	}
	if IsReservedTopLevelKey(parts[0]) {
		return nil, fmt.Errorf("top-level keys starting with underscore are reserved")
	}
	return parts, nil
}
