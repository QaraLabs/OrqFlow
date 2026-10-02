package orqgraph

import (
	"fmt"
	"sort"
	"strings"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
	"github.com/QaraLabs/OrqFlow/packages/go/orqexpr"
)

// Issue is a stable, machine-readable graph diagnostic.
type Issue struct {
	Code    string `json:"code"`
	Path    string `json:"path"`
	ID      string `json:"id,omitempty"`
	Message string `json:"message"`
}

// ValidationError contains deterministic validation diagnostics.
type ValidationError struct{ Issues []Issue }

func (e *ValidationError) Error() string {
	if e == nil || len(e.Issues) == 0 {
		return "invalid workflow graph"
	}
	parts := make([]string, len(e.Issues))
	for i, issue := range e.Issues {
		parts[i] = issue.Path + ": " + issue.Message
	}
	return strings.Join(parts, "; ")
}

// Validate checks the native graph contract without imposing DSL-only cycle
// restrictions. Diagnostics are sorted by path, code, and ID for stable output.
func Validate(d WorkflowDefinition) error {
	issues := validate(d)
	if len(issues) == 0 {
		return nil
	}
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Path != issues[j].Path {
			return issues[i].Path < issues[j].Path
		}
		if issues[i].Code != issues[j].Code {
			return issues[i].Code < issues[j].Code
		}
		return issues[i].ID < issues[j].ID
	})
	return &ValidationError{Issues: issues}
}

func validate(d WorkflowDefinition) []Issue {
	var out []Issue
	add := func(code, path, id, msg string) {
		out = append(out, Issue{Code: code, Path: path, ID: id, Message: msg})
	}
	if d.SchemaVersion != SchemaVersion {
		add("schema_version", "schemaVersion", "", fmt.Sprintf("schemaVersion must be %q", SchemaVersion))
	}
	if d.Semantics != SemanticsBPMN {
		add("semantics", "semantics", "", fmt.Sprintf("semantics must be %q", SemanticsBPMN))
	}
	if strings.TrimSpace(d.Name) == "" {
		add("required", "name", "", "workflow name is required")
	}
	if len(d.Blocks) == 0 {
		add("required", "blocks", "", "workflow must contain blocks")
	}
	blocks := map[string]BlockSpec{}
	edges := map[string]string{}
	nodeIDs := map[string]bool{}
	for _, block := range d.Blocks {
		if block.ID != "" {
			nodeIDs[block.ID] = true
		}
	}
	for i, b := range d.Blocks {
		p := blockPath(b, i)
		if b.ID == "" {
			add("required", p+".id", "", "block id is required")
			continue
		}
		if _, ok := blocks[b.ID]; ok {
			add("duplicate_id", p+".id", b.ID, "block id is duplicated")
		} else {
			blocks[b.ID] = b
		}
		if !knownKind(b.Kind) {
			add("unknown_kind", p+".kind", b.ID, fmt.Sprintf("unknown block kind %q", b.Kind))
		}
		if b.Retry != nil && b.Retry.MaxAttempts < 1 {
			add("retry", p+".retry.maxAttempts", b.ID, "maxAttempts must be at least 1")
		}
		if b.Retry != nil && b.Retry.Backoff != "" {
			if err := orqcontract.ValidateDurationExpression(b.Retry.Backoff); err != nil {
				add("retry", p+".retry.backoff", b.ID, err.Error())
			}
		}
		if b.Duration != "" && durationKind(b.Kind) {
			if err := orqcontract.ValidateDurationExpression(b.Duration); err != nil {
				add("duration", p+".duration", b.ID, err.Error())
			}
		}
		if b.Kind == BlockKindTimer && strings.TrimSpace(b.Duration) == "" && b.ThrowKind != "conditionCatch" {
			add("duration", p+".duration", b.ID, "timer duration is required")
		}
		if (b.Kind == BlockKindService || b.Kind == BlockKindReceive) && strings.TrimSpace(b.Topic) == "" {
			add("topic", p+".topic", b.ID, "topic is required")
		}
		terminal := b.Kind == BlockKindEnd || b.Kind == BlockKindFinish || b.Kind == BlockKindKill
		if terminal && len(b.Outgoing) > 0 {
			add("terminal_outgoing", p+".outgoing", b.ID, "terminal block cannot have outgoing flows")
		}
		if !terminal && len(b.Outgoing) == 0 {
			add("missing_outgoing", p+".outgoing", b.ID, "nonterminal block must have an outgoing flow")
		}
		if b.EndStatus != "" {
			validEndStatus := (b.Kind == BlockKindEnd && (b.EndStatus == "token" || b.EndStatus == "terminate")) || (b.Kind == BlockKindKill && b.EndStatus == "terminate")
			if !validEndStatus {
				add("end_status", p+".endStatus", b.ID, "endStatus is token or terminate on end blocks; kill blocks use terminate")
			}
		}
		validateThrow(b, p, add)
		if b.Kind == BlockKindSubprocess && b.ChildStart == "" {
			add("child_start", p+".childStart", b.ID, "subprocess childStart is required")
		}
		if b.Kind != BlockKindSubprocess && b.ChildStart != "" {
			add("unsupported_field", p+".childStart", b.ID, "childStart is only valid on subprocess blocks")
		}
		if b.SourceKind != "" && !knownSourceKind(b.SourceKind) {
			add("source_kind", p+".sourceKind", b.ID, fmt.Sprintf("unsupported sourceKind %q", b.SourceKind))
		}
		if b.SourceKind == "boundaryEvent" && b.Kind != BlockKindTask {
			add("boundary_kind", p+".kind", b.ID, "boundaryEvent source must be a task block")
		}
		if b.SourceKind == "userTask" && (b.Task == "" || b.Mode != "manual") {
			add("user_task", p+".task", b.ID, "userTask requires a task topic and manual mode")
		}
		if b.HumanTask != nil {
			if b.Kind != BlockKindTask || b.Task == "" || b.Mode != "manual" {
				add("human_task", p+".humanTask", b.ID, "human task metadata requires a manual task")
			}
			for key, value := range map[string]string{"assignee": b.HumanTask.Assignee, "candidateUsers": b.HumanTask.CandidateUsers, "candidateGroups": b.HumanTask.CandidateGroups, "formKey": b.HumanTask.FormKey, "dueDate": b.HumanTask.DueDate, "followUpDate": b.HumanTask.FollowUpDate} {
				if strings.HasPrefix(value, "${") || strings.HasPrefix(value, "#{") {
					if err := validateExpression(value); err != nil {
						add("expression", p+".humanTask."+key, b.ID, err.Error())
					}
				}
			}
		}
		if knownSourceKind(b.SourceKind) && !sourceKindCompatibility(b.SourceKind, b.Kind) {
			add("source_kind_mismatch", p+".sourceKind", b.ID, "sourceKind does not match the block kind")
		}
		if err := validateMappings(b.InputMappings); err != nil {
			add("mapping", p+".inputMappings", b.ID, err.Error())
		}
		if err := validateMappings(b.OutputMappings); err != nil {
			add("mapping", p+".outputMappings", b.ID, err.Error())
		}
		for ei, e := range b.Outgoing {
			ep := fmt.Sprintf("%s.outgoing[%d]", p, ei)
			if e.ID == "" {
				add("required", ep+".id", b.ID, "edge id is required")
			} else if nodeIDs[e.ID] {
				add("duplicate_id", ep+".id", e.ID, "edge id collides with a block id")
			} else if first, ok := edges[e.ID]; ok {
				add("duplicate_id", ep+".id", e.ID, "edge id is duplicated (first used at "+first+")")
			} else {
				edges[e.ID] = ep
			}
			if e.From != b.ID {
				add("edge_from", ep+".from", e.ID, "edge from must match its containing block id")
			}
			to, ok := blocks[e.To]
			if !ok { // resolved after all IDs are indexed
				_ = to
			}
			if e.Condition != "" {
				if err := validateExpression(e.Condition); err != nil {
					add("expression", ep+".condition", e.ID, err.Error())
				}
			}
			if e.Duration != "" {
				if err := orqcontract.ValidateDurationExpression(e.Duration); err != nil {
					add("duration", ep+".duration", e.ID, err.Error())
				}
			}
			if e.WaitTopic != "" && strings.TrimSpace(e.WaitTopic) == "" {
				add("topic", ep+".waitTopic", e.ID, "waitTopic must not be blank")
			}
		}
	}
	// Resolve references once all declarations are known; declaration order is irrelevant.
	for i, b := range d.Blocks {
		p := blockPath(b, i)
		if b.ParentID != "" {
			if parent, ok := blocks[b.ParentID]; !ok {
				add("missing_parent", p+".parentId", b.ID, "parent subprocess does not exist")
			} else if parent.Kind != BlockKindSubprocess {
				add("parent_kind", p+".parentId", b.ID, "parent must be a subprocess")
			}
		}
		for j, e := range b.Outgoing {
			if target, ok := blocks[e.To]; !ok {
				add("missing_target", fmt.Sprintf("%s.outgoing[%d].to", p, j), e.ID, "edge target does not exist")
			} else if target.ParentID != b.ParentID {
				add("cross_scope", fmt.Sprintf("%s.outgoing[%d].to", p, j), e.ID, "sequence flow cannot cross containment scopes")
			}
		}
		if b.FailTarget != "" {
			if target, ok := blocks[b.FailTarget]; !ok {
				add("missing_target", p+".failTarget", b.ID, "fail target does not exist")
			} else if target.ParentID != b.ParentID {
				add("cross_scope", p+".failTarget", b.ID, "fail target cannot cross containment scopes")
			}
		}
		for j, route := range b.ErrorRoutes {
			path := fmt.Sprintf("%s.errorRoutes[%d]", p, j)
			if strings.TrimSpace(route.Error) == "" {
				add("required", path+".error", b.ID, "error route code is required")
			}
			if target, ok := blocks[route.Target]; !ok {
				add("missing_target", path+".target", b.ID, "error route target does not exist")
			} else if target.ParentID != b.ParentID {
				add("cross_scope", path+".target", b.ID, "error route cannot cross containment scopes")
			}
		}
	}
	// Each container is a process scope with one local entry. ParentID names the
	// containing subprocess, while top-level starts have an empty ParentID.
	starts := map[string][]string{}
	for _, b := range d.Blocks {
		if b.Kind == BlockKindStart {
			starts[b.ParentID] = append(starts[b.ParentID], b.ID)
		}
	}
	if len(starts[""]) != 1 {
		add("start_count", "blocks", "", fmt.Sprintf("top-level scope must contain exactly one start, found %d", len(starts[""])))
	}
	for parent, sub := range blocks {
		if sub.Kind != BlockKindSubprocess {
			continue
		}
		local := starts[parent]
		if len(local) != 1 {
			add("start_count", "blocks", parent, fmt.Sprintf("subprocess scope must contain exactly one start, found %d", len(local)))
		}
		if len(local) == 1 && sub.ChildStart != local[0] {
			add("child_start", "blocks."+parent+".childStart", parent, "childStart must identify the subprocess scope start")
		}
		if _, ok := blocks[sub.ChildStart]; !ok {
			add("missing_child_start", "blocks."+parent+".childStart", parent, "childStart does not exist")
		} else if blocks[sub.ChildStart].ParentID != parent {
			add("child_start_scope", "blocks."+parent+".childStart", parent, "childStart must belong to this subprocess scope")
		}
	}
	for scope, ids := range starts {
		if scope != "" {
			if _, ok := blocks[scope]; !ok {
				add("missing_parent", "blocks", scope, "start references missing parent subprocess")
			}
			_ = ids
		}
	}
	// Parent chains must be acyclic and terminate at top level.
	for _, b := range d.Blocks {
		seen := map[string]bool{b.ID: true}
		cur := b
		for cur.ParentID != "" {
			if seen[cur.ParentID] {
				add("containment_cycle", "blocks."+b.ID+".parentId", b.ID, "subprocess containment contains a cycle")
				break
			}
			seen[cur.ParentID] = true
			next, ok := blocks[cur.ParentID]
			if !ok {
				break
			}
			cur = next
		}
	}
	// Validate gateway routing metadata and refuse condition/default semantics on
	// kinds whose runtime contract does not interpret them.
	for i, b := range d.Blocks {
		p := blockPath(b, i)
		validateRouting(b, p, add)
	}
	validateScopes(d.Scopes, blocks, add)
	validateReachability(d, blocks, add)
	return out
}

func knownKind(k BlockKind) bool {
	switch k {
	case BlockKindStart, BlockKindDefault, BlockKindTask, BlockKindService, BlockKindReceive, BlockKindExclusiveGateway, BlockKindLoopGateway, BlockKindParallelGateway, BlockKindInclusiveGateway, BlockKindChoose, BlockKindFork, BlockKindJoin, BlockKindRace, BlockKindEnd, BlockKindTimer, BlockKindSubprocess, BlockKindKill, BlockKindFinish:
		return true
	}
	return false
}

func blockPath(b BlockSpec, index int) string {
	if b.ID == "" {
		return fmt.Sprintf("blocks[%d]", index)
	}
	return "blocks." + b.ID
}

func knownSourceKind(kind string) bool {
	switch kind {
	case "startEvent", "endEvent", "intermediateCatchEvent", "intermediateThrowEvent", "boundaryEvent", "serviceTask", "receiveTask", "task", "userTask", "manualTask", "exclusiveGateway", "inclusiveGateway", "parallelGateway", "subProcess":
		return true
	default:
		return false
	}
}

func sourceKindCompatibility(source string, kind BlockKind) bool {
	switch source {
	case "":
		return true
	case "startEvent":
		return kind == BlockKindStart
	case "endEvent":
		return kind == BlockKindEnd || kind == BlockKindKill
	case "intermediateCatchEvent":
		return kind == BlockKindTimer || kind == BlockKindReceive
	case "intermediateThrowEvent":
		return kind == BlockKindTask
	case "boundaryEvent":
		return kind == BlockKindTask
	case "serviceTask":
		return kind == BlockKindService
	case "receiveTask":
		return kind == BlockKindReceive
	case "task", "userTask", "manualTask":
		return kind == BlockKindTask
	case "exclusiveGateway":
		return kind == BlockKindExclusiveGateway || kind == BlockKindChoose || kind == BlockKindLoopGateway
	case "inclusiveGateway":
		return kind == BlockKindInclusiveGateway || kind == BlockKindChoose
	case "parallelGateway":
		return kind == BlockKindParallelGateway || kind == BlockKindFork || kind == BlockKindJoin
	case "subProcess":
		return kind == BlockKindSubprocess
	default:
		return false
	}
}

func durationKind(k BlockKind) bool {
	return k == BlockKindTimer || k == BlockKindLoopGateway || k == BlockKindReceive
}

func validateThrow(b BlockSpec, path string, add func(string, string, string, string)) {
	if b.ThrowKind == "" && b.ThrowCode != "" {
		add("unsupported_field", path+".throwCode", b.ID, "throwCode requires a supported throwKind")
		return
	}
	switch b.ThrowKind {
	case "":
		return
	case "terminate":
		if b.Kind != BlockKindKill || b.ThrowCode != "" {
			add("throw_kind", path+".throwKind", b.ID, "terminate is supported on kill blocks without throwCode")
		}
	case "error", "escalation":
		if b.Kind == BlockKindTask {
			add("throw_kind", path+".throwKind", b.ID, "task blocks cannot throw errors or escalations; use an end block")
		} else if b.Kind != BlockKindEnd && b.Kind != BlockKindKill {
			add("throw_kind", path+".throwKind", b.ID, "error and escalation throws require an end or kill block")
		}
		if strings.TrimSpace(b.ThrowCode) == "" {
			add("throw_code", path+".throwCode", b.ID, "error or escalation throw requires a code")
		}
	case "conditionCatch":
		if b.Kind != BlockKindTimer {
			add("throw_kind", path+".throwKind", b.ID, "conditionCatch requires a timer block")
		}
		if strings.TrimSpace(b.ThrowCode) == "" {
			add("throw_code", path+".throwCode", b.ID, "conditionCatch requires a condition expression")
		} else if err := validateExpression(b.ThrowCode); err != nil {
			add("expression", path+".throwCode", b.ID, err.Error())
		}
	default:
		add("throw_kind", path+".throwKind", b.ID, fmt.Sprintf("unsupported throwKind %q", b.ThrowKind))
	}
}

func validateExpression(s string) error {
	return orqexpr.Validate(s)
}

func validateMappings(ms []Mapping) error {
	seen := map[string]bool{}
	for _, m := range ms {
		if strings.TrimSpace(m.Name) == "" {
			return fmt.Errorf("mapping name is required")
		}
		if seen[m.Name] {
			return fmt.Errorf("mapping name %q is duplicated", m.Name)
		}
		seen[m.Name] = true
		if m.Expression != "" && m.Value != nil {
			return fmt.Errorf("mapping %q cannot define both expression and value", m.Name)
		}
		if m.Expression != "" {
			if err := validateExpression(m.Expression); err != nil {
				return fmt.Errorf("mapping %q: %w", m.Name, err)
			}
		}
	}
	return nil
}

func validateRouting(b BlockSpec, path string, add func(string, string, string, string)) {
	branching := b.Kind == BlockKindExclusiveGateway || b.Kind == BlockKindInclusiveGateway || b.Kind == BlockKindChoose || b.Kind == BlockKindLoopGateway || b.Kind == BlockKindRace
	defaults := 0
	for i, e := range b.Outgoing {
		p := fmt.Sprintf("%s.outgoing[%d]", path, i)
		if e.IsDefault {
			defaults++
			if e.Condition != "" {
				add("default_condition", p+".condition", e.ID, "default edge cannot have a condition")
			}
		}
		if !branching && (e.Condition != "" || e.IsDefault || e.LoopRole != "") {
			add("unsupported_routing", p, b.ID, "condition, default, and loopRole are unsupported on this block kind")
		}
		if e.LoopRole != "" && b.Kind != BlockKindLoopGateway {
			add("unsupported_routing", p+".loopRole", e.ID, "loopRole is only valid on loop gateways")
		}
	}
	if defaults > 1 {
		add("multiple_defaults", path+".outgoing", b.ID, "gateway can define at most one default edge")
	}
	if b.Kind == BlockKindExclusiveGateway || b.Kind == BlockKindInclusiveGateway || b.Kind == BlockKindChoose {
		for i, e := range b.Outgoing {
			if !e.IsDefault && strings.TrimSpace(e.Condition) == "" {
				add("missing_condition", fmt.Sprintf("%s.outgoing[%d].condition", path, i), e.ID, "non-default gateway edge requires a condition")
			}
		}
	}
}

func validateScopes(scopes []ScopeSpec, blocks map[string]BlockSpec, add func(string, string, string, string)) {
	seen := map[string]bool{}
	for i, s := range scopes {
		p := fmt.Sprintf("scopes[%d]", i)
		if s.ID != "" {
			p = "scopes." + s.ID
		}
		if s.ID == "" {
			add("required", p+".id", "", "scope id is required")
		}
		if seen[s.ID] {
			add("duplicate_id", p+".id", s.ID, "scope id is duplicated")
		}
		seen[s.ID] = true
		activity, ok := blocks[s.ActivityID]
		if s.ActivityID == "" {
			add("required", p+".activityId", s.ID, "scope activityId is required")
		} else if !ok {
			add("missing_activity", p+".activityId", s.ID, "scope activity does not exist")
		} else if !scopeActivityKind(activity.Kind) {
			add("activity_kind", p+".activityId", s.ID, "scope activity must be a task, service, receive, or subprocess")
		}
		members := map[string]bool{}
		for j, id := range s.Blocks {
			mp := fmt.Sprintf("%s.blocks[%d]", p, j)
			if _, ok := blocks[id]; !ok {
				add("missing_scope_block", mp, id, "scope block does not exist")
			}
			if members[id] {
				add("duplicate_scope_block", mp, id, "scope block is duplicated")
			}
			members[id] = true
		}
		for j, in := range s.Interrupts {
			ip := fmt.Sprintf("%s.interrupts[%d]", p, j)
			if in.ID == "" {
				add("required", ip+".id", s.ID, "interrupt id is required")
			}
			if _, ok := blocks[in.Target]; !ok {
				add("missing_target", ip+".target", in.ID, "interrupt target does not exist")
			}
			if in.Duration != "" {
				if err := orqcontract.ValidateDurationExpression(in.Duration); err != nil {
					add("duration", ip+".duration", in.ID, err.Error())
				}
			}
			if in.Condition != "" {
				if err := validateExpression(in.Condition); err != nil {
					add("expression", ip+".condition", in.ID, err.Error())
				}
			}
			if in.ErrorCode != "" && in.EscalationCode != "" {
				add("interrupt_type", ip, in.ID, "interrupt cannot define both errorCode and escalationCode")
			}
			if in.NonInterrupting {
				add("unsupported_non_interrupting_boundary", ip+".nonInterrupting", in.ID, "non-interrupting boundary events are not supported")
			}
			if in.Duration == "" && in.Condition == "" && in.ErrorCode == "" && in.EscalationCode == "" {
				add("interrupt_trigger", ip, in.ID, "interrupt requires a timer, condition, error, or escalation trigger")
			}
			if in.ID != "" {
				if node, ok := blocks[in.ID]; !ok {
					add("missing_boundary", ip+".id", in.ID, "interrupt boundary node does not exist")
				} else if node.SourceKind != "boundaryEvent" || node.Kind != BlockKindTask {
					add("boundary_kind", ip+".id", in.ID, "interrupt id must reference a boundaryEvent task")
				}
			}
			triggerCount := 0
			for _, trigger := range []string{in.Duration, in.Condition, in.ErrorCode, in.EscalationCode} {
				if trigger != "" {
					triggerCount++
				}
			}
			if triggerCount > 1 {
				add("interrupt_trigger", ip, in.ID, "interrupt must define exactly one trigger")
			}
		}
	}
}

func scopeActivityKind(kind BlockKind) bool {
	return kind == BlockKindTask || kind == BlockKindService || kind == BlockKindReceive || kind == BlockKindSubprocess
}

func validateReachability(d WorkflowDefinition, blocks map[string]BlockSpec, add func(string, string, string, string)) {
	visited := map[string]bool{}
	queue := []string{}
	for _, b := range d.Blocks {
		if b.Kind == BlockKindStart && b.ParentID == "" {
			queue = append(queue, b.ID)
			break
		}
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if visited[id] {
			continue
		}
		b, ok := blocks[id]
		if !ok {
			continue
		}
		visited[id] = true
		queue = append(queue, reachabilityTargets(b)...)
		if b.Kind == BlockKindSubprocess {
			queue = append(queue, b.ChildStart)
		}
		normalCompletion := b.Kind == BlockKindFinish || b.Kind == BlockKindEnd && b.EndStatus != "terminate"
		if normalCompletion && b.ParentID != "" {
			queue = append(queue, blocks[b.ParentID].OutgoingTargets()...)
		}
	}
	for _, s := range d.Scopes {
		if visited[s.ActivityID] {
			queue = append(queue, s.Blocks...)
			for _, interrupt := range s.Interrupts {
				if node, ok := blocks[interrupt.ID]; ok && node.SourceKind == "boundaryEvent" {
					queue = append(queue, interrupt.ID)
				}
			}
			queue = append(queue, s.InterruptTargets()...)
		}
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if visited[id] {
			continue
		}
		b, ok := blocks[id]
		if !ok {
			continue
		}
		visited[id] = true
		queue = append(queue, reachabilityTargets(b)...)
		if b.Kind == BlockKindSubprocess {
			queue = append(queue, b.ChildStart)
		}
	}
	for _, b := range d.Blocks {
		if !visited[b.ID] {
			add("unreachable", "blocks."+b.ID, b.ID, "block is unreachable from the top-level start")
		}
	}
}

func (b BlockSpec) OutgoingTargets() []string {
	out := make([]string, 0, len(b.Outgoing))
	for _, e := range b.Outgoing {
		out = append(out, e.To)
	}
	return out
}

func reachabilityTargets(b BlockSpec) []string {
	targets := b.OutgoingTargets()
	if b.FailTarget != "" {
		targets = append(targets, b.FailTarget)
	}
	for _, route := range b.ErrorRoutes {
		targets = append(targets, route.Target)
	}
	return targets
}

func (s ScopeSpec) InterruptTargets() []string {
	out := make([]string, 0, len(s.Interrupts))
	for _, i := range s.Interrupts {
		out = append(out, i.Target)
	}
	return out
}
