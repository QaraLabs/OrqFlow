// Package workflow defines OrqFlow runtime workflow models.
package workflow

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

type WorkflowDefinition struct {
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	Entry       EntrySpec   `json:"entry"`
	Blocks      []BlockSpec `json:"blocks"`
	Scopes      []ScopeSpec `json:"scopes,omitempty"`
}

type BlockKind string

const (
	BlockKindStart            BlockKind = "start"
	BlockKindDefault          BlockKind = "default"
	BlockKindTask             BlockKind = "task"
	BlockKindService          BlockKind = "service"
	BlockKindReceive          BlockKind = "receive"
	BlockKindExclusiveGateway BlockKind = "exclusive_gateway"
	BlockKindLoopGateway      BlockKind = "loop_gateway"
	BlockKindParallelGateway  BlockKind = "parallel_gateway"
	BlockKindInclusiveGateway BlockKind = "inclusive_gateway"
	BlockKindChoose           BlockKind = "choose"
	BlockKindFork             BlockKind = "fork"
	BlockKindJoin             BlockKind = "join"
	BlockKindRace             BlockKind = "race"
	BlockKindEnd              BlockKind = "end"
	BlockKindTimer            BlockKind = "timer"
	BlockKindSubprocess       BlockKind = "subprocess"
	BlockKindKill             BlockKind = "kill"
	BlockKindFinish           BlockKind = "finish"
)

type GatewayMode string

const (
	GatewayModeExclusive GatewayMode = "exclusive"
	GatewayModeLoop      GatewayMode = "loop"
	GatewayModeParallel  GatewayMode = "parallel"
	GatewayModeInclusive GatewayMode = "inclusive"
	GatewayModeJoin      GatewayMode = "join"
	GatewayModeRace      GatewayMode = "race"
)

type LoopRole string

const (
	LoopRoleRepeat LoopRole = "repeat"
	LoopRoleExit   LoopRole = "exit"
)

type EntrySpec struct {
	Description    string         `json:"description,omitempty"`
	Example        map[string]any `json:"example,omitempty"`
	Schema         map[string]any `json:"schema,omitempty"`
	IdempotencyKey string         `json:"idempotencyKey,omitempty"`
}

type BlockSpec struct {
	ID           string            `json:"id"`
	Title        string            `json:"title"`
	Kind         BlockKind         `json:"kind"`
	Description  string            `json:"description,omitempty"`
	Outgoing     []FlowEdgeSpec    `json:"outgoing,omitempty"`
	Topic        string            `json:"topic,omitempty"`
	Input        EntrySpec         `json:"input,omitempty"`
	Duration     string            `json:"duration,omitempty"`
	Retry        *RetryPolicy      `json:"retry,omitempty"`
	Errors       []CubeErrorSpec   `json:"errors,omitempty"`
	ErrorRoutes  []ErrorRouteSpec  `json:"errorRoutes,omitempty"`
	FailTarget   string            `json:"failTarget,omitempty"`
	EndStatus    string            `json:"endStatus,omitempty"`
	Set          []SetValue        `json:"set,omitempty"`
	Task         string            `json:"task,omitempty"`
	Mode         string            `json:"mode,omitempty"`
	JoinMode     string            `json:"joinMode,omitempty"`
	JoinQuorum   int               `json:"joinQuorum,omitempty"`
	JoinArrivals []JoinArrivalSpec `json:"joinArrivals,omitempty"`
	Gateway      *GatewaySpec      `json:"gateway,omitempty"`
	Deprecated   string            `json:"deprecated,omitempty"`
}

type CubeErrorSpec struct {
	Name string `json:"name"`
}

type ErrorRouteSpec struct {
	Error  string `json:"error"`
	Target string `json:"target"`
}

type JoinArrivalSpec struct {
	ID       string `json:"id"`
	Optional bool   `json:"optional,omitempty"`
}

type SetValue struct {
	Path       string `json:"path"`
	Value      any    `json:"value,omitempty"`
	SourcePath string `json:"sourcePath,omitempty"`
}

type RetryPolicy struct {
	MaxAttempts int    `json:"maxAttempts"`
	Backoff     string `json:"backoff,omitempty"`
}

type GatewaySpec struct {
	Mode GatewayMode `json:"mode,omitempty"`
}

type FlowEdgeSpec struct {
	ID        string   `json:"id"`
	From      string   `json:"from"`
	To        string   `json:"to"`
	Label     string   `json:"label,omitempty"`
	Condition string   `json:"condition,omitempty"`
	IsDefault bool     `json:"default,omitempty"`
	LoopRole  LoopRole `json:"loopRole,omitempty"`
	ArrivalID string   `json:"arrivalId,omitempty"`
	WaitTopic string   `json:"waitTopic,omitempty"`
	Duration  string   `json:"duration,omitempty"`
}

type ScopeSpec struct {
	ID         string               `json:"id"`
	Blocks     []string             `json:"blocks"`
	Interrupts []ScopeInterruptSpec `json:"interrupts"`
}

type ScopeInterruptSpec struct {
	ID        string `json:"id"`
	Target    string `json:"target"`
	ArrivalID string `json:"arrivalId,omitempty"`
	Duration  string `json:"duration,omitempty"`
	Condition string `json:"condition,omitempty"`
}

func LoadDefinitionFile(path string) (WorkflowDefinition, string, error) {
	definition, source, _, err := LoadDefinitionFileWithMetadata(path)
	return definition, source, err
}

func LoadDefinitionFileWithMetadata(path string) (WorkflowDefinition, string, SourceMetadata, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return WorkflowDefinition{}, "", SourceMetadata{}, err
	}
	doc, files, err := orqcontract.ResolveFile(path)
	if err != nil {
		return WorkflowDefinition{}, string(content), SourceMetadataForFile(path, content), err
	}
	definition, err := LoadDefinitionFromContract(doc)
	if err != nil {
		return definition, string(content), SourceMetadataForResolvedFiles(path, files), err
	}
	return definition, string(content), SourceMetadataForResolvedFiles(path, files), nil
}

func LoadDefinitionBytes(content []byte, _ ...string) (WorkflowDefinition, string, error) {
	return LoadDefinitionFromContractBytes(content)
}

func LoadDefinitionFromContractBytes(content []byte) (WorkflowDefinition, string, error) {
	doc, err := orqcontract.ParseBytes(content)
	if err != nil {
		return WorkflowDefinition{}, string(content), err
	}
	definition, err := LoadDefinitionFromContract(doc)
	if err != nil {
		return definition, string(content), err
	}
	return definition, string(content), nil
}

func LoadDefinitionFromContract(doc *orqcontract.Document) (WorkflowDefinition, error) {
	if err := orqcontract.Validate(doc); err != nil {
		return WorkflowDefinition{}, err
	}
	definition, err := DefinitionFromContract(doc)
	if err != nil {
		return WorkflowDefinition{}, err
	}
	issues := ValidateDefinition(definition)
	if len(issues) > 0 {
		return definition, ValidationErrors{Issues: issues}
	}
	return definition, nil
}

func DefinitionFromContract(doc *orqcontract.Document) (WorkflowDefinition, error) {
	if len(doc.Flows) != 1 {
		return WorkflowDefinition{}, fmt.Errorf("contract must declare exactly one flow for runtime, found %d", len(doc.Flows))
	}
	flow := doc.Flows[0]
	index := newContractIndex(doc)
	entryReceiver, err := index.receiver(flow.Receiver, fmt.Sprintf("flow %s entry", flow.Name))
	if err != nil {
		return WorkflowDefinition{}, err
	}
	entry, err := entryFromContract(index, flow, entryReceiver)
	if err != nil {
		return WorkflowDefinition{}, err
	}
	definition := WorkflowDefinition{
		Name:        flow.Name,
		Description: fmt.Sprintf("Runtime flow generated from %s", doc.Package),
		Entry:       entry,
	}
	joinArrivalTargets := map[string]string{}
	for _, step := range flow.Steps {
		if step.Kind != orqcontract.FlowStepKindJoin {
			continue
		}
		joinID := orqcontract.KebabName(step.Name)
		for _, route := range step.Routes {
			arrivalID := orqcontract.KebabName(route.Target)
			if arrivalID != "" {
				joinArrivalTargets[arrivalID] = joinID
			}
		}
	}
	targetFor := func(name string) (string, string) {
		target := orqcontract.KebabName(name)
		if joinID := joinArrivalTargets[target]; joinID != "" {
			return joinID, target
		}
		return target, ""
	}
	blocks := []BlockSpec{{ID: "start", Title: titleFromReceiver(flow.Receiver), Kind: BlockKindStart, Description: "Contract receiver entrypoint", Deprecated: entryReceiver.Deprecated}}
	previous := "start"
	for _, step := range flow.Steps {
		id := orqcontract.KebabName(step.Name)
		if id == "" {
			return WorkflowDefinition{}, fmt.Errorf("flow %s contains empty step name", flow.Name)
		}
		if step.Kind == orqcontract.FlowStepKindStart {
			if step.Next != "" {
				target, arrival := targetFor(step.Next)
				blocks[0].Outgoing = append(blocks[0].Outgoing, arrivalEdge("start", target, arrival))
				previous = ""
			}
			continue
		}
		if previous != "" {
			blocks[len(blocks)-1].Outgoing = append(blocks[len(blocks)-1].Outgoing, edge(previous, id))
		}
		switch step.Kind {
		case orqcontract.FlowStepKindReceive:
			receiver, err := index.receiver(step.Receiver, fmt.Sprintf("flow %s receive %s", flow.Name, step.Name))
			if err != nil {
				return WorkflowDefinition{}, err
			}
			input, err := inputFromReceiver(index, receiver, fmt.Sprintf("flow %s receive %s", flow.Name, step.Name))
			if err != nil {
				return WorkflowDefinition{}, err
			}
			blocks = append(blocks, BlockSpec{ID: id, Title: step.Receiver, Kind: BlockKindReceive, Description: fmt.Sprintf("Receive message %s", step.Receiver), Topic: orqcontract.KebabName(step.Receiver), Input: input, Deprecated: receiver.Deprecated})
		case orqcontract.FlowStepKindWait:
			if step.Receiver != "" {
				receiver, err := index.receiver(step.Receiver, fmt.Sprintf("flow %s wait %s", flow.Name, step.Name))
				if err != nil {
					return WorkflowDefinition{}, err
				}
				input, err := inputFromReceiver(index, receiver, fmt.Sprintf("flow %s wait %s", flow.Name, step.Name))
				if err != nil {
					return WorkflowDefinition{}, err
				}
				blocks = append(blocks, BlockSpec{ID: id, Title: step.Receiver, Kind: BlockKindReceive, Description: fmt.Sprintf("Wait for message %s", step.Receiver), Topic: orqcontract.KebabName(step.Receiver), Input: input, Duration: step.Timeout, Deprecated: receiver.Deprecated})
			} else {
				blocks = append(blocks, BlockSpec{ID: id, Title: titleFromID(id), Kind: BlockKindTimer, Description: fmt.Sprintf("Wait %s", step.Duration), Duration: step.Duration})
			}
		case orqcontract.FlowStepKindSet:
			blocks = append(blocks, BlockSpec{ID: id, Title: titleFromID(id), Kind: BlockKindDefault, Description: "Set context values", Set: setValuesFromContract(step.Set)})
		case orqcontract.FlowStepKindTask:
			title := titleFromID(id)
			timeout := ""
			if step.Task != "" {
				title = step.Task
				if task, ok := index.tasks[step.Task]; ok {
					timeout = task.Timeout
				}
			}
			blocks = append(blocks, BlockSpec{ID: id, Title: title, Kind: BlockKindTask, Description: "Task", Task: step.Task, Mode: step.Mode, Duration: timeout})
		case orqcontract.FlowStepKindTimer:
			blocks = append(blocks, BlockSpec{ID: id, Title: titleFromID(id), Kind: BlockKindTimer, Description: fmt.Sprintf("Timer %s", step.Duration), Duration: step.Duration})
		case orqcontract.FlowStepKindKill:
			blocks = append(blocks, BlockSpec{ID: id, Title: titleFromID(id), Kind: BlockKindKill, Description: "Kill current token"})
			previous = ""
			continue
		case orqcontract.FlowStepKindFinish:
			blocks = append(blocks, BlockSpec{ID: id, Title: titleFromID(id), Kind: BlockKindFinish, Description: "Contract flow completed"})
			previous = ""
			continue
		case orqcontract.FlowStepKindExclusiveGateway:
			gateway := BlockSpec{ID: id, Title: titleFromID(id), Kind: BlockKindExclusiveGateway, Description: "Exclusive gateway", Gateway: &GatewaySpec{Mode: GatewayModeExclusive}}
			for routeIndex, route := range step.Routes {
				target, arrival := targetFor(route.Target)
				gateway.Outgoing = append(gateway.Outgoing, FlowEdgeSpec{
					ID:        fmt.Sprintf("%s->%s-%d", id, target, routeIndex+routeIDIndexBase),
					From:      id,
					To:        target,
					Condition: route.Condition,
					IsDefault: route.IsDefault,
					ArrivalID: arrival,
				})
			}
			blocks = append(blocks, gateway)
			previous = ""
			continue
		case orqcontract.FlowStepKindChoose:
			kind := BlockKindChoose
			mode := GatewayModeExclusive
			if step.Mode == "many" {
				mode = GatewayModeInclusive
			}
			gateway := BlockSpec{ID: id, Title: titleFromID(id), Kind: kind, Description: "Choose", Gateway: &GatewaySpec{Mode: mode}}
			for routeIndex, route := range step.Routes {
				target, arrival := targetFor(route.Target)
				gateway.Outgoing = append(gateway.Outgoing, FlowEdgeSpec{
					ID:        fmt.Sprintf("%s->%s-%d", id, target, routeIndex+routeIDIndexBase),
					From:      id,
					To:        target,
					Condition: route.Condition,
					IsDefault: route.IsDefault,
					ArrivalID: arrival,
				})
			}
			blocks = append(blocks, gateway)
			previous = ""
			continue
		case orqcontract.FlowStepKindLoopGateway:
			gateway := BlockSpec{ID: id, Title: titleFromID(id), Kind: BlockKindLoopGateway, Description: "Loop gateway", Gateway: &GatewaySpec{Mode: GatewayModeLoop}}
			for routeIndex, route := range step.Routes {
				target, arrival := targetFor(route.Target)
				gateway.Outgoing = append(gateway.Outgoing, FlowEdgeSpec{
					ID:        fmt.Sprintf("%s->%s-%d", id, target, routeIndex+routeIDIndexBase),
					From:      id,
					To:        target,
					Condition: route.Condition,
					IsDefault: route.IsDefault,
					LoopRole:  loopRoleFromContract(route.Role),
					ArrivalID: arrival,
				})
			}
			blocks = append(blocks, gateway)
			previous = ""
			continue
		case orqcontract.FlowStepKindParallelGateway:
			gateway := BlockSpec{ID: id, Title: titleFromID(id), Kind: BlockKindParallelGateway, Description: "Parallel gateway", Gateway: &GatewaySpec{Mode: GatewayModeParallel}}
			for routeIndex, route := range step.Routes {
				target, arrival := targetFor(route.Target)
				gateway.Outgoing = append(gateway.Outgoing, FlowEdgeSpec{
					ID:        fmt.Sprintf("%s->%s-%d", id, target, routeIndex+routeIDIndexBase),
					From:      id,
					To:        target,
					ArrivalID: arrival,
				})
			}
			blocks = append(blocks, gateway)
			previous = ""
			continue
		case orqcontract.FlowStepKindFork:
			gateway := BlockSpec{ID: id, Title: titleFromID(id), Kind: BlockKindFork, Description: "Fork", Gateway: &GatewaySpec{Mode: GatewayModeParallel}}
			for routeIndex, route := range step.Routes {
				target, arrival := targetFor(route.Target)
				gateway.Outgoing = append(gateway.Outgoing, FlowEdgeSpec{
					ID:        fmt.Sprintf("%s->%s-%d", id, target, routeIndex+routeIDIndexBase),
					From:      id,
					To:        target,
					ArrivalID: arrival,
				})
			}
			blocks = append(blocks, gateway)
			previous = ""
			continue
		case orqcontract.FlowStepKindJoin:
			join := BlockSpec{ID: id, Title: titleFromID(id), Kind: BlockKindJoin, Description: "Join", Gateway: &GatewaySpec{Mode: GatewayModeJoin}, JoinMode: step.JoinMode, JoinQuorum: step.JoinQuorum}
			for _, route := range step.Routes {
				join.JoinArrivals = append(join.JoinArrivals, JoinArrivalSpec{ID: orqcontract.KebabName(route.Target), Optional: route.Optional})
			}
			if step.Next != "" {
				target, arrival := targetFor(step.Next)
				join.Outgoing = append(join.Outgoing, arrivalEdge(id, target, arrival))
			}
			blocks = append(blocks, join)
			previous = ""
			continue
		case orqcontract.FlowStepKindRace:
			gateway := BlockSpec{ID: id, Title: titleFromID(id), Kind: BlockKindRace, Description: "Race", Gateway: &GatewaySpec{Mode: GatewayModeRace}}
			for routeIndex, route := range step.Routes {
				target, arrival := targetFor(route.Target)
				waitTopic := ""
				duration := ""
				label := string(route.Role)
				if route.Role == orqcontract.FlowRouteRoleOnWait {
					waitTopic = orqcontract.KebabName(route.Source)
					label += " " + route.Source
				}
				if route.Role == orqcontract.FlowRouteRoleOnTime {
					duration = route.Delay
					label += " " + route.Delay
				}
				gateway.Outgoing = append(gateway.Outgoing, FlowEdgeSpec{
					ID:        fmt.Sprintf("%s->%s-%d", id, target, routeIndex+routeIDIndexBase),
					From:      id,
					To:        target,
					Label:     label,
					ArrivalID: arrival,
					WaitTopic: waitTopic,
					Duration:  duration,
				})
			}
			blocks = append(blocks, gateway)
			previous = ""
			continue
		case orqcontract.FlowStepKindRepeat:
			gateway := BlockSpec{ID: id, Title: titleFromID(id), Kind: BlockKindLoopGateway, Description: "Repeat", Duration: step.Timeout, Gateway: &GatewaySpec{Mode: GatewayModeLoop}}
			if step.Next != "" {
				target, arrival := targetFor(step.Next)
				gateway.Outgoing = append(gateway.Outgoing, FlowEdgeSpec{ID: fmt.Sprintf("%s->%s-timeout", id, target), From: id, To: target, Label: "timeout " + step.Timeout, IsDefault: true, Duration: step.Timeout, ArrivalID: arrival})
			}
			for routeIndex, route := range step.Routes {
				target, arrival := targetFor(route.Target)
				loopRole := LoopRoleExit
				if route.Role == orqcontract.FlowRouteRoleAgain {
					loopRole = LoopRoleRepeat
				}
				gateway.Outgoing = append(gateway.Outgoing, FlowEdgeSpec{
					ID:        fmt.Sprintf("%s->%s-%d", id, target, routeIndex+routeIDIndexBase),
					From:      id,
					To:        target,
					Condition: route.Condition,
					IsDefault: route.IsDefault,
					LoopRole:  loopRole,
					Label:     route.Delay,
					Duration:  route.Delay,
					ArrivalID: arrival,
				})
			}
			blocks = append(blocks, gateway)
			previous = ""
			continue
		case orqcontract.FlowStepKindInclusiveGateway:
			gateway := BlockSpec{ID: id, Title: titleFromID(id), Kind: BlockKindInclusiveGateway, Description: "Inclusive gateway", Gateway: &GatewaySpec{Mode: GatewayModeInclusive}}
			for routeIndex, route := range step.Routes {
				target, arrival := targetFor(route.Target)
				gateway.Outgoing = append(gateway.Outgoing, FlowEdgeSpec{
					ID:        fmt.Sprintf("%s->%s-%d", id, target, routeIndex+routeIDIndexBase),
					From:      id,
					To:        target,
					Condition: route.Condition,
					IsDefault: route.IsDefault,
					ArrivalID: arrival,
				})
			}
			blocks = append(blocks, gateway)
			previous = ""
			continue
		case orqcontract.FlowStepKindService:
			cube, err := index.cube(step.Cube, fmt.Sprintf("flow %s step %s", flow.Name, step.Name))
			if err != nil {
				return WorkflowDefinition{}, err
			}
			errorRoutes := errorRoutesFromContract(cube.OnErrors)
			failTarget := orqcontract.KebabName(cube.OnFail)
			for _, route := range step.Routes {
				switch route.Role {
				case orqcontract.FlowRouteRole("error"):
					errorRoutes = append(errorRoutes, ErrorRouteSpec{Error: route.Source, Target: orqcontract.KebabName(route.Target)})
				case orqcontract.FlowRouteRole("fail"):
					failTarget = orqcontract.KebabName(route.Target)
				}
			}
			blocks = append(blocks, BlockSpec{ID: id, Title: step.Cube, Kind: BlockKindService, Description: fmt.Sprintf("Cube %s", step.Cube), Topic: orqcontract.KebabName(step.Cube), Retry: retryFromContract(cube.Retry), Errors: errorsFromContract(cube.Errors), ErrorRoutes: errorRoutes, FailTarget: failTarget, Deprecated: cube.Deprecated})
		case orqcontract.FlowStepKindEnd:
			kind := BlockKindEnd
			blocks = append(blocks, BlockSpec{ID: id, Title: titleFromID(id), Kind: kind, Description: "End " + step.Status, EndStatus: step.Status})
			previous = ""
			continue
		default:
			return WorkflowDefinition{}, fmt.Errorf("flow %s step %s has unsupported kind %s", flow.Name, step.Name, step.Kind)
		}
		if step.Next != "" {
			target, arrival := targetFor(step.Next)
			blocks[len(blocks)-1].Outgoing = append(blocks[len(blocks)-1].Outgoing, arrivalEdge(id, target, arrival))
			previous = ""
			continue
		}
		previous = id
	}
	if previous != "" {
		blocks[len(blocks)-1].Outgoing = append(blocks[len(blocks)-1].Outgoing, edge(previous, "finish"))
		blocks = append(blocks, BlockSpec{ID: "finish", Title: "Finish", Kind: BlockKindFinish, Description: "Contract flow completed"})
	}
	if previous == "start" && len(blocks) == 1 {
		blocks[0].Outgoing = []FlowEdgeSpec{edge("start", "finish")}
		blocks = append(blocks, BlockSpec{ID: "finish", Title: "Finish", Kind: BlockKindFinish, Description: "Contract flow completed"})
	}
	for _, scope := range flow.Scopes {
		spec := ScopeSpec{ID: orqcontract.KebabName(scope.Name)}
		for _, member := range scope.Blocks {
			spec.Blocks = append(spec.Blocks, orqcontract.KebabName(member))
		}
		for index, interrupt := range scope.Interrupts {
			target, arrival := targetFor(interrupt.Target)
			spec.Interrupts = append(spec.Interrupts, ScopeInterruptSpec{
				ID:        fmt.Sprintf("%s-%d", spec.ID, index+1),
				Target:    target,
				ArrivalID: arrival,
				Duration:  interrupt.Delay,
				Condition: interrupt.Condition,
			})
		}
		definition.Scopes = append(definition.Scopes, spec)
	}
	definition.Blocks = blocks
	return definition, nil
}

const routeIDIndexBase = 1

func loopRoleFromContract(role orqcontract.FlowRouteRole) LoopRole {
	switch role {
	case orqcontract.FlowRouteRoleRepeat:
		return LoopRoleRepeat
	case orqcontract.FlowRouteRoleExit:
		return LoopRoleExit
	default:
		return LoopRole(role)
	}
}

func titleFromID(id string) string {
	parts := strings.FieldsFunc(id, func(r rune) bool { return r == '-' || r == '_' })
	for index, part := range parts {
		if part == "" {
			continue
		}
		parts[index] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, " ")
}

func edge(from, to string) FlowEdgeSpec {
	return FlowEdgeSpec{ID: from + "->" + to, From: from, To: to}
}

func arrivalEdge(from, to, arrivalID string) FlowEdgeSpec {
	edge := edge(from, to)
	edge.ArrivalID = arrivalID
	return edge
}

type contractIndex struct {
	aliases   map[string]orqcontract.Alias
	structs   map[string]orqcontract.Struct
	receivers map[string]orqcontract.Receiver
	cubes     map[string]orqcontract.Cube
	tasks     map[string]orqcontract.Task
}

func newContractIndex(doc *orqcontract.Document) contractIndex {
	index := contractIndex{
		aliases:   make(map[string]orqcontract.Alias, len(doc.Aliases)),
		structs:   make(map[string]orqcontract.Struct, len(doc.Structs)),
		receivers: make(map[string]orqcontract.Receiver, len(doc.Receivers)),
		cubes:     make(map[string]orqcontract.Cube, len(doc.Cubes)),
		tasks:     make(map[string]orqcontract.Task, len(doc.Tasks)),
	}
	for _, alias := range doc.Aliases {
		index.aliases[alias.Name] = alias
	}
	for _, st := range doc.Structs {
		index.structs[st.Name] = st
	}
	for _, receiver := range doc.Receivers {
		index.receivers[receiver.Name] = receiver
	}
	for _, cube := range doc.Cubes {
		index.cubes[cube.Name] = cube
	}
	for _, task := range doc.Tasks {
		index.tasks[task.Name] = task
	}
	return index
}

func (index contractIndex) receiver(name string, context string) (orqcontract.Receiver, error) {
	if receiver, ok := index.receivers[name]; ok {
		return receiver, nil
	}
	return orqcontract.Receiver{}, fmt.Errorf("%s references receiver %s that is not available in the resolved contract", context, name)
}

func (index contractIndex) cube(name string, context string) (orqcontract.Cube, error) {
	if cube, ok := index.cubes[name]; ok {
		return cube, nil
	}
	return orqcontract.Cube{}, fmt.Errorf("%s references cube %s that is not available in the resolved contract", context, name)
}

func (index contractIndex) structType(name string, context string) (orqcontract.Struct, error) {
	if st, ok := index.structs[name]; ok {
		return st, nil
	}
	return orqcontract.Struct{}, fmt.Errorf("%s references struct %s that is not available in the resolved contract", context, name)
}

func titleFromReceiver(receiver string) string {
	if receiver == "" {
		return "Start"
	}
	return receiver
}

func entryFromContract(index contractIndex, flow orqcontract.Flow, receiver orqcontract.Receiver) (EntrySpec, error) {
	return inputFromReceiver(index, receiver, fmt.Sprintf("flow %s entry", flow.Name))
}

func inputFromReceiver(index contractIndex, receiver orqcontract.Receiver, context string) (EntrySpec, error) {
	command, err := index.structType(receiver.Accepts, fmt.Sprintf("%s receiver %s accepts", context, receiver.Name))
	if err != nil {
		return EntrySpec{}, err
	}
	if receiver.IdempotencyKey != "" && !slices.ContainsFunc(command.Fields, func(field orqcontract.Field) bool { return field.Name == receiver.IdempotencyKey }) {
		return EntrySpec{}, fmt.Errorf("%s receiver %s idempotency_key references unknown field %s", context, receiver.Name, receiver.IdempotencyKey)
	}
	return EntrySpec{Description: fmt.Sprintf("Payload accepted by %s", receiver.Name), Example: exampleForStruct(index, command), Schema: schemaForStruct(index, command), IdempotencyKey: receiver.IdempotencyKey}, nil
}

func retryFromContract(policy *orqcontract.RetryPolicy) *RetryPolicy {
	if policy == nil {
		return nil
	}
	return &RetryPolicy{MaxAttempts: policy.MaxAttempts, Backoff: policy.Backoff}
}

func errorsFromContract(errors []string) []CubeErrorSpec {
	if len(errors) == 0 {
		return nil
	}
	out := make([]CubeErrorSpec, 0, len(errors))
	for _, name := range errors {
		out = append(out, CubeErrorSpec{Name: name})
	}
	return out
}

func errorRoutesFromContract(routes []orqcontract.ErrorRoute) []ErrorRouteSpec {
	if len(routes) == 0 {
		return nil
	}
	out := make([]ErrorRouteSpec, 0, len(routes))
	for _, route := range routes {
		out = append(out, ErrorRouteSpec{Error: route.Error, Target: orqcontract.KebabName(route.Target)})
	}
	return out
}

func setValuesFromContract(values []orqcontract.SetValue) []SetValue {
	if len(values) == 0 {
		return nil
	}
	out := make([]SetValue, 0, len(values))
	for _, item := range values {
		out = append(out, SetValue{Path: item.Path, Value: item.Value, SourcePath: item.SourcePath})
	}
	return out
}

func exampleForStruct(index contractIndex, st orqcontract.Struct) map[string]any {
	example := map[string]any{}
	for _, field := range st.Fields {
		value := exampleForType(index, field.Type)
		if field.Type.Repeated {
			value = []any{value}
		}
		example[field.Name] = value
	}
	return example
}

func exampleForType(index contractIndex, ref orqcontract.TypeRef) any {
	switch scalarName(index, ref.Name) {
	case "uuid":
		return "11111111-1111-1111-1111-111111111111"
	case "bool":
		return true
	case "int", "int32", "int64", "uint", "uint32", "uint64":
		return exampleIntegerValue
	case "float32", "float64", "decimal":
		return exampleDecimalValue
	default:
		if st, ok := index.structs[ref.Name]; ok && len(st.Fields) > 0 {
			return exampleForStruct(index, st)
		}
		return strings.ToLower(ref.Name) + "_example"
	}
}

const (
	exampleIntegerValue = 1
	exampleDecimalValue = "100.00"
)

func schemaForStruct(index contractIndex, st orqcontract.Struct) map[string]any {
	properties := map[string]any{}
	required := make([]any, 0, len(st.Fields))
	for _, field := range st.Fields {
		properties[field.Name] = schemaForType(index, field.Type)
		required = append(required, field.Name)
	}
	return map[string]any{SchemaKeyType: string(SchemaTypeObject), SchemaKeyRequired: required, SchemaKeyProperties: properties}
}

func schemaForType(index contractIndex, ref orqcontract.TypeRef) map[string]any {
	if ref.Repeated {
		item := ref
		item.Repeated = false
		return map[string]any{SchemaKeyType: string(SchemaTypeArray), SchemaKeyItems: schemaForType(index, item)}
	}
	if st, ok := index.structs[ref.Name]; ok && len(st.Fields) > 0 {
		return schemaForStruct(index, st)
	}
	switch scalarName(index, ref.Name) {
	case "uuid":
		return map[string]any{SchemaKeyType: string(SchemaTypeString), SchemaKeyFormat: SchemaFormatUUID}
	case "bool":
		return map[string]any{SchemaKeyType: string(SchemaTypeBoolean)}
	case "int", "int32", "int64", "uint", "uint32", "uint64":
		return map[string]any{SchemaKeyType: string(SchemaTypeInteger)}
	case "float32", "float64":
		return map[string]any{SchemaKeyType: string(SchemaTypeNumber)}
	default:
		return map[string]any{SchemaKeyType: string(SchemaTypeString)}
	}
}

func scalarName(index contractIndex, name string) string {
	if alias, ok := index.aliases[name]; ok {
		return alias.TargetType.Name
	}
	return name
}

func ValidateDefinition(definition WorkflowDefinition) []ValidationIssue {
	issues := make([]ValidationIssue, 0)
	if definition.Name == "" {
		issues = append(issues, issue("missing_name", "name", "", "workflow name is required", "set the root name field"))
	}
	if len(definition.Blocks) == 0 {
		issues = append(issues, issue("missing_blocks", "blocks", "", "workflow requires at least start and finish blocks", "add start and finish blocks"))
		return issues
	}

	blocks := make(map[string]BlockSpec, len(definition.Blocks))
	for idx, block := range definition.Blocks {
		path := fmt.Sprintf("blocks[%d]", idx)
		if block.ID == "" {
			issues = append(issues, issue("missing_block_id", path+".id", "", "every block requires an id", "add a unique block id"))
			continue
		}
		if _, exists := blocks[block.ID]; exists {
			issues = append(issues, issue("duplicate_block_id", path+".id", block.ID, fmt.Sprintf("workflow contains duplicate block id %q", block.ID), "keep each block id unique"))
			continue
		}
		blocks[block.ID] = block

		switch block.Kind {
		case BlockKindStart, BlockKindFinish, BlockKindKill:
		case BlockKindService, BlockKindReceive:
			if block.Topic == "" {
				issues = append(issues, issue("missing_topic", path+".topic", block.ID, fmt.Sprintf("block %q requires topic for kind %q", block.ID, block.Kind), "set topic on the block"))
			}
		case BlockKindTask, BlockKindExclusiveGateway, BlockKindLoopGateway, BlockKindParallelGateway, BlockKindInclusiveGateway, BlockKindChoose, BlockKindFork, BlockKindJoin, BlockKindRace, BlockKindTimer, BlockKindSubprocess, BlockKindDefault, BlockKindEnd:
		default:
			issues = append(issues, issue("invalid_kind", path+".kind", string(block.Kind), fmt.Sprintf("block %q uses unsupported kind %q", block.ID, block.Kind), "use one of start, service, receive, task, gateways, loop, timer, subprocess, kill, finish"))
		}

		if block.Kind == BlockKindTimer && strings.TrimSpace(block.Duration) == "" {
			issues = append(issues, issue("missing_duration", path+".duration", block.ID, fmt.Sprintf("timer block %q requires a duration", block.ID), "set duration like 10s, 5m, or 1h"))
		} else if block.Kind == BlockKindTimer {
			if err := orqcontract.ValidateDurationExpression(block.Duration); err != nil {
				issues = append(issues, issue("invalid_duration", path+".duration", block.Duration, fmt.Sprintf("timer block %q has invalid duration", block.ID), "set duration like 10s, 5m, or 1h"))
			}
		}
		if block.Kind == BlockKindDefault {
			if len(block.Set) == 0 {
				issues = append(issues, issue("missing_set", path+".set", block.ID, fmt.Sprintf("set block %q requires at least one assignment", block.ID), "add one or more context assignments"))
			}
			seen := map[string]struct{}{}
			for setIndex, item := range block.Set {
				setPath := fmt.Sprintf("%s.set[%d]", path, setIndex)
				if strings.TrimSpace(item.Path) == "" {
					issues = append(issues, issue("missing_set_path", setPath+".path", block.ID, fmt.Sprintf("set block %q contains assignment without path", block.ID), "set a user context path"))
				}
				if _, ok := seen[item.Path]; ok {
					issues = append(issues, issue("duplicate_set_path", setPath+".path", item.Path, fmt.Sprintf("set block %q repeats assignment for %q", block.ID, item.Path), "keep at most one assignment per path"))
				}
				seen[item.Path] = struct{}{}
				if _, err := validateUserContextPath(item.Path); err != nil {
					issues = append(issues, issue("invalid_set_path", setPath+".path", item.Path, fmt.Sprintf("set block %q has invalid path %q", block.ID, item.Path), err.Error()))
				}
				if strings.TrimSpace(item.SourcePath) != item.SourcePath {
					issues = append(issues, issue("invalid_set_source_path", setPath+".sourcePath", item.SourcePath, fmt.Sprintf("set block %q has invalid source path %q", block.ID, item.SourcePath), "remove surrounding whitespace"))
				}
			}
		}
		if block.Retry != nil && block.Retry.Backoff != "" {
			if _, err := time.ParseDuration(block.Retry.Backoff); err != nil {
				issues = append(issues, issue("invalid_retry_backoff", path+".retry.backoff", block.Retry.Backoff, fmt.Sprintf("block %q retry backoff is invalid", block.ID), "set backoff like 1s, 30s, or 2m"))
			}
		}
		if block.Retry != nil && block.Retry.MaxAttempts < 1 {
			issues = append(issues, issue("invalid_retry", path+".retry.maxAttempts", block.ID, fmt.Sprintf("block %q retry maxAttempts must be at least 1", block.ID), "set maxAttempts to 1 or greater"))
		}
	}
	issues = append(issues, validateScopes(definition.Scopes, blocks)...)

	issues = append(issues, ValidateRuntimeGraph(definition)...)
	return issues
}

func validateScopes(scopes []ScopeSpec, blocks map[string]BlockSpec) []ValidationIssue {
	issues := make([]ValidationIssue, 0)
	names := map[string]struct{}{}
	owners := map[string]string{}
	for scopeIndex, scope := range scopes {
		path := fmt.Sprintf("scopes[%d]", scopeIndex)
		if scope.ID == "" {
			issues = append(issues, issue("missing_scope_id", path+".id", "", "scope id is required", "set a unique scope id"))
		} else if _, ok := names[scope.ID]; ok {
			issues = append(issues, issue("duplicate_scope_id", path+".id", scope.ID, fmt.Sprintf("workflow repeats scope %q", scope.ID), "keep each scope id unique"))
		}
		names[scope.ID] = struct{}{}
		if len(scope.Blocks) == 0 {
			issues = append(issues, issue("missing_scope_blocks", path+".blocks", scope.ID, fmt.Sprintf("scope %q requires at least one block", scope.ID), "add a block to the scope"))
		}
		members := map[string]struct{}{}
		for memberIndex, blockID := range scope.Blocks {
			memberPath := fmt.Sprintf("%s.blocks[%d]", path, memberIndex)
			if _, ok := blocks[blockID]; !ok {
				issues = append(issues, issue("missing_scope_block", memberPath, blockID, fmt.Sprintf("scope %q references missing block %q", scope.ID, blockID), "use an existing block id"))
			}
			if _, ok := members[blockID]; ok {
				issues = append(issues, issue("duplicate_scope_block", memberPath, blockID, fmt.Sprintf("scope %q repeats block %q", scope.ID, blockID), "list each block once"))
			}
			if owner := owners[blockID]; owner != "" {
				issues = append(issues, issue("overlapping_scopes", memberPath, blockID, fmt.Sprintf("block %q belongs to scopes %q and %q", blockID, owner, scope.ID), "flat scopes must not overlap"))
			}
			members[blockID] = struct{}{}
			owners[blockID] = scope.ID
		}
		if len(scope.Interrupts) == 0 {
			issues = append(issues, issue("missing_scope_interrupts", path+".interrupts", scope.ID, fmt.Sprintf("scope %q requires at least one interrupt", scope.ID), "add an after or when interrupt"))
		}
		interruptIDs := map[string]struct{}{}
		for interruptIndex, interrupt := range scope.Interrupts {
			interruptPath := fmt.Sprintf("%s.interrupts[%d]", path, interruptIndex)
			if interrupt.ID == "" {
				issues = append(issues, issue("missing_scope_interrupt_id", interruptPath+".id", "", fmt.Sprintf("scope %q interrupt requires an id", scope.ID), "set a unique interrupt id"))
			} else if _, ok := interruptIDs[interrupt.ID]; ok {
				issues = append(issues, issue("duplicate_scope_interrupt_id", interruptPath+".id", interrupt.ID, fmt.Sprintf("scope %q repeats interrupt %q", scope.ID, interrupt.ID), "keep each interrupt id unique"))
			}
			interruptIDs[interrupt.ID] = struct{}{}
			if _, ok := blocks[interrupt.Target]; !ok {
				issues = append(issues, issue("missing_scope_interrupt_target", interruptPath+".target", interrupt.Target, fmt.Sprintf("scope %q interrupt references missing target %q", scope.ID, interrupt.Target), "use an existing block id"))
			}
			if _, ok := members[interrupt.Target]; ok {
				issues = append(issues, issue("scope_interrupt_target_inside", interruptPath+".target", interrupt.Target, fmt.Sprintf("scope %q interrupt target %q must be outside the scope", scope.ID, interrupt.Target), "target a block outside the scope"))
			}
			if (strings.TrimSpace(interrupt.Duration) == "") == (strings.TrimSpace(interrupt.Condition) == "") {
				issues = append(issues, issue("invalid_scope_interrupt", interruptPath, interrupt.ID, fmt.Sprintf("scope %q interrupt %q must define exactly one of duration or condition", scope.ID, interrupt.ID), "set duration or condition"))
			}
			if interrupt.Duration != "" {
				if err := orqcontract.ValidateDurationExpression(interrupt.Duration); err != nil {
					issues = append(issues, issue("invalid_scope_interrupt_duration", interruptPath+".duration", interrupt.Duration, fmt.Sprintf("scope %q interrupt duration is invalid", scope.ID), "set duration like 10s, 5m, or 1h"))
				}
			}
		}
	}
	return issues
}

func ValidateRuntimeGraph(definition WorkflowDefinition) []ValidationIssue {
	issues := make([]ValidationIssue, 0)
	if len(definition.Blocks) == 0 {
		issues = append(issues, issue("missing_blocks", "blocks", "", "workflow requires at least start and finish blocks", "add start and finish blocks"))
		return issues
	}
	blocks := make(map[string]BlockSpec, len(definition.Blocks))
	startIDs := make([]string, 0)
	finishIDs := make([]string, 0)
	terminalIDs := make([]string, 0)
	terminalKinds := map[BlockKind]bool{BlockKindFinish: true, BlockKindKill: true, BlockKindEnd: true}
	for index, block := range definition.Blocks {
		if block.ID == "" {
			continue
		}
		if _, exists := blocks[block.ID]; exists {
			continue
		}
		blocks[block.ID] = block
		switch block.Kind {
		case BlockKindStart:
			startIDs = append(startIDs, block.ID)
		case BlockKindFinish, BlockKindEnd:
			finishIDs = append(finishIDs, block.ID)
			terminalIDs = append(terminalIDs, block.ID)
		case BlockKindKill:
			terminalIDs = append(terminalIDs, block.ID)
		}
		path := fmt.Sprintf("blocks[%d]", index)
		if terminalKinds[block.Kind] && len(block.Outgoing) > 0 {
			issues = append(issues, issue("terminal_has_outgoing", path+".outgoing", block.ID, fmt.Sprintf("terminal block %q must not define outgoing edges", block.ID), "remove outgoing edges from finish and kill blocks"))
		}
		if !terminalKinds[block.Kind] && len(block.Outgoing) == 0 {
			issues = append(issues, issue("missing_outgoing", path+".outgoing", block.ID, fmt.Sprintf("block %q must define at least one outgoing edge", block.ID), "add an outgoing edge to an existing block id"))
		}
	}
	if len(startIDs) != 1 {
		sort.Strings(startIDs)
		issues = append(issues, issue("invalid_start_count", "blocks", fmt.Sprintf("%v", startIDs), fmt.Sprintf("workflow must contain exactly one start block, found %d", len(startIDs)), "keep exactly one start block"))
	}
	if len(terminalIDs) == 0 {
		issues = append(issues, issue("missing_terminal", "blocks", "", "workflow must contain at least one finish or kill block", "add a finish block for request completion or a kill block for token termination"))
	}
	if len(startIDs) != 1 || len(terminalIDs) == 0 {
		return issues
	}
	edgeIDs := map[string]bool{}
	for _, block := range definition.Blocks {
		if block.ID == "" {
			continue
		}
		if block.FailTarget != "" {
			if _, ok := blocks[block.FailTarget]; !ok {
				issues = append(issues, issue("missing_fail_target", "blocks."+block.ID+".failTarget", block.FailTarget, fmt.Sprintf("block %q fail target %q does not exist", block.ID, block.FailTarget), "point failTarget to an existing block id"))
			}
		}
		declaredErrors := map[string]struct{}{}
		for _, item := range block.Errors {
			declaredErrors[item.Name] = struct{}{}
		}
		seenErrorRoutes := map[string]struct{}{}
		for routeIndex, route := range block.ErrorRoutes {
			path := fmt.Sprintf("blocks.%s.errorRoutes[%d]", block.ID, routeIndex)
			if _, ok := declaredErrors[route.Error]; !ok {
				issues = append(issues, issue("unknown_error_route", path+".error", route.Error, fmt.Sprintf("block %q routes undeclared error %q", block.ID, route.Error), "declare the cube error before routing it"))
			}
			if _, ok := seenErrorRoutes[route.Error]; ok {
				issues = append(issues, issue("duplicate_error_route", path+".error", route.Error, fmt.Sprintf("block %q repeats route for error %q", block.ID, route.Error), "keep at most one route per error"))
			}
			seenErrorRoutes[route.Error] = struct{}{}
			if _, ok := blocks[route.Target]; !ok {
				issues = append(issues, issue("missing_error_target", path+".target", route.Target, fmt.Sprintf("block %q error route target %q does not exist", block.ID, route.Target), "point error routes to an existing block id"))
			}
		}
		for edgeIndex, outgoing := range block.Outgoing {
			path := fmt.Sprintf("blocks.%s.outgoing[%d]", block.ID, edgeIndex)
			if outgoing.ID == "" {
				issues = append(issues, issue("missing_edge_id", path+".id", "", fmt.Sprintf("edge from block %q must define an id", block.ID), "set a stable edge id"))
			} else if edgeIDs[outgoing.ID] {
				issues = append(issues, issue("duplicate_edge_id", path+".id", outgoing.ID, fmt.Sprintf("workflow contains duplicate edge id %q", outgoing.ID), "keep each edge id unique"))
			}
			edgeIDs[outgoing.ID] = true
			if outgoing.From != block.ID {
				issues = append(issues, issue("invalid_edge_source", path+".from", outgoing.From, fmt.Sprintf("edge %q source must match block %q", outgoing.ID, block.ID), "set from to the owning block id"))
			}
			if _, ok := blocks[outgoing.To]; !ok {
				issues = append(issues, issue("missing_edge_target", path+".to", outgoing.To, fmt.Sprintf("edge %q references missing target block %q", outgoing.ID, outgoing.To), "point the edge to an existing block id"))
			}
		}
	}

	startID := startIDs[0]
	visited := reachableBlocks(startID, blocks, definition.Scopes)

	for blockID := range blocks {
		if !visited[blockID] {
			issues = append(issues, issue("unreachable_block", "blocks."+blockID, blockID, fmt.Sprintf("block %q is not reachable from start", blockID), "connect the block into the graph or remove it"))
		}
	}
	for _, finishID := range finishIDs {
		if !visited[finishID] {
			issues = append(issues, issue("finish_unreachable", "blocks."+finishID, finishID, fmt.Sprintf("finish block %q is not reachable from start", finishID), "ensure the graph reaches the finish block"))
		}
	}
	issues = append(issues, validateCycles(blocks)...)

	return issues
}

func reachableBlocks(startID string, blocks map[string]BlockSpec, scopes []ScopeSpec) map[string]bool {
	visited := map[string]bool{}
	var walk func(string)
	walk = func(blockID string) {
		if visited[blockID] {
			return
		}
		visited[blockID] = true
		for _, target := range graphTargets(blocks[blockID]) {
			if _, ok := blocks[target]; ok {
				walk(target)
			}
		}
	}
	walk(startID)
	for changed := true; changed; {
		changed = false
		for _, scope := range scopes {
			active := false
			for _, blockID := range scope.Blocks {
				active = active || visited[blockID]
			}
			if !active {
				continue
			}
			for _, interrupt := range scope.Interrupts {
				if !visited[interrupt.Target] {
					walk(interrupt.Target)
					changed = true
				}
			}
		}
	}
	return visited
}

func graphTargets(block BlockSpec) []string {
	targets := make([]string, 0, len(block.Outgoing)+len(block.ErrorRoutes)+1)
	for _, outgoing := range block.Outgoing {
		targets = append(targets, outgoing.To)
	}
	if block.FailTarget != "" {
		targets = append(targets, block.FailTarget)
	}
	for _, route := range block.ErrorRoutes {
		targets = append(targets, route.Target)
	}
	return targets
}

func validateCycles(blocks map[string]BlockSpec) []ValidationIssue {
	issues := make([]ValidationIssue, 0)
	index := 0
	indexes := map[string]int{}
	lowLinks := map[string]int{}
	onStack := map[string]bool{}
	stack := []string{}
	var strongConnect func(string)
	strongConnect = func(blockID string) {
		indexes[blockID] = index
		lowLinks[blockID] = index
		index++
		stack = append(stack, blockID)
		onStack[blockID] = true

		for _, target := range graphTargets(blocks[blockID]) {
			if _, ok := blocks[target]; !ok {
				continue
			}
			if _, seen := indexes[target]; !seen {
				strongConnect(target)
				lowLinks[blockID] = min(lowLinks[blockID], lowLinks[target])
			} else if onStack[target] {
				lowLinks[blockID] = min(lowLinks[blockID], indexes[target])
			}
		}

		if lowLinks[blockID] != indexes[blockID] {
			return
		}
		component := []string{}
		for {
			last := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[last] = false
			component = append(component, last)
			if last == blockID {
				break
			}
		}
		issues = append(issues, validateCycleComponent(blocks, component)...)
	}

	for blockID := range blocks {
		if _, seen := indexes[blockID]; !seen {
			strongConnect(blockID)
		}
	}
	return issues
}

func validateCycleComponent(blocks map[string]BlockSpec, component []string) []ValidationIssue {
	inComponent := map[string]bool{}
	for _, blockID := range component {
		inComponent[blockID] = true
	}
	cyclic := len(component) > 1
	if !cyclic {
		for _, target := range graphTargets(blocks[component[0]]) {
			if target == component[0] {
				cyclic = true
				break
			}
		}
	}
	if !cyclic {
		return nil
	}

	loopIDs := []string{}
	for _, blockID := range component {
		if blocks[blockID].Kind == BlockKindLoopGateway {
			loopIDs = append(loopIDs, blockID)
		}
	}
	if len(loopIDs) == 0 {
		sort.Strings(component)
		return []ValidationIssue{issue("cycle_detected", "blocks", strings.Join(component, ","), fmt.Sprintf("cycle detected: %v", component), "route cycles through an explicit loop gateway with a repeat and exit path")}
	}

	issues := make([]ValidationIssue, 0)
	for _, loopID := range loopIDs {
		hasExternalExit := false
		for _, outgoing := range blocks[loopID].Outgoing {
			if outgoing.LoopRole == LoopRoleExit && !inComponent[outgoing.To] {
				hasExternalExit = true
				break
			}
		}
		if !hasExternalExit {
			issues = append(issues, issue("loop_exit_stays_in_cycle", "blocks."+loopID+".outgoing", loopID, fmt.Sprintf("loop gateway %q must have an exit route leaving its cycle", loopID), "point at least one exit route to a block outside the loop cycle"))
		}
	}
	return issues
}

func issue(kind, path, value, message, fix string) ValidationIssue {
	return ValidationIssue{Type: kind, Path: path, Value: value, Message: message, Fix: fix}
}
