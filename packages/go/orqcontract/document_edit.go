package orqcontract

// RewriteQualifiedReferences rewrites alias-qualified symbol references inside a
// root document after import alias changes.
func RewriteQualifiedReferences(doc *Document, aliases map[string]string) {
	if doc == nil || len(aliases) == 0 {
		return
	}

	for index := range doc.Aliases {
		doc.Aliases[index].TargetType = rewriteTypeRefAlias(doc.Aliases[index].TargetType, aliases)
	}
	for index := range doc.Structs {
		for fieldIndex := range doc.Structs[index].Fields {
			doc.Structs[index].Fields[fieldIndex].Type = rewriteTypeRefAlias(doc.Structs[index].Fields[fieldIndex].Type, aliases)
		}
	}
	for index := range doc.Receivers {
		doc.Receivers[index].Accepts = rewriteQualifiedAlias(doc.Receivers[index].Accepts, aliases)
		doc.Receivers[index].Returns = rewriteQualifiedAlias(doc.Receivers[index].Returns, aliases)
		for emitIndex := range doc.Receivers[index].Emits {
			doc.Receivers[index].Emits[emitIndex] = rewriteQualifiedAlias(doc.Receivers[index].Emits[emitIndex], aliases)
		}
	}
	for index := range doc.Cubes {
		doc.Cubes[index].Input = rewriteQualifiedAlias(doc.Cubes[index].Input, aliases)
		doc.Cubes[index].Output = rewriteQualifiedAlias(doc.Cubes[index].Output, aliases)
	}
	for index := range doc.Flows {
		doc.Flows[index].Receiver = rewriteQualifiedAlias(doc.Flows[index].Receiver, aliases)
		doc.Flows[index].Returns = rewriteQualifiedAlias(doc.Flows[index].Returns, aliases)
		for stepIndex := range doc.Flows[index].Steps {
			doc.Flows[index].Steps[stepIndex].Cube = rewriteQualifiedAlias(doc.Flows[index].Steps[stepIndex].Cube, aliases)
			doc.Flows[index].Steps[stepIndex].Receiver = rewriteQualifiedAlias(doc.Flows[index].Steps[stepIndex].Receiver, aliases)
		}
	}
}

func rewriteTypeRefAlias(ref TypeRef, aliases map[string]string) TypeRef {
	ref.Name = rewriteQualifiedAlias(ref.Name, aliases)
	return ref
}

func rewriteQualifiedAlias(name string, aliases map[string]string) string {
	alias, symbol, ok := SplitQualifiedName(name)
	if !ok {
		return name
	}
	nextAlias, ok := aliases[alias]
	if !ok || nextAlias == "" || nextAlias == alias {
		return name
	}
	return nextAlias + "." + symbol
}
