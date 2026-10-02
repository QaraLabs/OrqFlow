package runtime

import (
	"fmt"
	"sort"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqexpr"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

// effectiveVariables returns an isolated view of process variables overlaid by
// each containing subprocess instance from outermost to innermost, then by the
// current execution's local/activity values.
func effectiveVariables(request *workflow.Request, execution workflow.ExecutionState) map[string]any {
	view := cloneVariables(request.Context)
	byID := make(map[string]workflow.ExecutionState, len(request.ActiveExecutions))
	for _, candidate := range request.ActiveExecutions {
		byID[candidate.ExecutionID] = candidate
	}
	chain := make([]workflow.ExecutionState, 0)
	seen := map[string]bool{}
	for scopeID := execution.ScopeExecutionID; scopeID != "" && !seen[scopeID]; {
		seen[scopeID] = true
		scope, ok := byID[scopeID]
		if !ok {
			break
		}
		chain = append(chain, scope)
		scopeID = scope.ScopeExecutionID
	}
	for i := len(chain) - 1; i >= 0; i-- {
		mergeVariables(view, chain[i].LocalVariables)
	}
	mergeVariables(view, execution.LocalVariables)
	mergeVariables(view, execution.ActivityVariables)
	return view
}

// applySubprocessInputMappings evaluates inputs in the enclosing variable view
// and persists only assigned values on the subprocess execution.
func applySubprocessInputMappings(request *workflow.Request, executionID string, mappings []orqgraph.Mapping) error {
	index := executionIndex(request, executionID)
	if index < 0 {
		return fmt.Errorf("subprocess execution %q does not exist", executionID)
	}
	execution := request.ActiveExecutions[index]
	view := effectiveVariables(request, execution)
	local := cloneVariables(execution.LocalVariables)
	assignments, err := evaluateMappings(view, mappings)
	if err != nil {
		return err
	}
	for _, assignment := range assignments {
		if err := workflow.Set(local, assignment.name, assignment.value); err != nil {
			return err
		}
	}
	request.ActiveExecutions[index].LocalVariables = local
	return nil
}

// applySubprocessOutputMappings evaluates against the completed subprocess view
// and publishes the mapped names into its immediate enclosing scope, or process
// context when the subprocess is top-level.
func applySubprocessOutputMappings(request *workflow.Request, executionID string, mappings []orqgraph.Mapping) error {
	index := executionIndex(request, executionID)
	if index < 0 {
		return fmt.Errorf("subprocess execution %q does not exist", executionID)
	}
	execution := request.ActiveExecutions[index]
	assignments, err := evaluateMappings(effectiveVariables(request, execution), mappings)
	if err != nil {
		return err
	}
	return applyScopedAssignments(request, execution, assignments)
}

// applyHandlerInputs evaluates activity mappings without mutating process or
// subprocess variables. The assigned values are persisted only for this active
// execution so they remain available while its service job or task is waiting.
func applyHandlerInputs(request *workflow.Request, executionID string, mappings []orqgraph.Mapping) error {
	index := executionIndex(request, executionID)
	if index < 0 {
		return fmt.Errorf("handler execution %q does not exist", executionID)
	}
	execution := request.ActiveExecutions[index]
	assignments, err := evaluateMappings(effectiveVariables(request, execution), mappings)
	if err != nil {
		return err
	}
	activity := map[string]any{}
	for _, assignment := range assignments {
		if err := workflow.Set(activity, assignment.name, assignment.value); err != nil {
			return err
		}
	}
	request.ActiveExecutions[index].ActivityVariables = activity
	return nil
}

// handlerInput returns the durable handler payload view, including mapped
// activity inputs and variables inherited from the current subprocess chain.
func handlerInput(request *workflow.Request, executionID string) map[string]any {
	index := executionIndex(request, executionID)
	if index < 0 {
		return cloneVariables(request.Context)
	}
	return effectiveVariables(request, request.ActiveExecutions[index])
}

// applyHandlerOutputs overlays direct result keys for expression evaluation.
// Explicit output mappings publish only their named assignments to the
// enclosing scope/root; without mappings, existing scoped keys are updated in
// their nearest owner and new keys remain process-level variables.
func applyHandlerOutputs(request *workflow.Request, executionID string, mappings []orqgraph.Mapping, outputs map[string]any) error {
	index := executionIndex(request, executionID)
	if index < 0 {
		return fmt.Errorf("handler execution %q does not exist", executionID)
	}
	execution := request.ActiveExecutions[index]
	view := effectiveVariables(request, execution)
	if err := workflow.ValidateUserContextMutations(outputs); err != nil {
		return err
	}
	if err := applyVariableMutations(view, outputs); err != nil {
		return err
	}
	if len(mappings) > 0 {
		assignments, err := evaluateMappings(view, mappings)
		if err != nil {
			return err
		}
		if err := applyScopedAssignments(request, execution, assignments); err != nil {
			return err
		}
	} else if err := applyHandlerMutations(request, execution, outputs); err != nil {
		return err
	}
	request.ActiveExecutions[index].ActivityVariables = nil
	return nil
}

type variableAssignment struct {
	name  string
	value any
}

func evaluateMappings(view map[string]any, mappings []orqgraph.Mapping) ([]variableAssignment, error) {
	targets := make(map[string]any, len(mappings))
	for _, mapping := range mappings {
		targets[mapping.Name] = nil
	}
	if err := workflow.ValidateUserContextMutations(targets); err != nil {
		return nil, err
	}
	assignments := make([]variableAssignment, 0, len(mappings))
	for _, mapping := range mappings {
		var value any
		if mapping.Expression != "" {
			var err error
			value, err = orqexpr.EvaluateEL(mapping.Expression, view)
			if err != nil {
				return nil, fmt.Errorf("mapping %q: %w", mapping.Name, err)
			}
		} else {
			value = cloneValue(mapping.Value)
		}
		if err := workflow.Set(view, mapping.Name, value); err != nil {
			return nil, fmt.Errorf("mapping %q: %w", mapping.Name, err)
		}
		assignments = append(assignments, variableAssignment{name: mapping.Name, value: cloneValue(value)})
	}
	return assignments, nil
}

func applyScopedAssignments(request *workflow.Request, execution workflow.ExecutionState, assignments []variableAssignment) error {
	targets := make(map[string]any, len(assignments))
	for _, assignment := range assignments {
		targets[assignment.name] = nil
	}
	if err := workflow.ValidateUserContextMutations(targets); err != nil {
		return err
	}
	chain := enclosingExecutions(request, execution)
	locals := map[string]map[string]any{}
	for _, index := range chain {
		id := request.ActiveExecutions[index].ExecutionID
		locals[id] = cloneVariables(request.ActiveExecutions[index].LocalVariables)
	}
	root := cloneVariables(request.Context)
	for _, assignment := range assignments {
		target := -1
		for _, index := range chain {
			owner := request.ActiveExecutions[index]
			if _, exists := workflow.Get(locals[owner.ExecutionID], assignment.name); exists {
				target = index
				break
			}
		}
		var destination map[string]any
		if target < 0 {
			destination = root
		} else {
			destination = locals[request.ActiveExecutions[target].ExecutionID]
		}
		if err := workflow.Set(destination, assignment.name, cloneValue(assignment.value)); err != nil {
			return err
		}
	}
	request.Context = root
	for _, index := range chain {
		id := request.ActiveExecutions[index].ExecutionID
		request.ActiveExecutions[index].LocalVariables = locals[id]
	}
	return nil
}

func applyHandlerMutations(request *workflow.Request, execution workflow.ExecutionState, outputs map[string]any) error {
	assignments := make([]variableAssignment, 0, len(outputs))
	for _, path := range sortedKeys(outputs) {
		assignments = append(assignments, variableAssignment{name: path, value: outputs[path]})
	}
	return applyScopedAssignments(request, execution, assignments)
}

func applyVariableMutations(view map[string]any, mutations map[string]any) error {
	if err := workflow.ValidateUserContextMutations(mutations); err != nil {
		return err
	}
	for _, path := range sortedKeys(mutations) {
		value := mutations[path]
		if err := workflow.Set(view, path, cloneValue(value)); err != nil {
			return err
		}
	}
	return nil
}

func sortedKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func enclosingExecutions(request *workflow.Request, execution workflow.ExecutionState) []int {
	byID := make(map[string]int, len(request.ActiveExecutions))
	for index, candidate := range request.ActiveExecutions {
		byID[candidate.ExecutionID] = index
	}
	var chain []int
	seen := map[string]bool{}
	for scopeID := execution.ScopeExecutionID; scopeID != "" && !seen[scopeID]; {
		seen[scopeID] = true
		index, ok := byID[scopeID]
		if !ok {
			break
		}
		chain = append(chain, index)
		scopeID = request.ActiveExecutions[index].ScopeExecutionID
	}
	return chain
}

func executionIndex(request *workflow.Request, executionID string) int {
	for index := range request.ActiveExecutions {
		if request.ActiveExecutions[index].ExecutionID == executionID {
			return index
		}
	}
	return -1
}

func cloneVariables(input map[string]any) map[string]any {
	if input == nil {
		return map[string]any{}
	}
	output := make(map[string]any, len(input))
	for key, value := range input {
		output[key] = cloneValue(value)
	}
	return output
}

func cloneValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return cloneVariables(typed)
	case []any:
		output := make([]any, len(typed))
		for i, item := range typed {
			output[i] = cloneValue(item)
		}
		return output
	default:
		return value
	}
}

func mergeVariables(target, source map[string]any) {
	for key, value := range source {
		if nested, ok := value.(map[string]any); ok {
			if current, ok := target[key].(map[string]any); ok {
				copy := cloneVariables(current)
				mergeVariables(copy, nested)
				target[key] = copy
				continue
			}
		}
		target[key] = cloneValue(value)
	}
}
