package orqcontract

import (
	"fmt"
	"strings"
)

type CompatibilityError struct {
	Violations []string
}

func (e *CompatibilityError) Error() string {
	if len(e.Violations) == 0 {
		return "contract is not backward compatible"
	}
	return "contract is not backward compatible:\n- " + strings.Join(e.Violations, "\n- ")
}

func CheckCompatibility(oldDoc, newDoc *Document) error {
	var violations []string
	add := func(format string, args ...any) {
		violations = append(violations, fmt.Sprintf(format, args...))
	}

	if oldDoc.Syntax != newDoc.Syntax {
		add("syntax changed from %q to %q", oldDoc.Syntax, newDoc.Syntax)
	}
	if oldDoc.Package != newDoc.Package {
		add("package changed from %q to %q", oldDoc.Package, newDoc.Package)
	}
	if oldDoc.Options["go_package"] != newDoc.Options["go_package"] {
		add("go_package changed from %q to %q", oldDoc.Options["go_package"], newDoc.Options["go_package"])
	}

	checkBackends(oldDoc, newDoc, add)
	checkAliases(oldDoc, newDoc, add)
	checkStructs(oldDoc, newDoc, add)
	checkEnums(oldDoc, newDoc, add)
	checkReceivers(oldDoc, newDoc, add)
	checkCubes(oldDoc, newDoc, add)
	checkTasks(oldDoc, newDoc, add)
	checkFlows(oldDoc, newDoc, add)

	if len(violations) > 0 {
		return &CompatibilityError{Violations: violations}
	}
	return nil
}

func checkBackends(oldDoc, newDoc *Document, add func(string, ...any)) {
	if !oldDoc.Backends.Declared {
		return
	}
	if !newDoc.Backends.Declared {
		add("backends block was removed")
		return
	}
	newBackends := map[string]Backend{}
	for _, backend := range newDoc.Backends.Entries {
		newBackends[backend.Name] = backend
	}
	newSourceOwners := backendSourceOwners(newDoc.Backends)
	for _, oldBackend := range oldDoc.Backends.Entries {
		if _, ok := newBackends[oldBackend.Name]; !ok {
			add("backend %s was removed or renamed", oldBackend.Name)
			continue
		}
		for _, source := range oldBackend.Sources {
			newOwner, ok := newSourceOwners[source]
			if !ok {
				add("backend %s source alias %s was removed", oldBackend.Name, source)
				continue
			}
			if newOwner != oldBackend.Name {
				add("backend source alias %s remapped from %s to %s", source, oldBackend.Name, newOwner)
			}
		}
	}
	if oldDefault, newDefault := DefaultBackend(oldDoc), DefaultBackend(newDoc); oldDefault != newDefault {
		add("default backend changed from %s to %s", oldDefault, newDefault)
	}
}

func backendSourceOwners(config BackendConfig) map[string]string {
	owners := map[string]string{}
	for _, backend := range config.Entries {
		for _, source := range backend.Sources {
			owners[source] = backend.Name
		}
	}
	return owners
}

func checkAliases(oldDoc, newDoc *Document, add func(string, ...any)) {
	newAliases := map[string]Alias{}
	for _, alias := range newDoc.Aliases {
		newAliases[alias.Name] = alias
	}
	for _, alias := range oldDoc.Aliases {
		newAlias, ok := newAliases[alias.Name]
		if !ok {
			add("alias %s was removed or renamed", alias.Name)
			continue
		}
		if alias.TargetType.Name != newAlias.TargetType.Name || alias.TargetType.Repeated != newAlias.TargetType.Repeated {
			add("alias %s target changed from %s to %s", alias.Name, typeRefString(alias.TargetType), typeRefString(newAlias.TargetType))
		}
	}
}

func typeRefString(ref TypeRef) string {
	if ref.Repeated {
		return ref.Name + "[]"
	}
	return ref.Name
}

func checkStructs(oldDoc, newDoc *Document, add func(string, ...any)) {
	newStructs := map[string]Struct{}
	for _, st := range newDoc.Structs {
		newStructs[structKey(st)] = st
	}
	for _, oldStruct := range oldDoc.Structs {
		newStruct, ok := newStructs[structKey(oldStruct)]
		if !ok {
			add("%s %s was removed or renamed", oldStruct.Kind, oldStruct.Name)
			continue
		}
		checkFields(oldStruct, newStruct, add)
	}
}

func checkFields(oldStruct, newStruct Struct, add func(string, ...any)) {
	newFields := map[int]Field{}
	for _, field := range newStruct.Fields {
		if field.Tag <= 0 {
			add("%s %s field %s uses non-positive tag %d", newStruct.Kind, newStruct.Name, field.Name, field.Tag)
		}
		newFields[field.Tag] = field
	}
	for _, oldField := range oldStruct.Fields {
		newField, ok := newFields[oldField.Tag]
		if !ok {
			add("%s %s field %s tag %d was removed", oldStruct.Kind, oldStruct.Name, oldField.Name, oldField.Tag)
			continue
		}
		if oldField.Name != newField.Name {
			add("%s %s field tag %d changed name from %s to %s", oldStruct.Kind, oldStruct.Name, oldField.Tag, oldField.Name, newField.Name)
		}
		if oldField.Type.Name != newField.Type.Name {
			add("%s %s field %s tag %d changed type from %s to %s", oldStruct.Kind, oldStruct.Name, oldField.Name, oldField.Tag, oldField.Type.Name, newField.Type.Name)
		}
		if oldField.Type.Repeated != newField.Type.Repeated {
			add("%s %s field %s tag %d changed repeated from %t to %t", oldStruct.Kind, oldStruct.Name, oldField.Name, oldField.Tag, oldField.Type.Repeated, newField.Type.Repeated)
		}
	}
}

func checkEnums(oldDoc, newDoc *Document, add func(string, ...any)) {
	newEnums := map[string]Enum{}
	for _, enum := range newDoc.Enums {
		newEnums[enum.Name] = enum
	}
	for _, oldEnum := range oldDoc.Enums {
		newEnum, ok := newEnums[oldEnum.Name]
		if !ok {
			add("enum %s was removed or renamed", oldEnum.Name)
			continue
		}
		checkEnumValues(oldEnum, newEnum, add)
	}
}

func checkEnumValues(oldEnum, newEnum Enum, add func(string, ...any)) {
	newByName := map[string]EnumValue{}
	newByValue := map[int]EnumValue{}
	for _, value := range newEnum.Values {
		newByName[value.Name] = value
		newByValue[value.Value] = value
	}
	for _, oldValue := range oldEnum.Values {
		newValue, ok := newByName[oldValue.Name]
		if !ok {
			add("enum %s value %s was removed or renamed", oldEnum.Name, oldValue.Name)
		} else if oldValue.Value != newValue.Value {
			add("enum %s value %s changed number from %d to %d", oldEnum.Name, oldValue.Name, oldValue.Value, newValue.Value)
		}
		if byNumber, ok := newByValue[oldValue.Value]; ok && byNumber.Name != oldValue.Name {
			add("enum %s number %d changed name from %s to %s", oldEnum.Name, oldValue.Value, oldValue.Name, byNumber.Name)
		}
	}
}

func checkReceivers(oldDoc, newDoc *Document, add func(string, ...any)) {
	newReceivers := map[string]Receiver{}
	for _, receiver := range newDoc.Receivers {
		newReceivers[receiver.Name] = receiver
	}
	for _, oldReceiver := range oldDoc.Receivers {
		newReceiver, ok := newReceivers[oldReceiver.Name]
		if !ok {
			add("receiver %s was removed or renamed", oldReceiver.Name)
			continue
		}
		if oldReceiver.Accepts != newReceiver.Accepts {
			add("receiver %s accepts changed from %s to %s", oldReceiver.Name, oldReceiver.Accepts, newReceiver.Accepts)
		}
		if oldReceiver.Returns != newReceiver.Returns {
			add("receiver %s returns changed from %s to %s", oldReceiver.Name, oldReceiver.Returns, newReceiver.Returns)
		}
		if oldBackend, newBackend := ResolveBackend(oldDoc, oldReceiver.Backend), ResolveBackend(newDoc, newReceiver.Backend); oldBackend != newBackend {
			add("receiver %s backend changed from %s to %s", oldReceiver.Name, oldBackend, newBackend)
		}
	}
}

func checkCubes(oldDoc, newDoc *Document, add func(string, ...any)) {
	newCubes := map[string]Cube{}
	for _, cube := range newDoc.Cubes {
		newCubes[cube.Name] = cube
	}
	for _, oldCube := range oldDoc.Cubes {
		newCube, ok := newCubes[oldCube.Name]
		if !ok {
			add("cube %s was removed or renamed", oldCube.Name)
			continue
		}
		if oldCube.Input != newCube.Input {
			add("cube %s input changed from %s to %s", oldCube.Name, oldCube.Input, newCube.Input)
		}
		if oldCube.Output != newCube.Output {
			add("cube %s output changed from %s to %s", oldCube.Name, oldCube.Output, newCube.Output)
		}
		if oldBackend, newBackend := ResolveBackend(oldDoc, oldCube.Backend), ResolveBackend(newDoc, newCube.Backend); oldBackend != newBackend {
			add("cube %s backend changed from %s to %s", oldCube.Name, oldBackend, newBackend)
		}
	}
}

func checkTasks(oldDoc, newDoc *Document, add func(string, ...any)) {
	newTasks := map[string]Task{}
	for _, task := range newDoc.Tasks {
		newTasks[task.Name] = task
	}
	for _, oldTask := range oldDoc.Tasks {
		newTask, ok := newTasks[oldTask.Name]
		if !ok {
			add("task %s was removed or renamed", oldTask.Name)
			continue
		}
		if oldTask.Input != newTask.Input {
			add("task %s input changed from %s to %s", oldTask.Name, oldTask.Input, newTask.Input)
		}
		if oldTask.Output != newTask.Output {
			add("task %s output changed from %s to %s", oldTask.Name, oldTask.Output, newTask.Output)
		}
		if oldBackend, newBackend := ResolveBackend(oldDoc, oldTask.Backend), ResolveBackend(newDoc, newTask.Backend); oldBackend != newBackend {
			add("task %s backend changed from %s to %s", oldTask.Name, oldBackend, newBackend)
		}
	}
}

func checkFlows(oldDoc, newDoc *Document, add func(string, ...any)) {
	newFlows := map[string]Flow{}
	for _, flow := range newDoc.Flows {
		newFlows[flow.Name] = flow
	}
	for _, oldFlow := range oldDoc.Flows {
		newFlow, ok := newFlows[oldFlow.Name]
		if !ok {
			add("flow %s was removed or renamed", oldFlow.Name)
			continue
		}
		if oldFlow.Receiver != newFlow.Receiver {
			add("flow %s receive changed from %s to %s", oldFlow.Name, oldFlow.Receiver, newFlow.Receiver)
		}
		checkFlowSteps(oldFlow, newFlow, add)
	}
}

func checkFlowSteps(oldFlow, newFlow Flow, add func(string, ...any)) {
	newSteps := map[string]FlowStep{}
	for _, step := range newFlow.Steps {
		newSteps[step.Name] = step
	}
	for _, oldStep := range oldFlow.Steps {
		newStep, ok := newSteps[oldStep.Name]
		if !ok {
			add("flow %s step %s was removed or renamed", oldFlow.Name, oldStep.Name)
			continue
		}
		if oldStep.Cube != newStep.Cube {
			add("flow %s step %s changed cube from %s to %s", oldFlow.Name, oldStep.Name, oldStep.Cube, newStep.Cube)
		}
		if oldStep.Kind != "" && newStep.Kind != "" && oldStep.Kind != newStep.Kind {
			add("flow %s step %s changed kind from %s to %s", oldFlow.Name, oldStep.Name, oldStep.Kind, newStep.Kind)
		}
		if oldStep.Receiver != newStep.Receiver {
			add("flow %s step %s changed receiver from %s to %s", oldFlow.Name, oldStep.Name, oldStep.Receiver, newStep.Receiver)
		}
	}
}

func structKey(st Struct) string {
	return string(st.Kind) + ":" + st.Name
}
