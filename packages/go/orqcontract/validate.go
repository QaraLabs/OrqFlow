package orqcontract

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

func Validate(doc *Document) error {
	if doc.Syntax == "" {
		return fmt.Errorf("syntax is required")
	}
	if doc.Syntax != "orq/v1" {
		return fmt.Errorf("unsupported syntax %q", doc.Syntax)
	}
	if doc.Package == "" {
		return fmt.Errorf("package is required")
	}
	imports := map[string]struct{}{}
	for _, item := range doc.Imports {
		if item.Path == "" || item.Alias == "" {
			return fmt.Errorf("import must declare path and alias")
		}
		if _, ok := imports[item.Alias]; ok {
			return fmt.Errorf("import alias %s is declared more than once", item.Alias)
		}
		imports[item.Alias] = struct{}{}
	}
	types := map[string]string{}
	for _, alias := range doc.Aliases {
		if err := addType(types, alias.Name, "type alias"); err != nil {
			return err
		}
	}
	for _, st := range doc.Structs {
		if err := addType(types, st.Name, string(st.Kind)); err != nil {
			return err
		}
	}
	for _, enum := range doc.Enums {
		if err := addType(types, enum.Name, "enum"); err != nil {
			return err
		}
	}
	for _, st := range doc.Structs {
		seenTags := map[int]string{}
		seenFields := map[string]struct{}{}
		for _, field := range st.Fields {
			if field.Name == "" || field.Type.Name == "" {
				return fmt.Errorf("%s has incomplete field", st.Name)
			}
			if err := validateTypeRef(field.Type, types, imports); err != nil {
				return fmt.Errorf("%s.%s: %w", st.Name, field.Name, err)
			}
			if field.Tag <= 0 {
				return fmt.Errorf("%s.%s must use a positive tag", st.Name, field.Name)
			}
			if previous := seenTags[field.Tag]; previous != "" {
				return fmt.Errorf("%s fields %s and %s reuse tag %d", st.Name, previous, field.Name, field.Tag)
			}
			if _, ok := seenFields[field.Name]; ok {
				return fmt.Errorf("%s repeats field %s", st.Name, field.Name)
			}
			seenTags[field.Tag] = field.Name
			seenFields[field.Name] = struct{}{}
		}
		for _, relation := range st.Relations {
			if relation.Name == "" || relation.Target.Name == "" || relation.LocalField == "" || relation.RemoteType == "" || relation.RemoteField == "" {
				return fmt.Errorf("%s has incomplete relation", st.Name)
			}
			if err := validateTypeRef(relation.Target, types, imports); err != nil {
				return fmt.Errorf("relation %s.%s: %w", st.Name, relation.Name, err)
			}
			if _, ok := seenFields[relation.LocalField]; !ok {
				return fmt.Errorf("relation %s.%s uses unknown local field %s", st.Name, relation.Name, relation.LocalField)
			}
		}
	}
	for _, enum := range doc.Enums {
		if len(enum.Values) == 0 {
			return fmt.Errorf("enum %s must contain values", enum.Name)
		}
		seenNames := map[string]struct{}{}
		seenValues := map[int]string{}
		for _, value := range enum.Values {
			if value.Name == "" {
				return fmt.Errorf("enum %s contains empty value name", enum.Name)
			}
			if _, ok := seenNames[value.Name]; ok {
				return fmt.Errorf("enum %s repeats value %s", enum.Name, value.Name)
			}
			if previous := seenValues[value.Value]; previous != "" {
				return fmt.Errorf("enum %s values %s and %s reuse number %d", enum.Name, previous, value.Name, value.Value)
			}
			seenNames[value.Name] = struct{}{}
			seenValues[value.Value] = value.Name
		}
	}
	backends, hasBackends, err := validateBackends(doc)
	if err != nil {
		return err
	}
	for _, receiver := range doc.Receivers {
		if receiver.Accepts == "" {
			return fmt.Errorf("receiver %s must declare accepts", receiver.Name)
		}
		if err := validateBackendReference(receiver.Backend, backends, hasBackends); err != nil {
			return fmt.Errorf("receiver %s backend: %w", receiver.Name, err)
		}
		if err := validateNamedType(receiver.Accepts, types, imports); err != nil {
			return fmt.Errorf("receiver %s accepts: %w", receiver.Name, err)
		}
		if receiver.Returns != "" {
			if err := validateNamedType(receiver.Returns, types, imports); err != nil {
				return fmt.Errorf("receiver %s returns: %w", receiver.Name, err)
			}
		}
	}
	for _, cube := range doc.Cubes {
		if cube.Input == "" || cube.Output == "" {
			return fmt.Errorf("cube %s must declare input and output", cube.Name)
		}
		if err := validateBackendReference(cube.Backend, backends, hasBackends); err != nil {
			return fmt.Errorf("cube %s backend: %w", cube.Name, err)
		}
		if err := validateNamedType(cube.Input, types, imports); err != nil {
			return fmt.Errorf("cube %s input: %w", cube.Name, err)
		}
		if err := validateNamedType(cube.Output, types, imports); err != nil {
			return fmt.Errorf("cube %s output: %w", cube.Name, err)
		}
		if err := validateCubeErrors(cube); err != nil {
			return err
		}
		if cube.Retry != nil && cube.Retry.MaxAttempts < 1 {
			return fmt.Errorf("cube %s retry max_attempts must be at least 1", cube.Name)
		}
	}
	cubesByName := map[string]Cube{}
	for _, cube := range doc.Cubes {
		cubesByName[cube.Name] = cube
	}
	for _, cube := range doc.Cubes {
		if cube.Undo == "" {
			continue
		}
		undo, ok := cubesByName[cube.Undo]
		if !ok {
			return fmt.Errorf("cube %s undo references unknown cube %s", cube.Name, cube.Undo)
		}
		if undo.Input != cube.Output {
			return fmt.Errorf("cube %s undo %s input %s does not match output %s", cube.Name, cube.Undo, undo.Input, cube.Output)
		}
	}
	for _, task := range doc.Tasks {
		if task.Input == "" {
			return fmt.Errorf("task %s must declare input", task.Name)
		}
		if err := validateBackendReference(task.Backend, backends, hasBackends); err != nil {
			return fmt.Errorf("task %s backend: %w", task.Name, err)
		}
		if err := validateNamedType(task.Input, types, imports); err != nil {
			return fmt.Errorf("task %s input: %w", task.Name, err)
		}
		if task.Output != "" {
			if err := validateNamedType(task.Output, types, imports); err != nil {
				return fmt.Errorf("task %s output: %w", task.Name, err)
			}
		}
	}
	if err := validateFlows(doc, imports); err != nil {
		return err
	}
	flows := map[string]struct{}{}
	for _, flow := range doc.Flows {
		flows[flow.Name] = struct{}{}
	}
	seenLayouts := map[string]struct{}{}
	for _, layout := range doc.Layouts {
		if _, ok := flows[layout.Flow]; !ok {
			return fmt.Errorf("layout %s references unknown flow", layout.Flow)
		}
		if _, ok := seenLayouts[layout.Flow]; ok {
			return fmt.Errorf("layout %s is declared more than once", layout.Flow)
		}
		seenLayouts[layout.Flow] = struct{}{}
		seenBlocks := map[string]struct{}{}
		for _, block := range layout.Blocks {
			if block.BlockID == "" {
				return fmt.Errorf("layout %s contains empty block id", layout.Flow)
			}
			if _, ok := seenBlocks[block.BlockID]; ok {
				return fmt.Errorf("layout %s repeats block %s", layout.Flow, block.BlockID)
			}
			seenBlocks[block.BlockID] = struct{}{}
		}
	}
	return nil
}

func validateBackends(doc *Document) (map[string]string, bool, error) {
	if !doc.Backends.Declared {
		return nil, false, nil
	}
	if len(doc.Backends.Entries) == 0 {
		return nil, true, fmt.Errorf("backends block must contain at least one backend")
	}
	values := map[string]string{}
	declaredNames := map[string]struct{}{}
	defaults := 0
	for _, backend := range doc.Backends.Entries {
		if err := validateBackendName(backend.Name); err != nil {
			return nil, true, fmt.Errorf("backend %s: %w", backend.Name, err)
		}
		seenSources := map[string]struct{}{}
		for _, source := range backend.Sources {
			if err := validateBackendName(source); err != nil {
				return nil, true, fmt.Errorf("backend %s source %s: %w", backend.Name, source, err)
			}
			if _, ok := seenSources[source]; ok {
				return nil, true, fmt.Errorf("backend %s repeats source alias %s", backend.Name, source)
			}
			seenSources[source] = struct{}{}
		}
		if _, ok := declaredNames[backend.Name]; ok {
			return nil, true, fmt.Errorf("backends repeats backend %s", backend.Name)
		}
		declaredNames[backend.Name] = struct{}{}
		if backend.Default {
			defaults++
		}
		values[backend.Name] = backend.Name
		for _, source := range backend.Sources {
			if previous, ok := values[source]; ok && previous != backend.Name {
				return nil, true, fmt.Errorf("backends maps source backend %s more than once", source)
			}
			values[source] = backend.Name
		}
	}
	if len(doc.Backends.Entries) == 1 {
		return values, true, nil
	}
	if defaults != 1 {
		return nil, true, fmt.Errorf("backends block with multiple entries must declare exactly one @default backend")
	}
	return values, true, nil
}

func validateBackendReference(value string, declared map[string]string, hasDeclarations bool) error {
	if err := validateBackendName(value); err != nil {
		return err
	}
	if value == "" {
		return nil
	}
	if !hasDeclarations {
		return fmt.Errorf("backend %s is declared but no backends block exists", value)
	}
	if _, ok := declared[value]; !ok {
		return fmt.Errorf("backend %s is not declared in backends", value)
	}
	return nil
}

func DefaultBackend(doc *Document) string {
	if !doc.Backends.Declared || len(doc.Backends.Entries) == 0 {
		return ""
	}
	for _, backend := range doc.Backends.Entries {
		if backend.Default {
			return backend.Name
		}
	}
	if len(doc.Backends.Entries) == 1 {
		return doc.Backends.Entries[0].Name
	}
	return ""
}

func ResolveBackend(doc *Document, value string) string {
	if value != "" {
		for _, backend := range doc.Backends.Entries {
			if value == backend.Name || slices.Contains(backend.Sources, value) {
				return backend.Name
			}
		}
		return value
	}
	return DefaultBackend(doc)
}

func validateCubeErrors(cube Cube) error {
	errors := map[string]struct{}{}
	for _, name := range cube.Errors {
		if !isIdentifier(name) {
			return fmt.Errorf("cube %s declares invalid error %s", cube.Name, name)
		}
		if _, ok := errors[name]; ok {
			return fmt.Errorf("cube %s repeats error %s", cube.Name, name)
		}
		errors[name] = struct{}{}
	}
	routes := map[string]struct{}{}
	for _, route := range cube.OnErrors {
		if _, ok := errors[route.Error]; !ok {
			return fmt.Errorf("cube %s on_error references undeclared error %s", cube.Name, route.Error)
		}
		if strings.TrimSpace(route.Target) == "" {
			return fmt.Errorf("cube %s on_error %s target is required", cube.Name, route.Error)
		}
		if _, ok := routes[route.Error]; ok {
			return fmt.Errorf("cube %s repeats on_error route for %s", cube.Name, route.Error)
		}
		routes[route.Error] = struct{}{}
	}
	return nil
}

func validateBackendName(value string) error {
	if value == "" {
		return nil
	}
	for index, r := range value {
		if r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		return fmt.Errorf("backend name %q contains invalid character at position %d", value, index)
	}
	return nil
}

func isIdentifier(value string) bool {
	if value == "" {
		return false
	}
	for index, r := range value {
		if index == 0 {
			if r != '_' && !unicode.IsLetter(r) {
				return false
			}
			continue
		}
		if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func validateFlows(doc *Document, imports map[string]struct{}) error {
	receivers := map[string]Receiver{}
	for _, receiver := range doc.Receivers {
		receivers[receiver.Name] = receiver
	}
	cubes := map[string]Cube{}
	for _, cube := range doc.Cubes {
		cubes[cube.Name] = cube
	}
	tasks := map[string]Task{}
	for _, task := range doc.Tasks {
		tasks[task.Name] = task
	}
	for _, flow := range doc.Flows {
		starts := 0
		entry, ok := receivers[flow.Receiver]
		if flow.Receiver != "" && !ok {
			return fmt.Errorf("flow %s references unknown start receiver %s", flow.Name, flow.Receiver)
		}
		current := ""
		if ok {
			current = entry.Accepts
		}
		for _, step := range flow.Steps {
			switch step.Kind {
			case FlowStepKindStart:
				starts++
				receiver, ok := receivers[step.Receiver]
				if !ok && !isQualifiedWithKnownImport(step.Receiver, imports) {
					return fmt.Errorf("flow %s start references unknown receiver %s", flow.Name, step.Receiver)
				}
				if ok {
					current = receiver.Accepts
				}
			case FlowStepKindService:
				cube, ok := cubes[step.Cube]
				if !ok && !isQualifiedWithKnownImport(step.Cube, imports) {
					return fmt.Errorf("flow %s step %s references unknown cube %s", flow.Name, step.Name, step.Cube)
				}
				if ok && current != "" {
					if cube.Input != current {
						return fmt.Errorf("flow %s step %s input %s does not match current type %s", flow.Name, step.Name, cube.Input, current)
					}
					current = cube.Output
				}
				if err := validateCallRoutes(flow.Name, step); err != nil {
					return err
				}
			case FlowStepKindTask:
				if step.Task != "" {
					_, ok := tasks[step.Task]
					if !ok && !isQualifiedWithKnownImport(step.Task, imports) {
						return fmt.Errorf("flow %s task %s references unknown task %s", flow.Name, step.Name, step.Task)
					}
				}
			case FlowStepKindWait:
				if step.Receiver != "" {
					receiver, ok := receivers[step.Receiver]
					if !ok && !isQualifiedWithKnownImport(step.Receiver, imports) {
						return fmt.Errorf("flow %s wait %s references unknown receiver %s", flow.Name, step.Name, step.Receiver)
					}
					if strings.TrimSpace(step.Timeout) == "" {
						return fmt.Errorf("flow %s wait %s must declare timeout", flow.Name, step.Name)
					}
					if ok {
						current = receiver.Accepts
					}
				}
			case FlowStepKindReceive:
				receiver, ok := receivers[step.Receiver]
				if !ok && !isQualifiedWithKnownImport(step.Receiver, imports) {
					return fmt.Errorf("flow %s receive %s references unknown receiver %s", flow.Name, step.Name, step.Receiver)
				}
				if ok {
					current = receiver.Accepts
				}
			case FlowStepKindExclusiveGateway:
				if err := validateExclusiveRoutes(flow.Name, step); err != nil {
					return err
				}
			case FlowStepKindLoopGateway:
				if err := validateLoopRoutes(flow.Name, step); err != nil {
					return err
				}
			case FlowStepKindParallelGateway:
				if err := validateParallelRoutes(flow.Name, step); err != nil {
					return err
				}
			case FlowStepKindInclusiveGateway:
				if err := validateInclusiveRoutes(flow.Name, step); err != nil {
					return err
				}
			case FlowStepKindChoose:
				if err := validateChooseRoutes(flow.Name, step); err != nil {
					return err
				}
			case FlowStepKindFork:
				if err := validateForkRoutes(flow.Name, step); err != nil {
					return err
				}
			case FlowStepKindJoin:
				if err := validateJoinRoutes(flow.Name, step); err != nil {
					return err
				}
			case FlowStepKindRace:
				if err := validateRaceRoutes(flow.Name, step, receivers); err != nil {
					return err
				}
			case FlowStepKindRepeat:
				if err := validateRepeatRoutes(flow.Name, step); err != nil {
					return err
				}
			case FlowStepKindEnd:
				if err := validateEndStep(flow.Name, step); err != nil {
					return err
				}
			case FlowStepKindTimer, FlowStepKindKill, FlowStepKindFinish:
			default:
				return fmt.Errorf("flow %s step %s has unsupported kind %s", flow.Name, step.Name, step.Kind)
			}
		}
		if starts == 0 && flow.Receiver == "" {
			return fmt.Errorf("flow %s must declare start", flow.Name)
		}
		if starts > 1 {
			return fmt.Errorf("flow %s must declare exactly one start", flow.Name)
		}
	}
	return nil
}

func validateExclusiveRoutes(flowName string, step FlowStep) error {
	defaults := 0
	for _, route := range step.Routes {
		if route.IsDefault {
			defaults++
			continue
		}
		if strings.TrimSpace(route.Condition) == "" {
			return fmt.Errorf("flow %s gateway %s has a non-default route to %s without condition", flowName, step.Name, route.Target)
		}
	}
	if defaults != 1 {
		return fmt.Errorf("flow %s gateway %s must define exactly one default route", flowName, step.Name)
	}
	return nil
}

func validateCallRoutes(flowName string, step FlowStep) error {
	seenErrors := map[string]struct{}{}
	for _, route := range step.Routes {
		switch route.Role {
		case FlowRouteRole("error"):
			if strings.TrimSpace(route.Source) == "" {
				return fmt.Errorf("flow %s call %s has on_error without error name", flowName, step.Name)
			}
			if _, ok := seenErrors[route.Source]; ok {
				return fmt.Errorf("flow %s call %s repeats on_error %s", flowName, step.Name, route.Source)
			}
			seenErrors[route.Source] = struct{}{}
		case FlowRouteRole("fail"):
		default:
			return fmt.Errorf("flow %s call %s has unsupported route role %s", flowName, step.Name, route.Role)
		}
		if strings.TrimSpace(route.Target) == "" {
			return fmt.Errorf("flow %s call %s has empty route target", flowName, step.Name)
		}
	}
	return nil
}

func validateChooseRoutes(flowName string, step FlowStep) error {
	return validateInclusiveOrExclusive(flowName, step, step.Mode == "many")
}

func validateInclusiveOrExclusive(flowName string, step FlowStep, many bool) error {
	defaults := 0
	conditionals := 0
	for _, route := range step.Routes {
		if route.IsDefault {
			if strings.TrimSpace(route.Condition) != "" {
				return fmt.Errorf("flow %s choose %s default route to %s must not define a condition", flowName, step.Name, route.Target)
			}
			defaults++
			continue
		}
		if strings.TrimSpace(route.Condition) == "" {
			return fmt.Errorf("flow %s choose %s has a non-default route to %s without condition", flowName, step.Name, route.Target)
		}
		conditionals++
	}
	if defaults != 1 {
		return fmt.Errorf("flow %s choose %s must define exactly one default route", flowName, step.Name)
	}
	if many && conditionals == 0 {
		return fmt.Errorf("flow %s choose %s mode many must define at least one conditional route", flowName, step.Name)
	}
	return nil
}

func validateForkRoutes(flowName string, step FlowStep) error {
	if len(step.Routes) < 2 {
		return fmt.Errorf("flow %s fork %s must define at least two routes", flowName, step.Name)
	}
	for _, route := range step.Routes {
		if route.IsDefault || strings.TrimSpace(route.Condition) != "" {
			return fmt.Errorf("flow %s fork %s route to %s must use an unconditional arrow route", flowName, step.Name, route.Target)
		}
	}
	return nil
}

func validateJoinRoutes(flowName string, step FlowStep) error {
	if len(step.Routes) == 0 {
		return fmt.Errorf("flow %s join %s must list at least one arrival", flowName, step.Name)
	}
	switch step.JoinMode {
	case "all", "any":
	case "quorum":
		if step.JoinQuorum < 1 || step.JoinQuorum > len(step.Routes) {
			return fmt.Errorf("flow %s join %s has invalid quorum %d", flowName, step.Name, step.JoinQuorum)
		}
	default:
		return fmt.Errorf("flow %s join %s has unsupported mode %s", flowName, step.Name, step.JoinMode)
	}
	return nil
}

func validateRaceRoutes(flowName string, step FlowStep, receivers map[string]Receiver) error {
	if len(step.Routes) < 2 {
		return fmt.Errorf("flow %s race %s must define at least two cases", flowName, step.Name)
	}
	for _, route := range step.Routes {
		switch route.Role {
		case FlowRouteRoleOnWait:
			if _, ok := receivers[route.Source]; !ok {
				return fmt.Errorf("flow %s race %s references unknown receiver %s", flowName, step.Name, route.Source)
			}
		case FlowRouteRoleOnTime:
			if strings.TrimSpace(route.Source) == "" {
				return fmt.Errorf("flow %s race %s has empty time duration", flowName, step.Name)
			}
		default:
			return fmt.Errorf("flow %s race %s has unsupported case %s", flowName, step.Name, route.Role)
		}
	}
	return nil
}

func validateRepeatRoutes(flowName string, step FlowStep) error {
	if strings.TrimSpace(step.Timeout) == "" || strings.TrimSpace(step.Next) == "" {
		return fmt.Errorf("flow %s repeat %s must declare timeout and timeout target", flowName, step.Name)
	}
	again := 0
	exits := 0
	defaults := 0
	for _, route := range step.Routes {
		switch route.Role {
		case FlowRouteRoleAgain:
			again++
			if strings.TrimSpace(route.Condition) == "" {
				return fmt.Errorf("flow %s repeat %s again route to %s must define condition", flowName, step.Name, route.Target)
			}
			if strings.TrimSpace(route.Delay) == "" {
				return fmt.Errorf("flow %s repeat %s again route to %s must define after duration", flowName, step.Name, route.Target)
			}
		case FlowRouteRoleExit:
			exits++
			if route.IsDefault {
				defaults++
			} else if strings.TrimSpace(route.Condition) == "" {
				return fmt.Errorf("flow %s repeat %s exit route to %s must define condition or default", flowName, step.Name, route.Target)
			}
		default:
			return fmt.Errorf("flow %s repeat %s route to %s must be again or exit", flowName, step.Name, route.Target)
		}
	}
	if again == 0 {
		return fmt.Errorf("flow %s repeat %s must define at least one again route", flowName, step.Name)
	}
	if exits == 0 {
		return fmt.Errorf("flow %s repeat %s must define at least one exit route", flowName, step.Name)
	}
	if defaults != 1 {
		return fmt.Errorf("flow %s repeat %s must define exactly one default exit", flowName, step.Name)
	}
	return nil
}

func validateEndStep(flowName string, step FlowStep) error {
	switch step.Status {
	case "ok":
		if step.Rollback {
			return fmt.Errorf("flow %s end %s ok must not rollback", flowName, step.Name)
		}
	case "failure", "cancel":
		if step.Next != "" {
			return fmt.Errorf("flow %s end %s %s must not return value", flowName, step.Name, step.Status)
		}
	default:
		return fmt.Errorf("flow %s end %s has unsupported status %s", flowName, step.Name, step.Status)
	}
	return nil
}

func validateLoopRoutes(flowName string, step FlowStep) error {
	defaults := 0
	repeats := 0
	exits := 0
	for _, route := range step.Routes {
		switch route.Role {
		case FlowRouteRoleRepeat:
			repeats++
		case FlowRouteRoleExit:
			exits++
		default:
			return fmt.Errorf("flow %s loop %s route to %s must be repeat or exit", flowName, step.Name, route.Target)
		}
		if route.IsDefault {
			defaults++
			continue
		}
		if strings.TrimSpace(route.Condition) == "" {
			return fmt.Errorf("flow %s loop %s has a non-default route to %s without condition", flowName, step.Name, route.Target)
		}
	}
	if repeats == 0 {
		return fmt.Errorf("flow %s loop %s must define at least one repeat route", flowName, step.Name)
	}
	if exits == 0 {
		return fmt.Errorf("flow %s loop %s must define at least one exit route", flowName, step.Name)
	}
	if defaults != 1 {
		return fmt.Errorf("flow %s loop %s must define exactly one default route", flowName, step.Name)
	}
	return nil
}

func validateParallelRoutes(flowName string, step FlowStep) error {
	if len(step.Routes) < 2 {
		return fmt.Errorf("flow %s parallel %s must define at least two routes", flowName, step.Name)
	}
	targets := map[string]struct{}{}
	for _, route := range step.Routes {
		if route.IsDefault || strings.TrimSpace(route.Condition) != "" {
			return fmt.Errorf("flow %s parallel %s route to %s must use an unconditional arrow route", flowName, step.Name, route.Target)
		}
		if route.Role != "" {
			return fmt.Errorf("flow %s parallel %s route to %s must not use a loop role", flowName, step.Name, route.Target)
		}
		if _, ok := targets[route.Target]; ok {
			return fmt.Errorf("flow %s parallel %s repeats route target %s", flowName, step.Name, route.Target)
		}
		targets[route.Target] = struct{}{}
	}
	return nil
}

func validateInclusiveRoutes(flowName string, step FlowStep) error {
	defaults := 0
	conditionals := 0
	targets := map[string]struct{}{}
	for _, route := range step.Routes {
		if route.Role != "" {
			return fmt.Errorf("flow %s inclusive %s route to %s must not use a loop role", flowName, step.Name, route.Target)
		}
		if _, ok := targets[route.Target]; ok {
			return fmt.Errorf("flow %s inclusive %s repeats route target %s", flowName, step.Name, route.Target)
		}
		targets[route.Target] = struct{}{}
		if route.IsDefault {
			if strings.TrimSpace(route.Condition) != "" {
				return fmt.Errorf("flow %s inclusive %s default route to %s must not define a condition", flowName, step.Name, route.Target)
			}
			defaults++
			continue
		}
		if strings.TrimSpace(route.Condition) == "" {
			return fmt.Errorf("flow %s inclusive %s has a non-default route to %s without condition", flowName, step.Name, route.Target)
		}
		conditionals++
	}
	if defaults != 1 {
		return fmt.Errorf("flow %s inclusive %s must define exactly one default route", flowName, step.Name)
	}
	if conditionals == 0 {
		return fmt.Errorf("flow %s inclusive %s must define at least one conditional route", flowName, step.Name)
	}
	return nil
}

func validateTypeRef(ref TypeRef, types map[string]string, imports map[string]struct{}) error {
	return validateNamedType(ref.Name, types, imports)
}

func validateNamedType(name string, types map[string]string, imports map[string]struct{}) error {
	if name == "" {
		return fmt.Errorf("type is required")
	}
	if isScalarType(name) {
		return nil
	}
	if _, ok := types[name]; ok {
		return nil
	}
	if isQualifiedWithKnownImport(name, imports) {
		return nil
	}
	return fmt.Errorf("unknown type %s", name)
}

func isQualifiedWithKnownImport(name string, imports map[string]struct{}) bool {
	alias, _, ok := SplitQualifiedName(name)
	if !ok {
		return false
	}
	_, known := imports[alias]
	return known
}

func isScalarType(name string) bool {
	switch name {
	case "string", "uuid", "bool", "int", "int32", "int64", "uint", "uint32", "uint64", "float32", "float64", "decimal", "bytes":
		return true
	default:
		return false
	}
}

func addType(types map[string]string, name, kind string) error {
	if name == "" {
		return fmt.Errorf("%s name is required", kind)
	}
	if previous := types[name]; previous != "" {
		return fmt.Errorf("%s %s conflicts with %s", kind, name, previous)
	}
	types[name] = kind
	return nil
}
