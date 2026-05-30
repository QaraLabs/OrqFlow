package orqcontract

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func ParseFile(path string) (*Document, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseBytes(raw)
}

func ParseBytes(raw []byte) (*Document, error) {
	doc := &Document{Options: map[string]string{}}
	raw = stripBlockComments(raw)
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	seenContractDeclarations := false
	for lineNo := 1; scanner.Scan(); lineNo++ {
		line := strings.TrimSpace(stripComment(scanner.Text()))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "syntax") {
			value, err := parseAssignment(line, "syntax")
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", lineNo, err)
			}
			doc.Syntax = value
			continue
		}
		if strings.HasPrefix(line, "package") {
			doc.Package = strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(line, "package")), ";")
			continue
		}
		if strings.HasPrefix(line, "option") {
			name, value, err := parseOption(line)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", lineNo, err)
			}
			doc.Options[name] = value
			continue
		}
		if strings.HasPrefix(line, "import ") {
			item, err := parseImport(line)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", lineNo, err)
			}
			doc.Imports = append(doc.Imports, item)
			continue
		}
		kind, name, err := parseBlockHeader(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNo, err)
		}
		if kind == KeywordBackends && seenContractDeclarations {
			return nil, fmt.Errorf("line %d: backends must be declared before contract declarations", lineNo)
		}
		if kind == "alias" {
			if err := applyBlock(doc, kind, name, nil); err != nil {
				return nil, fmt.Errorf("line %d: %w", lineNo, err)
			}
			seenContractDeclarations = true
			continue
		}
		body, endLine, err := collectBody(scanner, lineNo)
		if err != nil {
			return nil, err
		}
		lineNo = endLine
		if err := applyBlock(doc, kind, name, body); err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNo, err)
		}
		if kind != KeywordBackends {
			seenContractDeclarations = true
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return doc, nil
}

func stripBlockComments(raw []byte) []byte {
	var out bytes.Buffer
	inString := false
	inBlock := false
	for i := 0; i < len(raw); i++ {
		if inBlock {
			if raw[i] == '\n' {
				out.WriteByte('\n')
			}
			if raw[i] == '*' && i+1 < len(raw) && raw[i+1] == '/' {
				inBlock = false
				i++
			}
			continue
		}
		if raw[i] == '"' && (i == 0 || raw[i-1] != '\\') {
			inString = !inString
		}
		if !inString && raw[i] == '/' && i+1 < len(raw) && raw[i+1] == '*' {
			inBlock = true
			i++
			continue
		}
		out.WriteByte(raw[i])
	}
	return out.Bytes()
}

func stripComment(line string) string {
	inString := false
	for i := 0; i < len(line)-1; i++ {
		if line[i] == '"' && (i == 0 || line[i-1] != '\\') {
			inString = !inString
		}
		if !inString && line[i] == '/' && line[i+1] == '/' {
			return line[:i]
		}
	}
	return line
}

func parseAssignment(line string, keyword string) (string, error) {
	line = strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(line, keyword)), ";")
	parts := strings.SplitN(line, "=", 2)
	if len(parts) != 2 {
		return "", fmt.Errorf("%s must use '%s = <value>'", keyword, keyword)
	}
	return strings.Trim(strings.TrimSpace(parts[1]), "\""), nil
}

func parseOption(line string) (string, string, error) {
	line = strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(line, "option")), ";")
	parts := strings.SplitN(line, "=", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("option must use 'option <name> = <value>'")
	}
	return strings.TrimSpace(parts[0]), strings.Trim(strings.TrimSpace(parts[1]), "\""), nil
}

func parseImport(line string) (Import, error) {
	line = strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(line, "import ")), ";")
	if !strings.HasPrefix(line, `"`) {
		return Import{}, fmt.Errorf("import path must be quoted")
	}
	end := strings.Index(line[1:], `"`)
	if end < 0 {
		return Import{}, fmt.Errorf("import path must be quoted")
	}
	path := line[1 : end+1]
	alias := strings.TrimSpace(line[end+2:])
	if path == "" || alias == "" {
		return Import{}, fmt.Errorf("import must use import \"path\" alias")
	}
	if strings.Contains(alias, " ") || strings.Contains(alias, "\t") {
		return Import{}, fmt.Errorf("import alias must be a single identifier")
	}
	return Import{Path: path, Alias: alias}, nil
}

func parseBlockHeader(line string) (string, string, error) {
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "type") && strings.Contains(line, "=") {
		return "alias", strings.TrimSpace(strings.TrimPrefix(line, "type")), nil
	}
	if !strings.HasSuffix(line, "{") {
		return "", "", statementError("top-level", line, TopLevelKeywords(), "use '<kind> <Name> {' for declarations such as receiver, cube, flow, or layout")
	}
	line = strings.TrimSpace(strings.TrimSuffix(line, "{"))
	parts := strings.Fields(line)
	if len(parts) == 1 && parts[0] == KeywordBackends {
		return KeywordBackends, "", nil
	}
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid block header %q; use '<kind> <Name> {'", line)
	}
	switch {
	case IsTopLevelBlockKeyword(parts[0]):
		return parts[0], parts[1], nil
	default:
		return "", "", statementError("top-level", parts[0], TopLevelKeywords(), "use one of backends, entity, type, event, command, enum, receiver, cube, flow, or layout")
	}
}

func collectBody(scanner *bufio.Scanner, startLine int) ([]string, int, error) {
	var body []string
	lineNo := startLine
	depth := 1
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(stripComment(scanner.Text()))
		if line == "" {
			continue
		}
		depth += strings.Count(line, "{")
		depth -= strings.Count(line, "}")
		if depth == 0 {
			return body, lineNo, nil
		}
		body = append(body, line)
	}
	return nil, lineNo, fmt.Errorf("line %d: unterminated block", startLine)
}

func applyBlock(doc *Document, kind, name string, body []string) error {
	switch kind {
	case "alias":
		alias, err := parseAlias(name)
		if err != nil {
			return err
		}
		doc.Aliases = append(doc.Aliases, alias)
	case KeywordBackends:
		backends, err := parseBackends(body)
		if err != nil {
			return err
		}
		if doc.Backends.Declared {
			return fmt.Errorf("backends block is declared more than once")
		}
		doc.Backends = backends
	case "entity", "type", "event", "command":
		st, err := parseStruct(StructKind(kind), name, body)
		if err != nil {
			return err
		}
		doc.Structs = append(doc.Structs, st)
	case "enum":
		enum, err := parseEnum(name, body)
		if err != nil {
			return err
		}
		doc.Enums = append(doc.Enums, enum)
	case "receiver":
		receiver, err := parseReceiver(name, body)
		if err != nil {
			return err
		}
		doc.Receivers = append(doc.Receivers, receiver)
	case "cube":
		cube, err := parseCube(name, body)
		if err != nil {
			return err
		}
		doc.Cubes = append(doc.Cubes, cube)
	case "task":
		task, err := parseTask(name, body)
		if err != nil {
			return err
		}
		doc.Tasks = append(doc.Tasks, task)
	case "flow":
		flow, err := parseFlow(name, body)
		if err != nil {
			return err
		}
		doc.Flows = append(doc.Flows, flow)
	case "layout":
		layout, err := parseLayout(name, body)
		if err != nil {
			return err
		}
		doc.Layouts = append(doc.Layouts, layout)
	}
	return nil
}

func parseBackends(body []string) (BackendConfig, error) {
	config := BackendConfig{Declared: true}
	for _, line := range body {
		line = strings.TrimSuffix(line, ";")
		attrs := parseAttributes(line)
		name := stripAttributes(line)
		if name == "" {
			return BackendConfig{}, fmt.Errorf("backend name is required")
		}
		backend := Backend{}
		if left, right, ok := strings.Cut(name, "="); ok {
			backend.Name = strings.TrimSpace(left)
			backend.Sources = parseBackendSources(right)
			if backend.Name == "" || len(backend.Sources) == 0 {
				return BackendConfig{}, fmt.Errorf("backend mapping %q must use '<local> = <imported>[, <imported>...]'", line)
			}
		} else {
			backend.Name = strings.TrimSpace(name)
		}
		if strings.ContainsAny(backend.Name, " \t") || hasInvalidBackendSourceSpacing(backend.Sources) {
			return BackendConfig{}, fmt.Errorf("backend declaration %q must be a name or '<local> = <imported>[, <imported>...]' with optional @default", line)
		}
		for _, attr := range attrs {
			if strings.TrimSpace(attr) != KeywordDefault {
				return BackendConfig{}, fmt.Errorf("backend %s uses unsupported attribute @%s", backend.Name, attr)
			}
			backend.Default = true
		}
		config.Entries = append(config.Entries, backend)
	}
	return config, nil
}

func parseBackendSources(value string) []string {
	parts := strings.Split(value, ",")
	sources := make([]string, 0, len(parts))
	for _, part := range parts {
		source := strings.TrimSpace(part)
		if source != "" {
			sources = append(sources, source)
		}
	}
	return sources
}

func hasInvalidBackendSourceSpacing(sources []string) bool {
	for _, source := range sources {
		if strings.ContainsAny(source, " \t") {
			return true
		}
	}
	return false
}

func parseAlias(line string) (Alias, error) {
	line = strings.TrimSuffix(line, ";")
	parts := strings.SplitN(line, "=", 2)
	if len(parts) != 2 {
		return Alias{}, fmt.Errorf("invalid type alias")
	}
	return Alias{Name: strings.TrimSpace(parts[0]), TargetType: parseTypeRef(stripAttributes(parts[1]))}, nil
}

func parseStruct(kind StructKind, name string, body []string) (Struct, error) {
	st := Struct{Kind: kind, Name: name}
	for _, line := range body {
		line = strings.TrimSuffix(line, ";")
		if deprecated, ok, err := parseDeprecatedLine(line); ok || err != nil {
			if err != nil {
				return Struct{}, err
			}
			st.Deprecated = deprecated
			continue
		}
		if strings.HasPrefix(line, "relation ") {
			relation, err := parseRelation(strings.TrimSpace(strings.TrimPrefix(line, "relation ")))
			if err != nil {
				return Struct{}, err
			}
			st.Relations = append(st.Relations, relation)
			continue
		}
		field, err := parseField(line)
		if err != nil {
			return Struct{}, err
		}
		st.Fields = append(st.Fields, field)
	}
	return st, nil
}

func parseField(line string) (Field, error) {
	attrs := parseAttributes(line)
	line = stripAttributes(line)
	parts := strings.SplitN(line, ":", 2)
	if len(parts) != 2 {
		return Field{}, fmt.Errorf("invalid field %q", line)
	}
	name := strings.TrimSpace(parts[0])
	typed := strings.SplitN(parts[1], "=", 2)
	if len(typed) != 2 {
		return Field{}, fmt.Errorf("field %s must have numeric tag", name)
	}
	tag, err := strconv.Atoi(strings.TrimSpace(typed[1]))
	if err != nil {
		return Field{}, fmt.Errorf("field %s has invalid tag: %w", name, err)
	}
	return Field{Name: name, Type: parseTypeRef(typed[0]), Tag: tag, Attributes: attrs, Deprecated: deprecatedReason(attrs)}, nil
}

func parseRelation(line string) (Relation, error) {
	parts := strings.SplitN(line, " by ", 2)
	if len(parts) != 2 {
		return Relation{}, fmt.Errorf("relation must contain by")
	}
	left := strings.SplitN(parts[0], ":", 2)
	if len(left) != 2 {
		return Relation{}, fmt.Errorf("relation must have name and target")
	}
	join := strings.SplitN(parts[1], " -> ", 2)
	if len(join) != 2 {
		return Relation{}, fmt.Errorf("relation must contain ->")
	}
	remote := strings.SplitN(strings.TrimSpace(join[1]), ".", 2)
	if len(remote) != 2 {
		return Relation{}, fmt.Errorf("relation remote side must be Type.field")
	}
	return Relation{
		Name:        strings.TrimSpace(left[0]),
		Target:      parseTypeRef(left[1]),
		LocalField:  strings.TrimSpace(join[0]),
		RemoteType:  strings.TrimSpace(remote[0]),
		RemoteField: strings.TrimSpace(remote[1]),
	}, nil
}

func parseEnum(name string, body []string) (Enum, error) {
	enum := Enum{Name: name}
	for _, line := range body {
		line = strings.TrimSuffix(line, ";")
		if deprecated, ok, err := parseDeprecatedLine(line); ok || err != nil {
			if err != nil {
				return Enum{}, err
			}
			enum.Deprecated = deprecated
			continue
		}
		attrs := parseAttributes(line)
		line = stripAttributes(line)
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			return Enum{}, fmt.Errorf("invalid enum value %q", line)
		}
		value, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil {
			return Enum{}, err
		}
		enum.Values = append(enum.Values, EnumValue{Name: strings.TrimSpace(parts[0]), Value: value, Deprecated: deprecatedReason(attrs)})
	}
	return enum, nil
}

func parseReceiver(name string, body []string) (Receiver, error) {
	receiver := Receiver{Name: name}
	for _, line := range body {
		line = strings.TrimSuffix(line, ";")
		switch {
		case strings.HasPrefix(line, "@deprecated"):
			deprecated, _, err := parseDeprecatedLine(line)
			if err != nil {
				return Receiver{}, err
			}
			receiver.Deprecated = deprecated
		case strings.HasPrefix(line, "accepts "):
			receiver.Accepts = strings.TrimSpace(strings.TrimPrefix(line, "accepts "))
		case strings.HasPrefix(line, "returns "):
			receiver.Returns = strings.TrimSpace(strings.TrimPrefix(line, "returns "))
		case strings.HasPrefix(line, "backend"):
			value, err := parseAssignment(line, "backend")
			if err != nil {
				return Receiver{}, err
			}
			if value == "" {
				return Receiver{}, fmt.Errorf("receiver %s backend is required when declared", name)
			}
			receiver.Backend = value
		case strings.HasPrefix(line, "emits "):
			receiver.Emits = append(receiver.Emits, strings.TrimSpace(strings.TrimPrefix(line, "emits ")))
		case strings.HasPrefix(line, "idempotency_key"):
			value, err := parseAssignment(line, "idempotency_key")
			if err != nil {
				return Receiver{}, err
			}
			receiver.IdempotencyKey = value
		case strings.HasPrefix(line, "timeout"):
			value, err := parseAssignment(line, "timeout")
			if err != nil {
				return Receiver{}, err
			}
			receiver.Timeout = value
		default:
			return Receiver{}, statementError("receiver", line, ReceiverFieldKeywords(), "receiver blocks support accepts, returns, backend, emits, idempotency_key, timeout, and @deprecated")
		}
	}
	return receiver, nil
}

func parseCube(name string, body []string) (Cube, error) {
	cube := Cube{Name: name}
	for index := 0; index < len(body); index++ {
		line := body[index]
		line = strings.TrimSuffix(line, ";")
		switch {
		case strings.HasPrefix(line, "@deprecated"):
			deprecated, _, err := parseDeprecatedLine(line)
			if err != nil {
				return Cube{}, err
			}
			cube.Deprecated = deprecated
		case strings.HasPrefix(line, "input "):
			cube.Input = strings.TrimSpace(strings.TrimPrefix(line, "input "))
		case strings.HasPrefix(line, "output "):
			cube.Output = strings.TrimSpace(strings.TrimPrefix(line, "output "))
		case strings.HasPrefix(line, "backend"):
			value, err := parseAssignment(line, "backend")
			if err != nil {
				return Cube{}, err
			}
			if value == "" {
				return Cube{}, fmt.Errorf("cube %s backend is required when declared", name)
			}
			cube.Backend = value
		case strings.HasPrefix(line, "undo "):
			cube.Undo = strings.TrimSpace(strings.TrimPrefix(line, "undo "))
		case strings.HasPrefix(line, "error "):
			cube.Errors = append(cube.Errors, strings.TrimSpace(strings.TrimPrefix(line, "error ")))
		case strings.HasPrefix(line, "on_error "):
			route, err := parseErrorRoute(strings.TrimSpace(strings.TrimPrefix(line, "on_error ")))
			if err != nil {
				return Cube{}, fmt.Errorf("cube %s: %w", name, err)
			}
			cube.OnErrors = append(cube.OnErrors, route)
		case strings.HasPrefix(line, "on_fail "):
			target := strings.TrimSpace(strings.TrimPrefix(line, "on_fail "))
			target = strings.TrimSpace(strings.TrimPrefix(target, "->"))
			if target == "" {
				return Cube{}, fmt.Errorf("cube %s on_fail target is required", name)
			}
			cube.OnFail = target
		case line == "retry {":
			retry, nextIndex, err := parseRetryPolicy(body, index)
			if err != nil {
				return Cube{}, err
			}
			cube.Retry = retry
			index = nextIndex
		default:
			return Cube{}, statementError("cube", line, CubeFieldKeywords(), "cube blocks support input, output, backend, error, on_error, on_fail, retry, and @deprecated")
		}
	}
	return cube, nil
}

func parseTask(name string, body []string) (Task, error) {
	task := Task{Name: name}
	for _, line := range body {
		line = strings.TrimSuffix(line, ";")
		switch {
		case strings.HasPrefix(line, "@deprecated"):
			deprecated, _, err := parseDeprecatedLine(line)
			if err != nil {
				return Task{}, err
			}
			task.Deprecated = deprecated
		case strings.HasPrefix(line, "input "):
			task.Input = strings.TrimSpace(strings.TrimPrefix(line, "input "))
		case strings.HasPrefix(line, "output "):
			task.Output = strings.TrimSpace(strings.TrimPrefix(line, "output "))
		case strings.HasPrefix(line, "backend"):
			value, err := parseAssignment(line, "backend")
			if err != nil {
				return Task{}, err
			}
			if value == "" {
				return Task{}, fmt.Errorf("task %s backend is required when declared", name)
			}
			task.Backend = value
		case strings.HasPrefix(line, "timeout"):
			value, err := parseAssignment(line, "timeout")
			if err != nil {
				return Task{}, err
			}
			task.Timeout = value
		default:
			return Task{}, statementError("task", line, TaskFieldKeywords(), "task blocks support input, output, backend, timeout, and @deprecated")
		}
	}
	return task, nil
}

func parseErrorRoute(line string) (ErrorRoute, error) {
	errorName, target, ok := strings.Cut(line, "->")
	if !ok {
		return ErrorRoute{}, fmt.Errorf("on_error must use '<error> -> <target>'")
	}
	errorName = strings.TrimSpace(errorName)
	target = strings.TrimSpace(target)
	if errorName == "" || target == "" {
		return ErrorRoute{}, fmt.Errorf("on_error must include error and target")
	}
	return ErrorRoute{Error: errorName, Target: target}, nil
}

func parseRetryPolicy(body []string, index int) (*RetryPolicy, int, error) {
	policy := &RetryPolicy{}
	nextIndex, err := traverseNestedBlock(body, index, "retry policy", func(line string) error {
		switch {
		case strings.HasPrefix(line, "max_attempts"):
			value, err := parseAssignment(line, "max_attempts")
			if err != nil {
				return err
			}
			attempts, err := strconv.Atoi(value)
			if err != nil {
				return fmt.Errorf("retry max_attempts must be numeric: %w", err)
			}
			policy.MaxAttempts = attempts
		case strings.HasPrefix(line, "backoff"):
			value, err := parseAssignment(line, "backoff")
			if err != nil {
				return err
			}
			policy.Backoff = value
		default:
			return statementError("retry", line, RetryFieldKeywords(), "retry blocks support max_attempts and backoff")
		}
		return nil
	})
	if err != nil {
		return nil, nextIndex, err
	}
	return policy, nextIndex, nil
}

func parseFlow(name string, body []string) (Flow, error) {
	flow := Flow{Name: name}
	for index := 0; index < len(body); index++ {
		line := body[index]
		line = strings.TrimSuffix(line, ";")
		switch {
		case strings.HasPrefix(line, "@deprecated"):
			deprecated, _, err := parseDeprecatedLine(line)
			if err != nil {
				return Flow{}, err
			}
			flow.Deprecated = deprecated
		case strings.HasPrefix(line, "start "):
			step, err := parseStartFlowStep(line)
			if err != nil {
				return Flow{}, err
			}
			flow.Receiver = step.Receiver
			flow.Steps = append(flow.Steps, step)
		case strings.HasPrefix(line, "call "):
			step, nextIndex, err := parseCallFlowStep(body, index)
			if err != nil {
				return Flow{}, err
			}
			flow.Steps = append(flow.Steps, step)
			index = nextIndex
		case strings.HasPrefix(line, "wait "):
			step, err := parseWaitFlowStep(line)
			if err != nil {
				return Flow{}, err
			}
			flow.Steps = append(flow.Steps, step)
		case strings.HasPrefix(line, "choose "):
			step, nextIndex, err := parseChooseFlowStep(body, index)
			if err != nil {
				return Flow{}, err
			}
			flow.Steps = append(flow.Steps, step)
			index = nextIndex
		case strings.HasPrefix(line, "fork "):
			step, nextIndex, err := parseRouteGatewayFlowStep(body, index, KeywordFork, FlowStepKindFork)
			if err != nil {
				return Flow{}, err
			}
			flow.Steps = append(flow.Steps, step)
			index = nextIndex
		case strings.HasPrefix(line, "join "):
			step, nextIndex, err := parseJoinFlowStep(body, index)
			if err != nil {
				return Flow{}, err
			}
			flow.Steps = append(flow.Steps, step)
			index = nextIndex
		case strings.HasPrefix(line, "race "):
			step, nextIndex, err := parseRaceFlowStep(body, index)
			if err != nil {
				return Flow{}, err
			}
			flow.Steps = append(flow.Steps, step)
			index = nextIndex
		case strings.HasPrefix(line, "repeat "):
			step, nextIndex, err := parseRepeatFlowStep(body, index)
			if err != nil {
				return Flow{}, err
			}
			flow.Steps = append(flow.Steps, step)
			index = nextIndex
		case strings.HasPrefix(line, "end "):
			step, err := parseEndFlowStep(line)
			if err != nil {
				return Flow{}, err
			}
			flow.Steps = append(flow.Steps, step)
		case strings.HasPrefix(line, "receive "):
			step, receiver, err := parseLinearFlowStep(FlowStepKindReceive, line)
			if err != nil {
				return Flow{}, err
			}
			if receiver != "" {
				flow.Receiver = receiver
				continue
			}
			flow.Steps = append(flow.Steps, step)
		case strings.HasPrefix(line, "step "):
			step, _, err := parseLinearFlowStep(FlowStepKindService, line)
			if err != nil {
				return Flow{}, err
			}
			flow.Steps = append(flow.Steps, step)
		case strings.HasPrefix(line, "task "):
			step, err := parseTaskFlowStep(line)
			if err != nil {
				return Flow{}, err
			}
			flow.Steps = append(flow.Steps, step)
		case strings.HasPrefix(line, "timer "):
			step, _, err := parseLinearFlowStep(FlowStepKindTimer, line)
			if err != nil {
				return Flow{}, err
			}
			flow.Steps = append(flow.Steps, step)
		case strings.HasPrefix(line, "kill "):
			killLine, color := parseFlowColor(strings.TrimSpace(strings.TrimPrefix(line, "kill ")))
			flow.Steps = append(flow.Steps, FlowStep{Name: strings.TrimSpace(killLine), Kind: FlowStepKindKill, Color: color})
		case strings.HasPrefix(line, "finish "):
			finishLine, color := parseFlowColor(strings.TrimSpace(strings.TrimPrefix(line, "finish ")))
			flow.Steps = append(flow.Steps, FlowStep{Name: strings.TrimSpace(finishLine), Kind: FlowStepKindFinish, Color: color})
		case strings.HasPrefix(line, "exclusive "):
			step, nextIndex, err := parseExclusiveFlowStep(body, index)
			if err != nil {
				return Flow{}, err
			}
			flow.Steps = append(flow.Steps, step)
			index = nextIndex
		case strings.HasPrefix(line, "if "):
			step, nextIndex, err := parseIfFlowStep(body, index)
			if err != nil {
				return Flow{}, err
			}
			flow.Steps = append(flow.Steps, step)
			index = nextIndex
		case strings.HasPrefix(line, "loop "):
			step, nextIndex, err := parseLoopFlowStep(body, index)
			if err != nil {
				return Flow{}, err
			}
			flow.Steps = append(flow.Steps, step)
			index = nextIndex
		case strings.HasPrefix(line, "parallel "):
			step, nextIndex, err := parseRouteGatewayFlowStep(body, index, KeywordParallel, FlowStepKindParallelGateway)
			if err != nil {
				return Flow{}, err
			}
			flow.Steps = append(flow.Steps, step)
			index = nextIndex
		case strings.HasPrefix(line, "inclusive "):
			step, nextIndex, err := parseRouteGatewayFlowStep(body, index, KeywordInclusive, FlowStepKindInclusiveGateway)
			if err != nil {
				return Flow{}, err
			}
			flow.Steps = append(flow.Steps, step)
			index = nextIndex
		case strings.HasPrefix(line, "returns "):
			flow.Returns = strings.TrimSpace(strings.TrimPrefix(line, "returns "))
		default:
			return Flow{}, statementError("flow", line, FlowFieldKeywords(), "flow blocks support start, call, task, wait, choose, fork, join, race, repeat, end, returns, and @deprecated")
		}
	}
	return flow, nil
}

func parseLinearFlowStep(kind FlowStepKind, line string) (FlowStep, string, error) {
	keyword := FlowStepKeyword(kind)
	if kind == FlowStepKindService && strings.HasPrefix(line, KeywordStep+" ") {
		keyword = KeywordStep
	}
	raw := strings.TrimSpace(strings.TrimPrefix(line, keyword+" "))
	raw, color := parseFlowColor(raw)
	raw, next, note, err := parseFlowTarget(raw)
	if err != nil {
		return FlowStep{}, "", err
	}
	step := FlowStep{Kind: kind, Color: color, Next: next, Note: note}
	switch kind {
	case FlowStepKindReceive:
		parts := strings.SplitN(raw, "=", 2)
		if len(parts) == 1 {
			return FlowStep{}, strings.TrimSpace(raw), nil
		}
		step.Name = strings.TrimSpace(parts[0])
		step.Receiver = strings.TrimSpace(parts[1])
	case FlowStepKindService:
		parts := strings.SplitN(raw, "=", 2)
		if len(parts) != 2 {
			return FlowStep{}, "", fmt.Errorf("invalid flow step %q", line)
		}
		step.Name = strings.TrimSpace(parts[0])
		step.Cube = strings.TrimSpace(parts[1])
	case FlowStepKindTask:
		step.Name = strings.TrimSpace(raw)
	case FlowStepKindTimer:
		parts := strings.SplitN(raw, "=", 2)
		if len(parts) != 2 {
			return FlowStep{}, "", fmt.Errorf("invalid timer step %q", line)
		}
		step.Name = strings.TrimSpace(parts[0])
		step.Duration = strings.TrimSpace(parts[1])
	default:
		return FlowStep{}, "", fmt.Errorf("unsupported linear flow step kind %s", kind)
	}
	return step, "", nil
}

func parseStartFlowStep(line string) (FlowStep, error) {
	raw := strings.TrimSpace(strings.TrimPrefix(line, "start "))
	raw, color := parseFlowColor(raw)
	raw, next, note, err := parseFlowTarget(raw)
	if err != nil {
		return FlowStep{}, err
	}
	if raw == "" || next == "" {
		return FlowStep{}, fmt.Errorf("start must use 'start <Receiver> -> <target>'")
	}
	return FlowStep{Name: "start", Kind: FlowStepKindStart, Receiver: raw, Color: color, Next: next, Note: note}, nil
}

func parseCallFlowStep(body []string, index int) (FlowStep, int, error) {
	line := strings.TrimSuffix(body[index], ";")
	header := line
	hasBlock := strings.HasSuffix(strings.TrimSpace(line), "{")
	if hasBlock {
		header = strings.TrimSpace(strings.TrimSuffix(line, "{"))
	}
	raw := strings.TrimSpace(strings.TrimPrefix(header, "call "))
	raw, color := parseFlowColor(raw)
	raw, next, note, err := parseFlowTarget(raw)
	if err != nil {
		return FlowStep{}, index, err
	}
	parts := strings.Fields(raw)
	if len(parts) != 2 {
		return FlowStep{}, index, fmt.Errorf("call must use 'call <block> <Cube> -> <target>'")
	}
	step := FlowStep{Name: parts[0], Kind: FlowStepKindService, Cube: parts[1], Color: color, Next: next, Note: note}
	if !hasBlock {
		return step, index, nil
	}
	nextIndex, err := traverseNestedBlock(body, index, fmt.Sprintf("call %s", step.Name), func(line string) error {
		switch {
		case strings.HasPrefix(line, "on_error "):
			route, err := parseErrorRoute(strings.TrimSpace(strings.TrimPrefix(line, "on_error ")))
			if err != nil {
				return err
			}
			step.Routes = append(step.Routes, FlowRoute{Target: route.Target, Source: route.Error, Role: FlowRouteRole("error")})
		case strings.HasPrefix(line, "on_fail "):
			target := strings.TrimSpace(strings.TrimPrefix(line, "on_fail "))
			target = strings.TrimSpace(strings.TrimPrefix(target, "->"))
			if target == "" {
				return fmt.Errorf("on_fail target is required")
			}
			step.Routes = append(step.Routes, FlowRoute{Target: target, Role: FlowRouteRole("fail")})
		default:
			return statementError("call", line, []string{KeywordOnError, KeywordOnFail}, "call blocks support on_error and on_fail")
		}
		return nil
	})
	return step, nextIndex, err
}

func parseTaskFlowStep(line string) (FlowStep, error) {
	raw := strings.TrimSpace(strings.TrimPrefix(line, "task "))
	raw, color := parseFlowColor(raw)
	raw, next, note, err := parseFlowTarget(raw)
	if err != nil {
		return FlowStep{}, err
	}
	parts := strings.Fields(raw)
	if len(parts) == 1 {
		return FlowStep{Name: parts[0], Kind: FlowStepKindTask, Color: color, Next: next, Note: note}, nil
	}
	if len(parts) < 2 {
		return FlowStep{}, fmt.Errorf("task must use 'task <block> <Task> -> <target>'")
	}
	step := FlowStep{Name: parts[0], Kind: FlowStepKindTask, Task: parts[1], Color: color, Next: next, Note: note}
	for index := 2; index < len(parts); index++ {
		if parts[index] == KeywordMode && index+1 < len(parts) {
			step.Mode = parts[index+1]
			index++
			continue
		}
		return FlowStep{}, fmt.Errorf("task %s has unsupported option %q", step.Name, parts[index])
	}
	return step, nil
}

func parseWaitFlowStep(line string) (FlowStep, error) {
	raw := strings.TrimSpace(strings.TrimPrefix(line, "wait "))
	raw, color := parseFlowColor(raw)
	raw, next, note, err := parseFlowTarget(raw)
	if err != nil {
		return FlowStep{}, err
	}
	parts := strings.Fields(raw)
	if len(parts) < 2 {
		return FlowStep{}, fmt.Errorf("wait must use 'wait <block> <Receiver|duration> -> <target>'")
	}
	step := FlowStep{Name: parts[0], Kind: FlowStepKindWait, Color: color, Next: next, Note: note}
	if _, err := strconv.Atoi(strings.TrimRight(parts[1], "smh")); err == nil && len(parts) == 2 {
		step.Duration = parts[1]
		return step, nil
	}
	step.Receiver = parts[1]
	for index := 2; index < len(parts); index++ {
		if parts[index] == KeywordTimeout && index+1 < len(parts) {
			step.Timeout = parts[index+1]
			index++
			continue
		}
		return FlowStep{}, fmt.Errorf("wait %s has unsupported option %q", step.Name, parts[index])
	}
	return step, nil
}

func parseChooseFlowStep(body []string, index int) (FlowStep, int, error) {
	header := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(body[index], "choose "), "{"))
	header, color := parseFlowColor(header)
	parts := strings.Fields(header)
	if len(parts) == 0 {
		return FlowStep{}, index, fmt.Errorf("choose requires a name")
	}
	step := FlowStep{Name: parts[0], Kind: FlowStepKindChoose, Color: color}
	for i := 1; i < len(parts); i++ {
		if parts[i] == KeywordMode && i+1 < len(parts) {
			step.Mode = parts[i+1]
			i++
			continue
		}
		return FlowStep{}, index, fmt.Errorf("choose %s has unsupported option %q", step.Name, parts[i])
	}
	nextIndex, err := traverseNestedBlock(body, index, fmt.Sprintf("choose %s", step.Name), func(line string) error {
		route, err := parseRouteLine(line)
		if err != nil {
			return err
		}
		step.Routes = append(step.Routes, route)
		return nil
	})
	return step, nextIndex, err
}

func parseJoinFlowStep(body []string, index int) (FlowStep, int, error) {
	header := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(body[index], "join "), "{"))
	header, color := parseFlowColor(header)
	header, next, note, err := parseFlowTarget(header)
	if err != nil {
		return FlowStep{}, index, err
	}
	parts := strings.Fields(header)
	if len(parts) < 3 || parts[1] != KeywordWait {
		return FlowStep{}, index, fmt.Errorf("join must use 'join <block> wait <all|any|quorum N> { ... } -> <target>'")
	}
	step := FlowStep{Name: parts[0], Kind: FlowStepKindJoin, JoinMode: parts[2], Color: color, Next: next, Note: note}
	if step.JoinMode == "quorum" {
		if len(parts) != 4 {
			return FlowStep{}, index, fmt.Errorf("join quorum must declare a count")
		}
		quorum, err := strconv.Atoi(parts[3])
		if err != nil {
			return FlowStep{}, index, fmt.Errorf("join quorum count must be numeric: %w", err)
		}
		step.JoinQuorum = quorum
	}
	nextIndex, err := traverseNestedBlock(body, index, fmt.Sprintf("join %s", step.Name), func(line string) error {
		parts := strings.Fields(line)
		if len(parts) == 0 {
			return nil
		}
		route := FlowRoute{Target: parts[0], Role: FlowRouteRoleJoin}
		if len(parts) == 2 && parts[1] == "optional" {
			route.Optional = true
		} else if len(parts) > 1 {
			return fmt.Errorf("join arrival %q supports only optional", line)
		}
		step.Routes = append(step.Routes, route)
		return nil
	})
	if err == nil && step.Next == "" && nextIndex < len(body) {
		closeLine := strings.TrimSuffix(strings.TrimSpace(body[nextIndex]), ";")
		if strings.HasPrefix(closeLine, "} -> ") {
			route, routeErr := parseTargetAndNote(strings.TrimSpace(strings.TrimPrefix(closeLine, "} -> ")))
			if routeErr != nil {
				return FlowStep{}, nextIndex, routeErr
			}
			step.Next = route.Target
			step.Note = route.Annotation
		}
	}
	return step, nextIndex, err
}

func parseRaceFlowStep(body []string, index int) (FlowStep, int, error) {
	header := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(body[index], "race "), "{"))
	header, color := parseFlowColor(header)
	if header == "" {
		return FlowStep{}, index, fmt.Errorf("race requires a name")
	}
	step := FlowStep{Name: header, Kind: FlowStepKindRace, Color: color}
	nextIndex, err := traverseNestedBlock(body, index, fmt.Sprintf("race %s", step.Name), func(line string) error {
		route, err := parseRaceRouteLine(line)
		if err != nil {
			return err
		}
		step.Routes = append(step.Routes, route)
		return nil
	})
	return step, nextIndex, err
}

func parseRepeatFlowStep(body []string, index int) (FlowStep, int, error) {
	header := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(body[index], "repeat "), "{"))
	header, color := parseFlowColor(header)
	header, next, note, err := parseFlowTarget(header)
	if err != nil {
		return FlowStep{}, index, err
	}
	parts := strings.Fields(header)
	if len(parts) < 3 || parts[1] != KeywordTimeout {
		return FlowStep{}, index, fmt.Errorf("repeat must use 'repeat <block> timeout <duration> -> <target>'")
	}
	step := FlowStep{Name: parts[0], Kind: FlowStepKindRepeat, Timeout: parts[2], Color: color, Next: next, Note: note}
	nextIndex, err := traverseNestedBlock(body, index, fmt.Sprintf("repeat %s", step.Name), func(line string) error {
		route, err := parseRepeatRouteLine(line)
		if err != nil {
			return err
		}
		step.Routes = append(step.Routes, route)
		return nil
	})
	return step, nextIndex, err
}

func parseEndFlowStep(line string) (FlowStep, error) {
	raw := strings.TrimSpace(strings.TrimPrefix(line, "end "))
	parts := strings.Fields(raw)
	if len(parts) < 2 {
		return FlowStep{}, fmt.Errorf("end must use 'end <ok|failure|cancel> <block>'")
	}
	step := FlowStep{Name: parts[1], Kind: FlowStepKindEnd, Status: parts[0]}
	for index := 2; index < len(parts); index++ {
		switch parts[index] {
		case KeywordReturns:
			if index+1 >= len(parts) {
				return FlowStep{}, fmt.Errorf("end %s returns requires a value", step.Name)
			}
			step.Next = parts[index+1]
			index++
		case "rollback":
			step.Rollback = true
		default:
			return FlowStep{}, fmt.Errorf("end %s has unsupported option %q", step.Name, parts[index])
		}
	}
	return step, nil
}

func parseExclusiveFlowStep(body []string, index int) (FlowStep, int, error) {
	header := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(body[index], "exclusive "), "{"))
	header, color := parseFlowColor(header)
	name := strings.TrimSpace(header)
	if name == "" {
		return FlowStep{}, index, fmt.Errorf("exclusive gateway requires a name")
	}
	step := FlowStep{Name: name, Kind: FlowStepKindExclusiveGateway, Color: color}
	nextIndex, err := traverseNestedBlock(body, index, fmt.Sprintf("exclusive gateway %s", name), func(line string) error {
		route, err := parseRouteLine(line)
		if err != nil {
			return err
		}
		step.Routes = append(step.Routes, route)
		return nil
	})
	if err != nil {
		return FlowStep{}, nextIndex, err
	}
	return step, nextIndex, nil
}

func parseIfFlowStep(body []string, index int) (FlowStep, int, error) {
	header := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(body[index], "if "), "{"))
	header, color := parseFlowColor(header)
	parts := strings.SplitN(header, " when ", 2)
	if len(parts) != 2 {
		return FlowStep{}, index, fmt.Errorf("if gateway must use 'if <name> when <condition> {'")
	}
	name := strings.TrimSpace(parts[0])
	condition := strings.TrimSpace(parts[1])
	if name == "" || condition == "" {
		return FlowStep{}, index, fmt.Errorf("if gateway requires a name and condition")
	}
	step := FlowStep{Name: name, Kind: FlowStepKindExclusiveGateway, Color: color}
	conditionalRoutes := 0
	nextIndex, err := traverseNestedBlock(body, index, fmt.Sprintf("if gateway %s", name), func(line string) error {
		route, err := parseRouteLine(line)
		if err != nil {
			return err
		}
		if !route.IsDefault {
			if strings.TrimSpace(route.Condition) == "" {
				route.Condition = condition
			}
			conditionalRoutes++
		}
		step.Routes = append(step.Routes, route)
		return nil
	})
	if err != nil {
		return FlowStep{}, nextIndex, err
	}
	if conditionalRoutes == 0 {
		return FlowStep{}, nextIndex, fmt.Errorf("if gateway %s must define a non-default route", name)
	}
	return step, nextIndex, nil
}

func parseLoopFlowStep(body []string, index int) (FlowStep, int, error) {
	header := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(body[index], "loop "), "{"))
	header, color := parseFlowColor(header)
	name := strings.TrimSpace(header)
	if name == "" {
		return FlowStep{}, index, fmt.Errorf("loop gateway requires a name")
	}
	step := FlowStep{Name: name, Kind: FlowStepKindLoopGateway, Color: color}
	nextIndex, err := traverseNestedBlock(body, index, fmt.Sprintf("loop gateway %s", name), func(line string) error {
		route, err := parseLoopRouteLine(line)
		if err != nil {
			return err
		}
		step.Routes = append(step.Routes, route)
		return nil
	})
	if err != nil {
		return FlowStep{}, nextIndex, err
	}
	return step, nextIndex, nil
}

func parseRouteGatewayFlowStep(body []string, index int, keyword string, kind FlowStepKind) (FlowStep, int, error) {
	header := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(body[index], keyword+" "), "{"))
	header, color := parseFlowColor(header)
	name := strings.TrimSpace(header)
	if name == "" {
		return FlowStep{}, index, fmt.Errorf("%s gateway requires a name", keyword)
	}
	step := FlowStep{Name: name, Kind: kind, Color: color}
	nextIndex, err := traverseNestedBlock(body, index, fmt.Sprintf("%s gateway %s", keyword, name), func(line string) error {
		route, err := parseRouteLine(line)
		if err != nil {
			return err
		}
		step.Routes = append(step.Routes, route)
		return nil
	})
	if err != nil {
		return FlowStep{}, nextIndex, err
	}
	return step, nextIndex, nil
}

func traverseNestedBlock(body []string, index int, scope string, visit func(line string) error) (int, error) {
	for index++; index < len(body); index++ {
		line := strings.TrimSuffix(strings.TrimSpace(body[index]), ";")
		if line == "}" || strings.HasPrefix(line, "} -> ") {
			return index, nil
		}
		if err := visit(line); err != nil {
			return index, err
		}
	}
	return index, fmt.Errorf("%s is unterminated", scope)
}

func parseRouteLine(line string) (FlowRoute, error) {
	if strings.HasPrefix(line, "when ") {
		raw := strings.TrimSpace(strings.TrimPrefix(line, "when "))
		parts := strings.SplitN(raw, " -> ", 2)
		if len(parts) != 2 {
			return FlowRoute{}, fmt.Errorf("route %q must use 'when <condition> -> <target>'", line)
		}
		route, err := parseTargetAndNote(parts[1])
		if err != nil {
			return FlowRoute{}, err
		}
		route.Condition = strings.TrimSpace(parts[0])
		return route, nil
	}
	if strings.HasPrefix(line, "default -> ") {
		route, err := parseTargetAndNote(strings.TrimSpace(strings.TrimPrefix(line, "default -> ")))
		if err != nil {
			return FlowRoute{}, err
		}
		route.IsDefault = true
		return route, nil
	}
	if strings.HasPrefix(line, "-> ") {
		return parseArrowRoute(line)
	}
	return FlowRoute{}, statementError("exclusive route", line, RouteKeywords(), "exclusive routes use 'when <condition> -> <target>', 'default -> <target>', or '-> <target>'")
}

func parseLoopRouteLine(line string) (FlowRoute, error) {
	for _, role := range LoopRouteRoles() {
		roleKeyword := string(role)
		if strings.HasPrefix(line, roleKeyword+" when ") {
			raw := strings.TrimSpace(strings.TrimPrefix(line, roleKeyword+" when "))
			parts := strings.SplitN(raw, " -> ", 2)
			if len(parts) != 2 {
				return FlowRoute{}, fmt.Errorf("loop route %q must use '%s when <condition> -> <target>'", line, role)
			}
			route, err := parseTargetAndNote(parts[1])
			if err != nil {
				return FlowRoute{}, err
			}
			route.Role = role
			route.Condition = strings.TrimSpace(parts[0])
			return route, nil
		}
		if strings.HasPrefix(line, roleKeyword+" default -> ") {
			route, err := parseTargetAndNote(strings.TrimSpace(strings.TrimPrefix(line, roleKeyword+" default -> ")))
			if err != nil {
				return FlowRoute{}, err
			}
			route.Role = role
			route.IsDefault = true
			return route, nil
		}
	}
	return FlowRoute{}, statementError("loop route", line, LoopRouteKeywords(), "loop routes use 'repeat when <condition> -> <target>' or 'exit default -> <target>'")
}

func parseRepeatRouteLine(line string) (FlowRoute, error) {
	if strings.HasPrefix(line, "again when ") {
		raw := strings.TrimSpace(strings.TrimPrefix(line, "again when "))
		parts := strings.SplitN(raw, " -> ", 2)
		if len(parts) != 2 {
			return FlowRoute{}, fmt.Errorf("repeat route %q must use 'again when <condition> after <duration> -> <target>'", line)
		}
		condition, delay, ok := strings.Cut(parts[0], " after ")
		if !ok {
			return FlowRoute{}, fmt.Errorf("repeat again route must declare after duration")
		}
		route, err := parseTargetAndNote(parts[1])
		if err != nil {
			return FlowRoute{}, err
		}
		route.Role = FlowRouteRoleAgain
		route.Condition = strings.TrimSpace(condition)
		route.Delay = strings.TrimSpace(delay)
		return route, nil
	}
	if strings.HasPrefix(line, "exit when ") {
		raw := strings.TrimSpace(strings.TrimPrefix(line, "exit when "))
		parts := strings.SplitN(raw, " -> ", 2)
		if len(parts) != 2 {
			return FlowRoute{}, fmt.Errorf("repeat exit route %q must use 'exit when <condition> -> <target>'", line)
		}
		route, err := parseTargetAndNote(parts[1])
		if err != nil {
			return FlowRoute{}, err
		}
		route.Role = FlowRouteRoleExit
		route.Condition = strings.TrimSpace(parts[0])
		return route, nil
	}
	if strings.HasPrefix(line, "exit default -> ") {
		route, err := parseTargetAndNote(strings.TrimSpace(strings.TrimPrefix(line, "exit default -> ")))
		if err != nil {
			return FlowRoute{}, err
		}
		route.Role = FlowRouteRoleExit
		route.IsDefault = true
		return route, nil
	}
	return FlowRoute{}, statementError("repeat route", line, LoopRouteKeywords(), "repeat routes use 'again when <condition> after <duration> -> <target>' or 'exit default -> <target>'")
}

func parseRaceRouteLine(line string) (FlowRoute, error) {
	if strings.HasPrefix(line, "on wait ") {
		raw := strings.TrimSpace(strings.TrimPrefix(line, "on wait "))
		parts := strings.SplitN(raw, " -> ", 2)
		if len(parts) != 2 {
			return FlowRoute{}, fmt.Errorf("race wait route %q must use 'on wait <Receiver> -> <target>'", line)
		}
		route, err := parseTargetAndNote(parts[1])
		if err != nil {
			return FlowRoute{}, err
		}
		route.Role = FlowRouteRoleOnWait
		route.Source = strings.TrimSpace(parts[0])
		return route, nil
	}
	if strings.HasPrefix(line, "on time ") {
		raw := strings.TrimSpace(strings.TrimPrefix(line, "on time "))
		parts := strings.SplitN(raw, " -> ", 2)
		if len(parts) != 2 {
			return FlowRoute{}, fmt.Errorf("race time route %q must use 'on time <duration> -> <target>'", line)
		}
		route, err := parseTargetAndNote(parts[1])
		if err != nil {
			return FlowRoute{}, err
		}
		route.Role = FlowRouteRoleOnTime
		route.Source = strings.TrimSpace(parts[0])
		return route, nil
	}
	return FlowRoute{}, statementError("race route", line, []string{"on"}, "race routes use 'on wait <Receiver> -> <target>' or 'on time <duration> -> <target>'")
}

func parseArrowRoute(line string) (FlowRoute, error) {
	if !strings.HasPrefix(line, "-> ") {
		return FlowRoute{}, fmt.Errorf("route %q must use '-> <target>'", line)
	}
	return parseTargetAndNote(strings.TrimSpace(strings.TrimPrefix(line, "-> ")))
}

func parseTargetAndNote(raw string) (FlowRoute, error) {
	route := FlowRoute{}
	parts := strings.SplitN(raw, " note ", 2)
	route.Target = strings.TrimSpace(parts[0])
	if route.Target == "" {
		return FlowRoute{}, fmt.Errorf("route target is required")
	}
	if len(parts) == 2 {
		route.Annotation = strings.Trim(strings.TrimSpace(parts[1]), "\"")
	}
	return route, nil
}

func parseFlowTarget(line string) (string, string, string, error) {
	parts := strings.SplitN(line, " -> ", 2)
	if len(parts) == 1 {
		return strings.TrimSpace(line), "", "", nil
	}
	route, err := parseTargetAndNote(parts[1])
	if err != nil {
		return "", "", "", err
	}
	return strings.TrimSpace(parts[0]), route.Target, route.Annotation, nil
}

func parseFlowColor(line string) (string, string) {
	parts := strings.Fields(line)
	for index := 0; index < len(parts)-1; index++ {
		if parts[index] == "color" {
			withoutColor := append([]string{}, parts[:index]...)
			withoutColor = append(withoutColor, parts[index+2:]...)
			return strings.Join(withoutColor, " "), parts[index+1]
		}
	}
	return line, ""
}

func parseLayout(name string, body []string) (Layout, error) {
	layout := Layout{Flow: name}
	for _, line := range body {
		line = strings.TrimSuffix(line, ";")
		if !strings.HasPrefix(line, "block ") {
			return Layout{}, statementError("layout", line, LayoutFieldKeywords(), "layout entries use 'block <id> at <x>,<y>'")
		}
		parts := strings.SplitN(strings.TrimSpace(strings.TrimPrefix(line, "block ")), " at ", 2)
		if len(parts) != 2 {
			return Layout{}, fmt.Errorf("layout block must use 'block <id> at <x>,<y>'")
		}
		coords := strings.SplitN(parts[1], ",", 2)
		if len(coords) != 2 {
			return Layout{}, fmt.Errorf("layout block %s must use x,y coordinates", strings.TrimSpace(parts[0]))
		}
		x, err := strconv.Atoi(strings.TrimSpace(coords[0]))
		if err != nil {
			return Layout{}, fmt.Errorf("layout block %s has invalid x coordinate: %w", strings.TrimSpace(parts[0]), err)
		}
		y, err := strconv.Atoi(strings.TrimSpace(coords[1]))
		if err != nil {
			return Layout{}, fmt.Errorf("layout block %s has invalid y coordinate: %w", strings.TrimSpace(parts[0]), err)
		}
		layout.Blocks = append(layout.Blocks, LayoutBlock{BlockID: strings.TrimSpace(parts[0]), X: x, Y: y})
	}
	return layout, nil
}

func statementError(scope, line string, known []string, guidance string) error {
	word := firstWord(line)
	if suggestion := ClosestDSLKeyword(word); suggestion != "" {
		return fmt.Errorf("invalid %s statement %q; did you mean %q? %s", scope, line, suggestion, guidance)
	}
	if suggestion := closest(word, known, 3); suggestion != "" {
		return fmt.Errorf("invalid %s statement %q; did you mean %q? %s", scope, line, suggestion, guidance)
	}
	return fmt.Errorf("invalid %s statement %q; %s", scope, line, guidance)
}

func firstWord(line string) string {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func parseTypeRef(raw string) TypeRef {
	raw = strings.TrimSpace(stripAttributes(raw))
	ref := TypeRef{Name: raw}
	if strings.HasSuffix(raw, "[]") {
		ref.Repeated = true
		ref.Name = strings.TrimSpace(strings.TrimSuffix(raw, "[]"))
	}
	if strings.HasPrefix(raw, "[]") {
		ref.Repeated = true
		ref.Name = strings.TrimSpace(strings.TrimPrefix(raw, "[]"))
	}
	return ref
}

func stripAttributes(line string) string {
	idx := strings.Index(line, " @")
	if idx == -1 {
		return strings.TrimSpace(line)
	}
	return strings.TrimSpace(line[:idx])
}

func parseAttributes(line string) []string {
	var attrs []string
	for _, part := range strings.Split(line, "@")[1:] {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		attrs = append(attrs, strings.TrimSuffix(part, ";"))
	}
	return attrs
}

func parseDeprecatedLine(line string) (string, bool, error) {
	line = strings.TrimSpace(strings.TrimSuffix(line, ";"))
	if !strings.HasPrefix(line, "@deprecated") {
		return "", false, nil
	}
	return deprecatedReason([]string{strings.TrimPrefix(line, "@")}), true, nil
}

func deprecatedReason(attrs []string) string {
	for _, attr := range attrs {
		attr = strings.TrimSpace(attr)
		if attr == "deprecated" {
			return "deprecated"
		}
		if !strings.HasPrefix(attr, "deprecated(") || !strings.HasSuffix(attr, ")") {
			continue
		}
		body := strings.TrimSuffix(strings.TrimPrefix(attr, "deprecated("), ")")
		if body == "" {
			return "deprecated"
		}
		parts := strings.SplitN(body, "=", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) != "reason" {
			return strings.Trim(strings.TrimSpace(body), "\"")
		}
		return strings.Trim(strings.TrimSpace(parts[1]), "\"")
	}
	return ""
}
