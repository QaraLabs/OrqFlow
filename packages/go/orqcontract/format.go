package orqcontract

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
)

// FormatDocument renders a contract document into the canonical OrqFlow source
// format used by the modeler managed-save path.
func FormatDocument(doc *Document) ([]byte, error) {
	if doc == nil {
		return nil, fmt.Errorf("document is required")
	}

	var sections []string

	if doc.Syntax != "" {
		sections = append(sections, fmt.Sprintf("syntax = %q;", doc.Syntax))
	}
	if doc.Package != "" {
		sections = append(sections, fmt.Sprintf("package %s;", doc.Package))
	}
	if len(doc.Options) > 0 {
		keys := make([]string, 0, len(doc.Options))
		for key := range doc.Options {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			sections = append(sections, fmt.Sprintf("option %s = %q;", key, doc.Options[key]))
		}
	}
	for _, item := range doc.Imports {
		sections = append(sections, fmt.Sprintf("import %q %s;", item.Path, item.Alias))
	}
	if doc.Backends.Declared {
		sections = append(sections, formatBackends(doc.Backends))
	}
	for _, item := range doc.Aliases {
		sections = append(sections, fmt.Sprintf("type %s = %s;", item.Name, formatTypeRef(item.TargetType)))
	}
	for _, item := range doc.Structs {
		sections = append(sections, formatStruct(item))
	}
	for _, item := range doc.Enums {
		sections = append(sections, formatEnum(item))
	}
	for _, item := range doc.Receivers {
		sections = append(sections, formatReceiver(item))
	}
	for _, item := range doc.Cubes {
		sections = append(sections, formatCube(item))
	}
	for _, item := range doc.Tasks {
		sections = append(sections, formatTask(item))
	}
	for _, item := range doc.Flows {
		sections = append(sections, formatFlow(item))
	}
	for _, item := range doc.Layouts {
		sections = append(sections, formatLayout(item))
	}

	if len(sections) == 0 {
		return []byte{}, nil
	}
	return []byte(strings.Join(sections, "\n\n") + "\n"), nil
}

func formatBackends(config BackendConfig) string {
	var lines []string
	for _, item := range config.Entries {
		line := item.Name
		if len(item.Sources) > 0 {
			line = fmt.Sprintf("%s = %s", item.Name, strings.Join(item.Sources, ", "))
		}
		if item.Default {
			line += " @default"
		}
		lines = append(lines, "  "+line+";")
	}
	return wrapBlock("backends", lines)
}

func formatStruct(st Struct) string {
	var lines []string
	for _, field := range st.Fields {
		line := fmt.Sprintf("  %s: %s = %d", field.Name, formatTypeRef(field.Type), field.Tag)
		line += formatAttributes(field.Attributes, field.Deprecated)
		lines = append(lines, line+";")
	}
	for _, relation := range st.Relations {
		lines = append(lines, fmt.Sprintf(
			"  relation %s: %s by %s -> %s.%s;",
			relation.Name,
			formatTypeRef(relation.Target),
			relation.LocalField,
			relation.RemoteType,
			relation.RemoteField,
		))
	}
	appendDeprecatedLine(&lines, st.Deprecated)
	return wrapNamedBlock(string(st.Kind), st.Name, lines)
}

func formatEnum(enum Enum) string {
	var lines []string
	for _, value := range enum.Values {
		line := fmt.Sprintf("  %s = %d", value.Name, value.Value)
		line += formatDeprecated(value.Deprecated)
		lines = append(lines, line+";")
	}
	appendDeprecatedLine(&lines, enum.Deprecated)
	return wrapNamedBlock("enum", enum.Name, lines)
}

func formatReceiver(receiver Receiver) string {
	var lines []string
	if receiver.Accepts != "" {
		lines = append(lines, fmt.Sprintf("  accepts %s;", receiver.Accepts))
	}
	if receiver.Returns != "" {
		lines = append(lines, fmt.Sprintf("  returns %s;", receiver.Returns))
	}
	if receiver.Backend != "" {
		lines = append(lines, fmt.Sprintf("  backend = %s;", receiver.Backend))
	}
	for _, emitted := range receiver.Emits {
		lines = append(lines, fmt.Sprintf("  emits %s;", emitted))
	}
	if receiver.IdempotencyKey != "" {
		lines = append(lines, fmt.Sprintf("  idempotency_key = %s;", receiver.IdempotencyKey))
	}
	if receiver.Timeout != "" {
		lines = append(lines, fmt.Sprintf("  timeout = %s;", receiver.Timeout))
	}
	appendDeprecatedLine(&lines, receiver.Deprecated)
	return wrapNamedBlock("receiver", receiver.Name, lines)
}

func formatCube(cube Cube) string {
	var lines []string
	if cube.Input != "" {
		lines = append(lines, fmt.Sprintf("  input %s;", cube.Input))
	}
	if cube.Output != "" {
		lines = append(lines, fmt.Sprintf("  output %s;", cube.Output))
	}
	if cube.Backend != "" {
		lines = append(lines, fmt.Sprintf("  backend = %s;", cube.Backend))
	}
	if cube.Undo != "" {
		lines = append(lines, fmt.Sprintf("  undo %s;", cube.Undo))
	}
	for _, item := range cube.Errors {
		lines = append(lines, fmt.Sprintf("  error %s;", item))
	}
	for _, route := range cube.OnErrors {
		lines = append(lines, fmt.Sprintf("  on_error %s -> %s;", route.Error, route.Target))
	}
	if cube.OnFail != "" {
		lines = append(lines, fmt.Sprintf("  on_fail -> %s;", cube.OnFail))
	}
	if cube.Retry != nil {
		var retryLines []string
		retryLines = append(retryLines, fmt.Sprintf("    max_attempts = %d;", cube.Retry.MaxAttempts))
		if cube.Retry.Backoff != "" {
			retryLines = append(retryLines, fmt.Sprintf("    backoff = %s;", cube.Retry.Backoff))
		}
		lines = append(lines, "  retry {")
		lines = append(lines, retryLines...)
		lines = append(lines, "  }")
	}
	appendDeprecatedLine(&lines, cube.Deprecated)
	return wrapNamedBlock("cube", cube.Name, lines)
}

func formatTask(task Task) string {
	var lines []string
	if task.Input != "" {
		lines = append(lines, fmt.Sprintf("  input %s;", task.Input))
	}
	if task.Output != "" {
		lines = append(lines, fmt.Sprintf("  output %s;", task.Output))
	}
	if task.Backend != "" {
		lines = append(lines, fmt.Sprintf("  backend = %s;", task.Backend))
	}
	if task.Timeout != "" {
		lines = append(lines, fmt.Sprintf("  timeout = %s;", task.Timeout))
	}
	appendDeprecatedLine(&lines, task.Deprecated)
	return wrapNamedBlock("task", task.Name, lines)
}

func formatFlow(flow Flow) string {
	var lines []string
	if flow.Receiver != "" && !flowHasStartStep(flow) {
		lines = append(lines, fmt.Sprintf("  receive %s;", flow.Receiver))
	}
	for _, step := range flow.Steps {
		lines = append(lines, formatFlowStep(step)...)
	}
	if flow.Returns != "" {
		lines = append(lines, fmt.Sprintf("  returns %s;", flow.Returns))
	}
	appendDeprecatedLine(&lines, flow.Deprecated)
	return wrapNamedBlock("flow", flow.Name, lines)
}

func flowHasStartStep(flow Flow) bool {
	for _, step := range flow.Steps {
		if step.Kind == FlowStepKindStart {
			return true
		}
	}
	return false
}

func formatFlowStep(step FlowStep) []string {
	switch step.Kind {
	case FlowStepKindStart:
		return []string{fmt.Sprintf("  start %s%s;", step.Receiver, formatFlowStepSuffix(step))}
	case FlowStepKindService:
		lines := []string{fmt.Sprintf("  call %s %s%s%s", step.Name, step.Cube, formatFlowStepSuffix(step), formatInlineDeprecated(step.Deprecated))}
		if len(step.Routes) == 0 {
			lines[0] += ";"
			return lines
		}
		lines[0] += " {"
		for _, route := range step.Routes {
			lines = append(lines, "    "+formatCallRoute(route)+";")
		}
		lines = append(lines, "  }")
		return lines
	case FlowStepKindReceive:
		if step.Name == "" && step.Receiver != "" {
			return []string{fmt.Sprintf("  receive %s;", step.Receiver)}
		}
		return []string{fmt.Sprintf("  receive %s = %s%s;", step.Name, step.Receiver, formatFlowStepSuffix(step))}
	case FlowStepKindTask:
		if step.Task != "" {
			return []string{fmt.Sprintf("  task %s %s%s%s;", step.Name, step.Task, formatTaskMode(step.Mode), formatFlowStepSuffix(step))}
		}
		return []string{fmt.Sprintf("  task %s%s;", step.Name, formatFlowStepSuffix(step))}
	case FlowStepKindTimer:
		return []string{fmt.Sprintf("  timer %s = %s%s;", step.Name, step.Duration, formatFlowStepSuffix(step))}
	case FlowStepKindWait:
		if step.Receiver != "" {
			timeout := ""
			if step.Timeout != "" {
				timeout = " timeout " + step.Timeout
			}
			return []string{fmt.Sprintf("  wait %s %s%s%s;", step.Name, step.Receiver, timeout, formatFlowStepSuffix(step))}
		}
		return []string{fmt.Sprintf("  wait %s %s%s;", step.Name, step.Duration, formatFlowStepSuffix(step))}
	case FlowStepKindKill:
		return []string{fmt.Sprintf("  kill %s%s%s;", step.Name, formatStepColor(step.Color), formatStepDeprecated(step.Deprecated))}
	case FlowStepKindFinish:
		return []string{fmt.Sprintf("  finish %s%s%s;", step.Name, formatStepColor(step.Color), formatStepDeprecated(step.Deprecated))}
	case FlowStepKindEnd:
		return []string{"  " + formatEndStep(step) + ";"}
	case FlowStepKindChoose:
		return formatChoose(step)
	case FlowStepKindFork:
		return formatFork(step)
	case FlowStepKindJoin:
		return formatJoin(step)
	case FlowStepKindRace:
		return formatRace(step)
	case FlowStepKindRepeat:
		return formatRepeat(step)
	case FlowStepKindExclusiveGateway:
		return formatGateway(step, "exclusive")
	case FlowStepKindLoopGateway:
		return formatLoopGateway(step)
	case FlowStepKindParallelGateway:
		return formatGateway(step, "parallel")
	case FlowStepKindInclusiveGateway:
		return formatGateway(step, "inclusive")
	default:
		return []string{fmt.Sprintf("  // unsupported step kind %s", step.Kind)}
	}
}

func formatChoose(step FlowStep) []string {
	header := fmt.Sprintf("  choose %s", step.Name)
	if step.Mode == "many" {
		header += " mode many"
	}
	header += formatStepColor(step.Color)
	header += formatInlineDeprecated(step.Deprecated)
	header += " {"

	lines := []string{header}
	for _, route := range step.Routes {
		lines = append(lines, "    "+formatRoute(route)+";")
	}
	lines = append(lines, "  }")
	return lines
}

func formatFork(step FlowStep) []string {
	header := fmt.Sprintf("  fork %s%s%s {", step.Name, formatStepColor(step.Color), formatInlineDeprecated(step.Deprecated))
	lines := []string{header}
	for _, route := range step.Routes {
		lines = append(lines, "    -> "+route.Target+formatRouteNote(route)+";")
	}
	lines = append(lines, "  }")
	return lines
}

func formatJoin(step FlowStep) []string {
	mode := step.JoinMode
	if mode == "" {
		mode = "all"
	}
	modePart := "wait " + mode
	if mode == "quorum" && step.JoinQuorum > 0 {
		modePart = fmt.Sprintf("wait quorum %d", step.JoinQuorum)
	}
	header := fmt.Sprintf("  join %s %s%s%s {", step.Name, modePart, formatStepColor(step.Color), formatInlineDeprecated(step.Deprecated))
	lines := []string{header}
	for _, route := range step.Routes {
		line := "    " + route.Target
		if route.Optional {
			line += " optional"
		}
		line += formatRouteNote(route) + ";"
		lines = append(lines, line)
	}
	lines = append(lines, fmt.Sprintf("  } -> %s;", step.Next))
	return lines
}

func formatRace(step FlowStep) []string {
	header := fmt.Sprintf("  race %s%s%s {", step.Name, formatStepColor(step.Color), formatInlineDeprecated(step.Deprecated))
	lines := []string{header}
	for _, route := range step.Routes {
		lines = append(lines, "    "+formatRaceRoute(route)+";")
	}
	lines = append(lines, "  }")
	return lines
}

func formatRepeat(step FlowStep) []string {
	header := fmt.Sprintf("  repeat %s timeout %s -> %s%s%s {", step.Name, step.Timeout, step.Next, formatStepColor(step.Color), formatInlineDeprecated(step.Deprecated))
	lines := []string{header}
	for _, route := range step.Routes {
		lines = append(lines, "    "+formatRepeatRoute(route)+";")
	}
	lines = append(lines, "  }")
	return lines
}

func formatGateway(step FlowStep, keyword string) []string {
	header := fmt.Sprintf("  %s %s", keyword, step.Name)
	header += formatStepColor(step.Color)
	header += formatStepDeprecated(step.Deprecated)
	header += " {"

	lines := []string{header}
	for _, route := range step.Routes {
		lines = append(lines, "    "+formatRoute(route)+";")
	}
	lines = append(lines, "  }")
	return lines
}

func formatCallRoute(route FlowRoute) string {
	switch route.Role {
	case FlowRouteRole("error"):
		return fmt.Sprintf("on_error %s -> %s%s", route.Source, route.Target, formatRouteNote(route))
	case FlowRouteRole("fail"):
		return fmt.Sprintf("on_fail -> %s%s", route.Target, formatRouteNote(route))
	default:
		return formatRoute(route)
	}
}

func formatRaceRoute(route FlowRoute) string {
	switch route.Role {
	case FlowRouteRoleOnTime:
		return fmt.Sprintf("on time %s -> %s%s", route.Delay, route.Target, formatRouteNote(route))
	case FlowRouteRoleOnWait:
		return fmt.Sprintf("on wait %s -> %s%s", route.Source, route.Target, formatRouteNote(route))
	default:
		return formatRoute(route)
	}
}

func formatRepeatRoute(route FlowRoute) string {
	var prefix string
	if route.Role == FlowRouteRoleAgain {
		prefix = "again"
	} else {
		prefix = "exit"
	}
	switch {
	case route.IsDefault:
		prefix += " default"
	case route.Condition != "":
		prefix += " when " + route.Condition
	}
	if route.Role == FlowRouteRoleAgain && route.Delay != "" {
		prefix += " after " + route.Delay
	}
	prefix += " -> " + route.Target
	return prefix + formatRouteNote(route)
}

func formatLoopGateway(step FlowStep) []string {
	header := "  loop " + step.Name + formatStepColor(step.Color) + formatStepDeprecated(step.Deprecated) + " {"
	lines := []string{header}
	for _, route := range step.Routes {
		lines = append(lines, "    "+formatLoopRoute(route)+";")
	}
	lines = append(lines, "  }")
	return lines
}

func formatRoute(route FlowRoute) string {
	prefix := "-> " + route.Target
	switch {
	case route.IsDefault:
		prefix = "default -> " + route.Target
	case route.Condition != "":
		prefix = "when " + route.Condition + " -> " + route.Target
	}
	if route.Annotation != "" {
		prefix += formatRouteNote(route)
	}
	return prefix
}

func formatLoopRoute(route FlowRoute) string {
	prefix := string(route.Role)
	switch {
	case route.IsDefault:
		prefix += " default -> " + route.Target
	default:
		prefix += " when " + route.Condition + " -> " + route.Target
	}
	if route.Annotation != "" {
		prefix += fmt.Sprintf(" note %q", route.Annotation)
	}
	return prefix
}

func formatEndStep(step FlowStep) string {
	status := step.Status
	if status == "" {
		status = "ok"
	}
	line := fmt.Sprintf("end %s %s", status, step.Name)
	if status == "ok" && step.Next != "" {
		line += " returns " + step.Next
	}
	if step.Rollback {
		line += " rollback"
	}
	if step.Note != "" {
		line += fmt.Sprintf(" note %q", step.Note)
	}
	if step.Deprecated != "" {
		line += formatInlineDeprecated(step.Deprecated)
	}
	return line
}

func formatTaskMode(mode string) string {
	if mode == "" || mode == "manual" {
		return ""
	}
	return " mode " + mode
}

func formatRouteNote(route FlowRoute) string {
	if route.Annotation == "" {
		return ""
	}
	return fmt.Sprintf(" note %q", route.Annotation)
}

func formatInlineDeprecated(reason string) string {
	if reason == "" {
		return ""
	}
	return formatDeprecated(reason)
}

func formatLayout(layout Layout) string {
	var lines []string
	for _, block := range layout.Blocks {
		lines = append(lines, fmt.Sprintf("  block %s at %d,%d;", block.BlockID, block.X, block.Y))
	}
	return wrapNamedBlock("layout", layout.Flow, lines)
}

func formatFlowStepSuffix(step FlowStep) string {
	var b bytes.Buffer
	if step.Color != "" {
		b.WriteString(" color ")
		b.WriteString(step.Color)
	}
	if step.Next != "" {
		b.WriteString(" -> ")
		b.WriteString(step.Next)
	}
	if step.Note != "" {
		b.WriteString(fmt.Sprintf(" note %q", step.Note))
	}
	if step.Deprecated != "" {
		b.WriteString(formatDeprecated(step.Deprecated))
	}
	return b.String()
}

func formatTypeRef(ref TypeRef) string {
	if ref.Repeated {
		return ref.Name + "[]"
	}
	return ref.Name
}

func formatAttributes(attrs []string, deprecated string) string {
	all := append([]string{}, attrs...)
	if deprecated != "" {
		all = append(all, "deprecated="+deprecated)
	}
	if len(all) == 0 {
		return ""
	}

	filtered := make([]string, 0, len(all))
	seenDeprecated := false
	for _, attr := range all {
		if attr == "" {
			continue
		}
		if strings.HasPrefix(attr, "deprecated=") {
			if seenDeprecated {
				continue
			}
			seenDeprecated = true
			filtered = append(filtered, formatDeprecated(strings.TrimPrefix(attr, "deprecated=")))
			continue
		}
		if strings.HasPrefix(attr, "deprecated") {
			if seenDeprecated {
				continue
			}
			seenDeprecated = true
			filtered = append(filtered, " @"+attr)
			continue
		}
		filtered = append(filtered, " @"+attr)
	}
	return strings.Join(filtered, "")
}

func formatDeprecated(reason string) string {
	if reason == "" {
		return ""
	}
	return fmt.Sprintf(" @deprecated(reason=%q)", reason)
}

func formatStepColor(color string) string {
	if color == "" {
		return ""
	}
	return " color " + color
}

func formatStepDeprecated(reason string) string {
	return formatDeprecated(reason)
}

func appendDeprecatedLine(lines *[]string, reason string) {
	if reason == "" {
		return
	}
	*lines = append(*lines, "  "+strings.TrimSpace(formatDeprecated(reason))+";")
}

func wrapNamedBlock(kind string, name string, lines []string) string {
	return wrapBlock(kind+" "+name, lines)
}

func wrapBlock(header string, lines []string) string {
	var b strings.Builder
	b.WriteString(header)
	b.WriteString(" {\n")
	for _, line := range lines {
		b.WriteString(line)
		if !strings.HasSuffix(line, "\n") {
			b.WriteByte('\n')
		}
	}
	b.WriteString("}")
	return b.String()
}
