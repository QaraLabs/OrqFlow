package workflow

import (
	"fmt"
	"strings"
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
	parts := strings.Split(path, ".")
	if len(parts) == 0 || parts[0] == "" {
		return fmt.Errorf("path is required")
	}
	if strings.HasPrefix(parts[0], "_") {
		return fmt.Errorf("top-level keys starting with underscore are reserved")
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
	parts := strings.Split(path, ".")
	if len(parts) == 0 || parts[0] == "" {
		return fmt.Errorf("path is required")
	}
	if strings.HasPrefix(parts[0], "_") {
		return fmt.Errorf("top-level keys starting with underscore are reserved")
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
	root, _ := input["_orqflow"].(map[string]any)
	if root == nil {
		root = map[string]any{}
		input["_orqflow"] = root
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
