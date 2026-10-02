package orqgraph

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"sort"
)

// ValidateMigration checks the structural part of a token-preserving migration.
// Omitted mappings retain the original block ID. It never starts, discards or
// duplicates a token. Runtime callers must additionally validate their concrete
// marking (jobs, join arrivals, timers, scopes) under the request revision lock.
func ValidateMigration(before, after WorkflowDefinition, mapping map[string]string, activeBlockIDs []string) []Issue {
	issues := []Issue{}
	add := func(code, id, message string) {
		issues = append(issues, Issue{Code: code, Path: "mapping/" + escapePointer(id), ID: id, Message: message})
	}
	if before.Name != after.Name {
		add("workflow_identity", "", "migration must stay within the same workflow")
	}
	if before.Semantics != after.Semantics {
		add("semantics", "", "execution semantics cannot change during migration")
	}
	left, right := blockIndex(before), blockIndex(after)
	targetID := func(id string) string {
		if value, ok := mapping[id]; ok {
			return value
		}
		return id
	}
	for id, target := range mapping {
		if _, ok := left[id]; !ok {
			add("unknown_source", id, "source block does not exist")
		}
		if _, ok := right[target]; !ok {
			add("unknown_target", id, "target block does not exist")
		}
	}
	seen := map[string]string{}
	active := slices.Clone(activeBlockIDs)
	sort.Strings(active)
	active = slices.Compact(active)
	for _, id := range active {
		source, exists := left[id]
		if !exists {
			add("unknown_active_block", id, "active block is absent from the source graph")
			continue
		}
		target, exists := right[targetID(id)]
		if !exists {
			add("unmapped_active_block", id, "every active block needs an existing target")
			continue
		}
		if previous, exists := seen[target.ID]; exists && previous != id {
			add("merged_active_blocks", id, "different active blocks cannot be merged into one target")
		}
		seen[target.ID] = id
		if targetID(source.ParentID) != target.ParentID {
			add("scope_changed", id, "active activity must retain its parent scope")
		}
		// Current activity behavior must stay stable. Outgoing edges are future
		// behavior and may change after the current activity completes.
		source.ID, target.ID = "", ""
		source.ParentID, target.ParentID = "", ""
		source.Outgoing, target.Outgoing = nil, nil
		stripBlockPresentation(&source)
		stripBlockPresentation(&target)
		if !equalJSON(source, target) {
			add("active_behavior_changed", id, "active activity behavior changed; drain this activity before migrating")
		}
		if !equalJSON(activeScopes(before, id, targetID), activeScopes(after, targetID(id), func(value string) string { return value })) {
			add("scope_behavior_changed", id, "active scope or boundary behavior changed")
		}
	}
	sort.Slice(issues, func(i, j int) bool {
		if issues[i].Path == issues[j].Path {
			return issues[i].Code < issues[j].Code
		}
		return issues[i].Path < issues[j].Path
	})
	return issues
}

func blockIndex(definition WorkflowDefinition) map[string]BlockSpec {
	result := make(map[string]BlockSpec, len(definition.Blocks))
	for _, block := range definition.Blocks {
		result[block.ID] = block
	}
	return result
}

func stripBlockPresentation(block *BlockSpec) {
	block.Title, block.Description = "", ""
	block.Position = nil
	block.Input.Description, block.Input.Example = "", nil
}

func equalJSON(left, right any) bool {
	a, errA := json.Marshal(left)
	b, errB := json.Marshal(right)
	return errA == nil && errB == nil && reflect.DeepEqual(a, b)
}

func activeScopes(definition WorkflowDefinition, blockID string, remap func(string) string) []string {
	result := []string{}
	for _, scope := range definition.Scopes {
		if !slices.Contains(scope.Blocks, blockID) {
			continue
		}
		// Scope IDs identify durable watcher executions; preserve them. Other
		// scope members may evolve, but this token's ancestry and watchers may not.
		scope.Blocks = nil
		scope.ActivityID = remap(scope.ActivityID)
		scope.Interrupts = slices.Clone(scope.Interrupts)
		for i := range scope.Interrupts {
			scope.Interrupts[i].ID = remap(scope.Interrupts[i].ID)
			scope.Interrupts[i].Target = remap(scope.Interrupts[i].Target)
		}
		raw, err := json.Marshal(scope)
		if err != nil {
			result = append(result, fmt.Sprint(err))
			continue
		}
		result = append(result, string(raw))
	}
	sort.Strings(result)
	return result
}
