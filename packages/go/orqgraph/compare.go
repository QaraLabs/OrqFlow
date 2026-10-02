package orqgraph

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// Change describes one changed graph property. Array order is significant:
// in particular, reordering outgoing edges can change the selected route.
type Change struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Before any    `json:"before,omitempty"`
	After  any    `json:"after,omitempty"`
}

type Diff struct {
	ExecutableChanged   bool     `json:"executableChanged"`
	PresentationChanged bool     `json:"presentationChanged"`
	Changes             []Change `json:"changes"`
}

// Compare compares executable and presentation properties separately. It works
// for both compiler-produced DSL definitions and native graphs. Callers validate
// their input format before deployment; comparison itself does not deploy it.
func Compare(before, after WorkflowDefinition) (Diff, error) {
	left, err := comparisonDocument(before)
	if err != nil {
		return Diff{}, err
	}
	right, err := comparisonDocument(after)
	if err != nil {
		return Diff{}, err
	}
	result := Diff{Changes: []Change{}}
	diffObjects("", left, right, &result)
	return result, nil
}

func comparisonDocument(definition WorkflowDefinition) (map[string]any, error) {
	raw, err := json.Marshal(definition)
	if err != nil {
		return nil, fmt.Errorf("encode comparison graph: %w", err)
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, err
	}
	for _, key := range []string{"blocks", "scopes"} {
		byID := map[string]any{}
		items, _ := document[key].([]any)
		for _, item := range items {
			object := item.(map[string]any)
			id, _ := object["id"].(string)
			if id == "" {
				return nil, fmt.Errorf("%s item has no id", key)
			}
			if _, exists := byID[id]; exists {
				return nil, fmt.Errorf("duplicate %s id %q", key, id)
			}
			if key == "scopes" {
				if members, ok := object["blocks"].([]any); ok {
					sort.Slice(members, func(i, j int) bool { return members[i].(string) < members[j].(string) })
				}
			}
			byID[id] = object
		}
		document[key] = byID
	}
	return document, nil
}

func diffObjects(path string, before, after map[string]any, result *Diff) {
	keys := make([]string, 0, len(before)+len(after))
	for key := range before {
		keys = append(keys, key)
	}
	for key := range after {
		if _, exists := before[key]; !exists {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		left, had := before[key]
		right, has := after[key]
		if reflect.DeepEqual(left, right) && had == has {
			continue
		}
		child := path + "/" + escapePointer(key)
		presentation := presentationProperty(path, key)
		if !presentation && had && has {
			leftObject, leftOK := left.(map[string]any)
			rightObject, rightOK := right.(map[string]any)
			if leftOK && rightOK {
				diffObjects(child, leftObject, rightObject, result)
				continue
			}
		}
		// Labels on edges are presentation, but edge order remains executable.
		if key == "outgoing" && had && has {
			if reflect.DeepEqual(withoutEdgeLabels(left), withoutEdgeLabels(right)) {
				presentation = true
			}
		}
		kind := "changed"
		if !had {
			kind = "added"
		} else if !has {
			kind = "removed"
		}
		if presentation {
			kind = "presentation"
			result.PresentationChanged = true
		} else {
			result.ExecutableChanged = true
		}
		result.Changes = append(result.Changes, Change{Path: child, Kind: kind, Before: left, After: right})
	}
}

func presentationProperty(path, key string) bool {
	if path == "" {
		return key == "description"
	}
	if path == "/entry" {
		return key == "description" || key == "example"
	}
	parts := splitPointer(path)
	if len(parts) == 2 && parts[0] == "blocks" {
		return key == "title" || key == "description" || key == "position"
	}
	return len(parts) == 3 && parts[0] == "blocks" && parts[2] == "input" && (key == "description" || key == "example")
}

func withoutEdgeLabels(value any) any {
	edges, ok := value.([]any)
	if !ok {
		return value
	}
	result := make([]any, len(edges))
	for i, item := range edges {
		object, ok := item.(map[string]any)
		if !ok {
			return value
		}
		copy := make(map[string]any, len(object))
		for key, v := range object {
			if key != "label" {
				copy[key] = v
			}
		}
		result[i] = copy
	}
	return result
}

func escapePointer(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "~", "~0"), "/", "~1")
}

func splitPointer(path string) []string {
	return strings.Split(strings.TrimPrefix(path, "/"), "/")
}
