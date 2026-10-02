// Package orqbpmn imports executable BPMN 2.0 processes into OrqFlow's native graph model.
package orqbpmn

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

const camundaNS = "http://camunda.org/schema/1.0/bpmn"

type Diagnostic struct {
	ID      string `json:"id,omitempty"`
	Code    string `json:"code"`
	Message string `json:"message"`
}
type Report struct {
	ExecutableElements int          `json:"executableElements"`
	Flows              int          `json:"flows"`
	MappedIDs          []string     `json:"mappedIds"`
	Diagnostics        []Diagnostic `json:"diagnostics"`
}
type Result struct {
	Definition orqgraph.WorkflowDefinition `json:"definition"`
	Report     Report                      `json:"report"`
}

type element struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Children []*element `xml:"-"`
	Text     string     `xml:"-"`
}

func (e *element) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	e.XMLName = start.Name
	e.Attrs = append(e.Attrs, start.Attr...)
	for {
		t, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch x := t.(type) {
		case xml.StartElement:
			c := new(element)
			if err = d.DecodeElement(c, &x); err != nil {
				return err
			}
			e.Children = append(e.Children, c)
		case xml.CharData:
			e.Text += string(x)
		case xml.EndElement:
			if x.Name == start.Name {
				return nil
			}
		}
	}
}

func (e *element) attr(name string) string {
	for _, a := range e.Attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func (e *element) camunda(name string) string {
	for _, a := range e.Attrs {
		if a.Name.Space == camundaNS && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func (e *element) child(name string) *element {
	for _, c := range e.Children {
		if c.XMLName.Local == name {
			return c
		}
	}
	return nil
}

func all(e *element, f func(*element)) {
	f(e)
	for _, c := range e.Children {
		all(c, f)
	}
}

var executable = map[string]bool{"startEvent": true, "endEvent": true, "intermediateCatchEvent": true, "intermediateThrowEvent": true, "boundaryEvent": true, "serviceTask": true, "receiveTask": true, "task": true, "userTask": true, "scriptTask": true, "businessRuleTask": true, "sendTask": true, "manualTask": true, "exclusiveGateway": true, "inclusiveGateway": true, "parallelGateway": true, "eventBasedGateway": true, "complexGateway": true, "subProcess": true, "callActivity": true, "transaction": true, "sequenceFlow": true}

// Import converts one executable BPMN process. Any executable construct that cannot
// be represented is returned as a diagnostic, never silently discarded.
func Import(data []byte) (*Result, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	root := new(element)
	if err := dec.Decode(root); err != nil {
		return nil, fmt.Errorf("parse BPMN XML: %w", err)
	}
	if root.XMLName.Local != "definitions" {
		return nil, fmt.Errorf("expected BPMN definitions, got %s", root.XMLName.Local)
	}
	var processes []*element
	all(root, func(e *element) {
		if e.XMLName.Local == "process" {
			processes = append(processes, e)
		}
	})
	if len(processes) != 1 {
		return nil, fmt.Errorf("expected exactly one process, got %d", len(processes))
	}
	p := processes[0]
	res := &Result{Definition: orqgraph.WorkflowDefinition{SchemaVersion: orqgraph.SchemaVersion, Semantics: orqgraph.SemanticsBPMN, Name: p.attr("id")}, Report: Report{MappedIDs: []string{}, Diagnostics: []Diagnostic{}}}
	if p.attr("isExecutable") != "true" {
		res.Report.Diagnostics = append(res.Report.Diagnostics, Diagnostic{ID: p.attr("id"), Code: "non_executable_process", Message: "process is not marked executable"})
	}
	ids := map[string]*element{}
	parent := map[*element]*element{}
	var walk func(*element, *element)
	walk = func(e, par *element) {
		if par != nil {
			parent[e] = par
		}
		if id := e.attr("id"); id != "" {
			ids[id] = e
		}
		for _, c := range e.Children {
			walk(c, e)
		}
	}
	walk(root, nil)
	// Count executable constructs and reject unsupported executable extension data early.
	all(p, func(e *element) {
		n := e.XMLName.Local
		if executable[n] {
			if n == "sequenceFlow" {
				res.Report.Flows++
			} else {
				res.Report.ExecutableElements++
			}
			if id := e.attr("id"); id != "" {
				res.Report.MappedIDs = append(res.Report.MappedIDs, id)
			}
			checkAttrs(e, &res.Report)
		}
	})
	sort.Strings(res.Report.MappedIDs)
	// Map nodes first, retaining XML declaration order (including nested scopes).
	var nodes []*element
	all(p, func(e *element) {
		if executable[e.XMLName.Local] && e.XMLName.Local != "sequenceFlow" {
			nodes = append(nodes, e)
		}
	})
	scopeBySub := map[string]string{}
	scopeContents := map[string][]string{}
	boundaryScopes := map[string][]orqgraph.ScopeInterruptSpec{}
	for _, e := range nodes {
		id := e.attr("id")
		if id == "" {
			res.Report.Diagnostics = append(res.Report.Diagnostics, Diagnostic{Code: "missing_id", Message: "executable element has no id"})
			continue
		}
		kind, ok := mapKind(e.XMLName.Local)
		if !ok {
			diag(&res.Report, id, "unsupported_element", "executable element kind is not supported")
			continue
		}
		b := orqgraph.BlockSpec{ID: id, SourceKind: e.XMLName.Local, Title: first(e.attr("name"), id), Kind: kind, Input: orqgraph.EntrySpec{}}
		b.AsyncBefore = strings.EqualFold(e.camunda("asyncBefore"), "true")
		b.AsyncAfter = strings.EqualFold(e.camunda("asyncAfter"), "true")
		if e.XMLName.Local == "userTask" {
			b.Task, b.Mode = id, "manual"
			b.HumanTask = &orqgraph.HumanTaskSpec{
				Assignee: e.camunda("assignee"), CandidateUsers: e.camunda("candidateUsers"),
				CandidateGroups: e.camunda("candidateGroups"), FormKey: e.camunda("formKey"),
				DueDate: e.camunda("dueDate"), FollowUpDate: e.camunda("followUpDate"),
			}
		}
		if e.XMLName.Local == "scriptTask" || e.XMLName.Local == "businessRuleTask" || e.XMLName.Local == "sendTask" {
			diag(&res.Report, id, "unsupported_activity", "activity implementation must be supplied as an external service task")
		}
		if s := nearestSubprocess(e, parent); s != nil {
			b.ParentID = s.attr("id")
			for q := s; q != nil; q = nearestSubprocess(q, parent) {
				scopeContents[q.attr("id")] = append(scopeContents[q.attr("id")], id)
			}
		}
		if shp := shapeFor(root, id); shp != nil {
			position, err := shapePosition(shp)
			if err != nil {
				diag(&res.Report, id, "invalid_di_bounds", err.Error())
			} else {
				b.Position = position
			}
		}
		if e.XMLName.Local == "serviceTask" {
			b.Topic = e.camunda("topic")
			if impl := e.camunda("type"); impl != "" && impl != "external" {
				diag(&res.Report, id, "unsupported_service_implementation", "only Camunda external service tasks are supported")
			}
			if b.Topic == "" {
				diag(&res.Report, id, "missing_topic", "external service task has no Camunda topic")
			}
		}
		if e.XMLName.Local == "receiveTask" {
			if ref := e.attr("messageRef"); ref != "" {
				if m := ids[ref]; m != nil {
					b.Topic = first(m.attr("name"), ref)
				} else {
					diag(&res.Report, id, "unresolved_message", "receive task messageRef does not resolve")
				}
			} else {
				b.Topic = id
			}
		}
		if e.XMLName.Local == "subProcess" {
			b.ChildStart = firstChildStart(e)
			if b.ChildStart == "" {
				diag(&res.Report, id, "missing_subprocess_start", "subprocess has no direct start event")
			}
			scopeBySub[id] = id + "::scope"
			if strings.EqualFold(e.attr("triggeredByEvent"), "true") {
				diag(&res.Report, id, "unsupported_event_subprocess", "event-triggered subprocesses are not supported")
			}
		}
		if e.XMLName.Local == "startEvent" {
			if err := checkStartEvent(e); err != nil {
				diag(&res.Report, id, "unsupported_start_event", err.Error())
			}
		}
		if e.XMLName.Local == "callActivity" || e.XMLName.Local == "transaction" {
			diag(&res.Report, id, "unsupported_activity", "call activities and transactions are not supported")
		}
		switch e.XMLName.Local {
		case "exclusiveGateway":
			b.Gateway = &orqgraph.GatewaySpec{Mode: orqgraph.GatewayModeExclusive}
		case "inclusiveGateway":
			b.Gateway = &orqgraph.GatewaySpec{Mode: orqgraph.GatewayModeInclusive}
		case "parallelGateway":
			b.Gateway = &orqgraph.GatewaySpec{Mode: orqgraph.GatewayModeParallel}
		case "eventBasedGateway", "complexGateway":
			diag(&res.Report, id, "unsupported_gateway", "gateway kind is not supported")
		}
		if e.XMLName.Local == "endEvent" {
			b.EndStatus = "token"
			if e.child("terminateEventDefinition") != nil {
				b.EndStatus = "terminate"
				b.Kind = orqgraph.BlockKindKill
			}
			if err := throwInfo(e, &b, ids); err != nil {
				diag(&res.Report, id, "unsupported_throw", err.Error())
			}
		}
		if e.XMLName.Local == "intermediateThrowEvent" {
			hasDefinition := false
			for _, child := range e.Children {
				if strings.HasSuffix(child.XMLName.Local, "EventDefinition") {
					hasDefinition = true
					break
				}
			}
			if hasDefinition {
				if err := throwInfo(e, &b, ids); err != nil {
					diag(&res.Report, id, "unsupported_throw", err.Error())
				} else {
					diag(&res.Report, id, "unsupported_intermediate_throw", "intermediate throw event behavior is not supported; only linear pass-through nodes can be imported")
				}
			}
		}
		if e.XMLName.Local == "intermediateCatchEvent" {
			if err := throwInfo(e, &b, ids); err != nil {
				diag(&res.Report, id, "unsupported_catch", err.Error())
			}
		}
		if e.XMLName.Local == "boundaryEvent" {
			if err := checkBoundaryDefinitions(e); err != nil {
				diag(&res.Report, id, "unsupported_boundary", err.Error())
			}
			attached := e.attr("attachedToRef")
			if !hasBlockID(nodes, attached) {
				diag(&res.Report, id, "unresolved_boundary_attachment", "boundary event attachment does not resolve")
			}
			boundaryScopes[attached] = append(boundaryScopes[attached], boundarySpec(e, id, ids))
		}
		b.InputMappings, b.OutputMappings = parseMappings(e, &res.Report, id)
		res.Definition.Blocks = append(res.Definition.Blocks, b)
	}
	// Flow edges are attached after blocks and preserve source XML edge order.
	for _, f := range flowElements(p) {
		id := f.attr("id")
		from, to := f.attr("sourceRef"), f.attr("targetRef")
		edge := orqgraph.FlowEdgeSpec{ID: id, From: from, To: to, Label: f.attr("name"), IsDefault: isDefault(ids[from], id)}
		if ce := f.child("conditionExpression"); ce != nil {
			if edge.IsDefault {
				diag(&res.Report, id, "condition_on_default_flow", "BPMN default flow cannot have a condition")
			} else {
				edge.Condition = normalizeCondition(strings.TrimSpace(ce.Text))
			}
			if ce.attr("language") != "" {
				diag(&res.Report, id, "unsupported_expression_language", "condition language is not the supported default expression language")
			}
		}
		if src := ids[from]; src != nil && (src.XMLName.Local == "exclusiveGateway" || src.XMLName.Local == "inclusiveGateway") && !edge.IsDefault && edge.Condition == "" {
			edge.Condition = "true"
		}
		if !hasBlock(res.Definition.Blocks, from) || !hasBlock(res.Definition.Blocks, to) {
			diag(&res.Report, id, "unresolved_flow", "sequence flow source or target is not mapped")
		}
		addEdge(&res.Definition, edge)
	}
	// Camunda 7 treats the sole unconditional route of an exclusive split
	// without an explicit default as its default (even when declared first).
	// Treating it as `true` would incorrectly preempt later conditions.
	for i := range res.Definition.Blocks {
		block := &res.Definition.Blocks[i]
		if block.Kind != orqgraph.BlockKindExclusiveGateway || len(block.Outgoing) < 2 {
			continue
		}
		defaultID := ids[block.ID].attr("default")
		unconditional := -1
		for j, edge := range block.Outgoing {
			if edge.IsDefault || ids[edge.ID].child("conditionExpression") != nil {
				continue
			}
			if unconditional >= 0 || defaultID != "" {
				diag(&res.Report, block.ID, "ambiguous_gateway_default", "exclusive split has more than one unconditional/default route")
			}
			unconditional = j
		}
		if unconditional >= 0 && defaultID == "" {
			block.Outgoing[unconditional].IsDefault = true
			block.Outgoing[unconditional].Condition = ""
		}
	}
	for _, e := range nodes {
		sid := e.attr("id")
		if e.XMLName.Local == "subProcess" {
			members := append([]string{sid}, scopeContents[sid]...)
			res.Definition.Scopes = append(res.Definition.Scopes, orqgraph.ScopeSpec{ID: scopeBySub[sid], ActivityID: sid, Blocks: members, Interrupts: boundaryScopes[sid]})
		} else if interrupts := boundaryScopes[sid]; len(interrupts) > 0 {
			res.Definition.Scopes = append(res.Definition.Scopes, orqgraph.ScopeSpec{ID: sid + "::boundary", ActivityID: sid, Blocks: []string{sid}, Interrupts: interrupts})
		}
	}
	// Boundary events are represented by their parent scope; their nodes still carry outgoing routes.
	for _, b := range res.Definition.Blocks {
		if b.Kind == orqgraph.BlockKindStart && res.Definition.Entry.Description == "" {
			res.Definition.Entry.Description = "BPMN process entry"
		}
	}
	if len(res.Definition.Blocks) == 0 {
		return nil, fmt.Errorf("process contains no executable nodes")
	}
	sort.SliceStable(res.Report.Diagnostics, func(i, j int) bool {
		if res.Report.Diagnostics[i].ID == res.Report.Diagnostics[j].ID {
			return res.Report.Diagnostics[i].Code < res.Report.Diagnostics[j].Code
		}
		return res.Report.Diagnostics[i].ID < res.Report.Diagnostics[j].ID
	})
	if len(res.Report.Diagnostics) > 0 {
		return res, fmt.Errorf("BPMN import produced %d diagnostic(s)", len(res.Report.Diagnostics))
	}
	return res, nil
}

func checkAttrs(e *element, r *Report) {
	all(e, func(child *element) {
		if child == e {
			return
		}
		switch child.XMLName.Local {
		case "dataInputAssociation", "dataOutputAssociation":
			diag(r, e.attr("id"), "unsupported_data_association", child.XMLName.Local+" is not represented")
		}
	})
	allowed := map[string]bool{"id": true, "name": true, "sourceRef": true, "targetRef": true, "default": true, "attachedToRef": true, "cancelActivity": true, "messageRef": true, "triggeredByEvent": true, "gatewayDirection": true, "camunda:type": true, "camunda:topic": true, "camunda:asyncBefore": true, "camunda:asyncAfter": true, "camunda:exclusive": true}
	if e.XMLName.Local == "userTask" {
		for _, key := range []string{"assignee", "candidateUsers", "candidateGroups", "formKey", "dueDate", "followUpDate"} {
			allowed["camunda:"+key] = true
		}
	}
	for _, a := range e.Attrs {
		key := a.Name.Local
		if a.Name.Space == camundaNS {
			key = "camunda:" + key
		}
		if !allowed[key] {
			diag(r, e.attr("id"), "unsupported_attribute", "unsupported executable attribute: "+key)
		} else if key == "camunda:exclusive" {
			diag(r, e.attr("id"), "unsupported_extension", "Camunda exclusive job configuration is not represented")
		}
	}
	local := e.XMLName.Local
	for attr, allowedOn := range map[string]string{"default": "gateway", "attachedToRef": "boundaryEvent", "cancelActivity": "boundaryEvent", "messageRef": "receiveTask", "gatewayDirection": "gateway", "isInterrupting": "startEvent", "triggeredByEvent": "subProcess"} {
		allowed := local == allowedOn
		if attr == "gatewayDirection" {
			allowed = local == "exclusiveGateway" || local == "parallelGateway" || local == "inclusiveGateway"
		}
		if attr == "default" {
			allowed = local == "exclusiveGateway" || local == "inclusiveGateway"
		}
		if e.attr(attr) != "" && !allowed {
			diag(r, e.attr("id"), "unsupported_attribute", attr+" is not valid on this executable element")
		}
	}
	if local == "startEvent" && e.attr("isInterrupting") != "" && !strings.EqualFold(e.attr("isInterrupting"), "true") {
		diag(r, e.attr("id"), "unsupported_attribute", "non-interrupting start-event behavior is not supported")
	}
	if local == "boundaryEvent" && e.attr("cancelActivity") != "" {
		cancelActivity := strings.ToLower(e.attr("cancelActivity"))
		if cancelActivity != "true" && cancelActivity != "false" {
			diag(r, e.attr("id"), "unsupported_attribute", "cancelActivity must be a boolean")
		} else if cancelActivity == "false" {
			diag(r, e.attr("id"), "unsupported_non_interrupting_boundary", "non-interrupting boundary events are not supported")
		}
	}
	for _, name := range []string{"asyncBefore", "asyncAfter"} {
		if v := e.camunda(name); v != "" && !strings.EqualFold(v, "true") && !strings.EqualFold(v, "false") {
			diag(r, e.attr("id"), "unsupported_extension", "Camunda async flag must be a boolean")
		}
	}
	if typ := e.camunda("type"); typ != "" && (e.XMLName.Local != "serviceTask" || typ != "external") {
		diag(r, e.attr("id"), "unsupported_extension", "Camunda type is only supported as external on serviceTask")
	}
	if topic := e.camunda("topic"); topic != "" && e.XMLName.Local != "serviceTask" {
		diag(r, e.attr("id"), "unsupported_extension", "Camunda topic is only supported on serviceTask")
	}
	if e.attr("isInterrupting") == "false" {
		diag(r, e.attr("id"), "unsupported_attribute", "non-interrupting start-event behavior is not supported")
	}
	if e.attr("implementation") != "" || e.attr("operationRef") != "" || e.attr("calledElement") != "" || e.attr("completionQuantity") != "" || e.attr("startQuantity") != "" || e.attr("isForCompensation") == "true" {
		diag(r, e.attr("id"), "unsupported_attribute", "executable BPMN attribute is not represented")
	}
	for _, c := range e.Children {
		switch c.XMLName.Local {
		case "extensionElements":
			for _, x := range c.Children {
				if x.XMLName.Local != "inputOutput" {
					diag(r, e.attr("id"), "unsupported_extension", "unsupported executable extension: "+x.XMLName.Local)
				}
			}
		case "documentation", "incoming", "outgoing", "conditionExpression", "timerEventDefinition", "errorEventDefinition", "escalationEventDefinition", "conditionalEventDefinition", "messageEventDefinition", "signalEventDefinition", "linkEventDefinition", "terminateEventDefinition", "cancelEventDefinition", "compensateEventDefinition", "inputOutput", "dataInputAssociation", "dataOutputAssociation", "ioSpecification", "association", "textAnnotation":
		default:
			if !executable[c.XMLName.Local] {
				diag(r, e.attr("id"), "unsupported_executable_child", "unsupported executable child element: "+c.XMLName.Local)
			}
		}
	}
}

func diag(r *Report, id, code, msg string) {
	r.Diagnostics = append(r.Diagnostics, Diagnostic{ID: id, Code: code, Message: msg})
}

func mapKind(n string) (orqgraph.BlockKind, bool) {
	switch n {
	case "startEvent":
		return orqgraph.BlockKindStart, true
	case "endEvent":
		return orqgraph.BlockKindEnd, true
	case "intermediateCatchEvent":
		return orqgraph.BlockKindTimer, true
	case "boundaryEvent":
		return orqgraph.BlockKindTask, true
	case "intermediateThrowEvent":
		return orqgraph.BlockKindTask, true
	case "serviceTask":
		return orqgraph.BlockKindService, true
	case "receiveTask":
		return orqgraph.BlockKindReceive, true
	case "task", "userTask", "manualTask", "scriptTask", "businessRuleTask", "sendTask":
		return orqgraph.BlockKindTask, true
	case "exclusiveGateway", "eventBasedGateway", "complexGateway":
		return orqgraph.BlockKindExclusiveGateway, true
	case "parallelGateway":
		return orqgraph.BlockKindParallelGateway, true
	case "inclusiveGateway":
		return orqgraph.BlockKindInclusiveGateway, true
	case "subProcess", "transaction", "callActivity":
		return orqgraph.BlockKindSubprocess, true
	}
	return "", false
}

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func nearestSubprocess(e *element, parents map[*element]*element) *element {
	for p := parents[e]; p != nil; p = parents[p] {
		if p.XMLName.Local == "subProcess" || p.XMLName.Local == "transaction" {
			return p
		}
	}
	return nil
}

func firstChildStart(e *element) string {
	for _, c := range e.Children {
		if c.XMLName.Local == "startEvent" {
			return c.attr("id")
		}
	}
	return ""
}

func flowElements(e *element) []*element {
	var out []*element
	all(e, func(x *element) {
		if x.XMLName.Local == "sequenceFlow" {
			out = append(out, x)
		}
	})
	return out
}
func isDefault(src *element, flow string) bool { return src != nil && src.attr("default") == flow }
func addEdge(d *orqgraph.WorkflowDefinition, e orqgraph.FlowEdgeSpec) {
	for i := range d.Blocks {
		if d.Blocks[i].ID == e.From {
			d.Blocks[i].Outgoing = append(d.Blocks[i].Outgoing, e)
			return
		}
	}
}

func hasBlock(bs []orqgraph.BlockSpec, id string) bool {
	for _, b := range bs {
		if b.ID == id {
			return true
		}
	}
	return false
}

func hasBlockID(nodes []*element, id string) bool {
	for _, n := range nodes {
		if n.attr("id") == id {
			return true
		}
	}
	return false
}

func normalizeCondition(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "${") && strings.HasSuffix(s, "}") {
		s = s[2 : len(s)-1]
	}
	s = strings.ReplaceAll(s, " eq ", " == ")
	s = strings.ReplaceAll(s, " ne ", " != ")
	s = strings.ReplaceAll(s, " and ", " && ")
	s = strings.ReplaceAll(s, " or ", " || ")
	return strings.TrimSpace(s)
}

func shapeFor(root *element, id string) *element {
	var found *element
	all(root, func(e *element) {
		if e.XMLName.Local == "BPMNShape" && e.attr("bpmnElement") == id {
			found = e
		}
	})
	return found
}

func shapePosition(s *element) (*orqgraph.Position, error) {
	b := s.child("Bounds")
	if b == nil {
		return nil, fmt.Errorf("BPMNShape is missing Bounds")
	}
	parse := func(name string) (float64, error) {
		value := strings.TrimSpace(b.attr(name))
		if value == "" {
			return 0, fmt.Errorf("BPMNShape Bounds %s is required", name)
		}
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			return 0, fmt.Errorf("BPMNShape Bounds %s must be a finite number", name)
		}
		return parsed, nil
	}
	x, err := parse("x")
	if err != nil {
		return nil, err
	}
	y, err := parse("y")
	if err != nil {
		return nil, err
	}
	w, err := parse("width")
	if err != nil {
		return nil, err
	}
	h, err := parse("height")
	if err != nil {
		return nil, err
	}
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("BPMNShape Bounds width and height must be greater than zero")
	}
	return &orqgraph.Position{X: x, Y: y, Width: w, Height: h}, nil
}

func throwInfo(e *element, b *orqgraph.BlockSpec, ids map[string]*element) error {
	definitions := 0
	for _, c := range e.Children {
		switch c.XMLName.Local {
		case "errorEventDefinition":
			definitions++
			b.ThrowKind = "error"
			b.ThrowCode = "*"
			if ref := c.attr("errorRef"); ref != "" {
				b.ThrowCode = ref
				if d := ids[ref]; d != nil {
					b.ThrowCode = first(d.attr("errorCode"), ref)
				}
			}
		case "escalationEventDefinition":
			definitions++
			b.ThrowKind = "escalation"
			if ref := c.attr("escalationRef"); ref != "" {
				b.ThrowCode = ref
				if d := ids[ref]; d != nil {
					b.ThrowCode = first(d.attr("escalationCode"), ref)
				}
			}
		case "timerEventDefinition":
			definitions++
			if c.child("timeDate") != nil || c.child("timeCycle") != nil {
				return fmt.Errorf("only timeDuration timer definitions are supported")
			}
			if d := c.child("timeDuration"); d != nil {
				b.Duration = strings.TrimSpace(d.Text)
			}
		case "conditionalEventDefinition":
			definitions++
			if cond := c.child("condition"); cond != nil {
				if cond.attr("language") != "" {
					return fmt.Errorf("conditional event expression language is not supported")
				}
				b.ThrowKind = "conditionCatch"
				b.ThrowCode = normalizeCondition(strings.TrimSpace(cond.Text))
			}
		case "terminateEventDefinition":
			definitions++
			b.ThrowKind = "terminate"
		case "messageEventDefinition", "signalEventDefinition", "linkEventDefinition", "cancelEventDefinition", "compensateEventDefinition":
			return fmt.Errorf("event definition %s is not supported", c.XMLName.Local)
		}
	}
	if definitions == 0 && e.XMLName.Local == "endEvent" {
		return nil
	}
	if definitions == 0 {
		return fmt.Errorf("event definition is required")
	}
	if definitions > 1 {
		return fmt.Errorf("multiple event definitions are not supported")
	}
	return nil
}

func checkBoundaryDefinitions(e *element) error {
	definitions := 0
	for _, c := range e.Children {
		switch c.XMLName.Local {
		case "timerEventDefinition":
			definitions++
			if c.child("timeDuration") == nil || c.child("timeDate") != nil || c.child("timeCycle") != nil {
				return fmt.Errorf("only timeDuration boundary timers are supported")
			}
		case "errorEventDefinition", "escalationEventDefinition":
			definitions++
		case "conditionalEventDefinition":
			definitions++
			if c.child("condition") == nil {
				return fmt.Errorf("conditional boundary event requires a condition")
			}
			if c.child("condition").attr("language") != "" {
				return fmt.Errorf("conditional event expression language is not supported")
			}
		case "messageEventDefinition", "signalEventDefinition", "linkEventDefinition", "terminateEventDefinition", "cancelEventDefinition", "compensateEventDefinition":
			return fmt.Errorf("boundary event definition %s is not supported", c.XMLName.Local)
		}
	}
	if definitions == 0 {
		return fmt.Errorf("boundary event definition is required")
	}
	if definitions > 1 {
		return fmt.Errorf("multiple boundary event definitions are not supported")
	}
	return nil
}

func checkStartEvent(e *element) error {
	for _, c := range e.Children {
		if strings.HasSuffix(c.XMLName.Local, "EventDefinition") {
			return fmt.Errorf("start event definition %s is not supported", c.XMLName.Local)
		}
	}
	return nil
}

func boundarySpec(e *element, id string, ids map[string]*element) orqgraph.ScopeInterruptSpec {
	s := orqgraph.ScopeInterruptSpec{ID: id, Target: id}
	if strings.EqualFold(e.attr("cancelActivity"), "false") {
		s.NonInterrupting = true
	}
	for _, c := range e.Children {
		switch c.XMLName.Local {
		case "timerEventDefinition":
			if d := c.child("timeDuration"); d != nil {
				s.Duration = strings.TrimSpace(d.Text)
			}
		case "errorEventDefinition":
			s.ErrorCode = "*"
			if ref := c.attr("errorRef"); ref != "" {
				s.ErrorCode = ref
				if d := ids[ref]; d != nil {
					s.ErrorCode = first(d.attr("errorCode"), ref)
				}
			}
		case "escalationEventDefinition":
			s.EscalationCode = "*"
			if ref := c.attr("escalationRef"); ref != "" {
				s.EscalationCode = ref
				if d := ids[ref]; d != nil {
					s.EscalationCode = first(d.attr("escalationCode"), ref)
				}
			}
		case "conditionalEventDefinition":
			if q := c.child("condition"); q != nil {
				s.Condition = normalizeCondition(q.Text)
			}
		}
	}
	return s
}

func parseMappings(e *element, r *Report, id string) ([]orqgraph.Mapping, []orqgraph.Mapping) {
	var in, out []orqgraph.Mapping
	for _, ext := range e.Children {
		if ext.XMLName.Local != "extensionElements" {
			continue
		}
		for _, io := range ext.Children {
			if io.XMLName.Local != "inputOutput" {
				continue
			}
			for _, p := range io.Children {
				name := p.attr("name")
				if name == "" {
					diag(r, id, "unsupported_mapping", "mapping parameter lacks a name")
					continue
				}
				expr := ""
				value := any(strings.TrimSpace(p.Text))
				for _, child := range p.Children {
					switch child.XMLName.Local {
					case "source":
						if len(child.Children) > 0 {
							diag(r, id, "unsupported_mapping_structure", "nested source mapping structures are not supported")
						}
					case "script":
						diag(r, id, "unsupported_mapping_script", "mapping scripts are not supported")
					default:
						diag(r, id, "unsupported_mapping_structure", "nested mapping structure is not supported: "+child.XMLName.Local)
					}
				}
				if src := p.child("source"); src != nil {
					expr = normalizeCondition(strings.TrimSpace(src.Text))
					value = nil
				}
				if expr == "" {
					if s, ok := value.(string); ok && (strings.HasPrefix(s, "${") || strings.HasPrefix(s, "#{")) {
						expr = normalizeCondition(s)
						value = nil
					}
				}
				m := orqgraph.Mapping{Name: name, Expression: expr, Value: value}
				switch p.XMLName.Local {
				case "inputParameter":
					in = append(in, m)
				case "outputParameter":
					out = append(out, m)
				default:
					diag(r, id, "unsupported_mapping", "unsupported mapping parameter: "+p.XMLName.Local)
				}
			}
		}
	}
	return in, out
}
