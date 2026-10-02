// Package orqgraph defines the explicit, versioned workflow graph shared by compilers and runtime.
package orqgraph

type WorkflowDefinition struct {
	SchemaVersion string      `json:"schemaVersion,omitempty"`
	Semantics     string      `json:"semantics,omitempty"`
	Name          string      `json:"name"`
	Description   string      `json:"description,omitempty"`
	Entry         EntrySpec   `json:"entry"`
	Blocks        []BlockSpec `json:"blocks"`
	Scopes        []ScopeSpec `json:"scopes,omitempty"`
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
	ID             string            `json:"id"`
	ParentID       string            `json:"parentId,omitempty"`
	ChildStart     string            `json:"childStart,omitempty"`
	SourceKind     string            `json:"sourceKind,omitempty"`
	AsyncBefore    bool              `json:"asyncBefore,omitempty"`
	AsyncAfter     bool              `json:"asyncAfter,omitempty"`
	Position       *Position         `json:"position,omitempty"`
	InputMappings  []Mapping         `json:"inputMappings,omitempty"`
	OutputMappings []Mapping         `json:"outputMappings,omitempty"`
	Title          string            `json:"title"`
	Kind           BlockKind         `json:"kind"`
	Description    string            `json:"description,omitempty"`
	Outgoing       []FlowEdgeSpec    `json:"outgoing,omitempty"`
	Topic          string            `json:"topic,omitempty"`
	Input          EntrySpec         `json:"input"`
	Duration       string            `json:"duration,omitempty"`
	Retry          *RetryPolicy      `json:"retry,omitempty"`
	Errors         []CubeErrorSpec   `json:"errors,omitempty"`
	ErrorRoutes    []ErrorRouteSpec  `json:"errorRoutes,omitempty"`
	FailTarget     string            `json:"failTarget,omitempty"`
	EndStatus      string            `json:"endStatus,omitempty"`
	Set            []SetValue        `json:"set,omitempty"`
	Task           string            `json:"task,omitempty"`
	HumanTask      *HumanTaskSpec    `json:"humanTask,omitempty"`
	Mode           string            `json:"mode,omitempty"`
	JoinMode       string            `json:"joinMode,omitempty"`
	JoinQuorum     int               `json:"joinQuorum,omitempty"`
	JoinArrivals   []JoinArrivalSpec `json:"joinArrivals,omitempty"`
	Gateway        *GatewaySpec      `json:"gateway,omitempty"`
	Deprecated     string            `json:"deprecated,omitempty"`
	ThrowCode      string            `json:"throwCode,omitempty"`
	ThrowKind      string            `json:"throwKind,omitempty"`
}

// HumanTaskSpec preserves assignment and form metadata for a durable user task.
// Values may be literals or expressions in the supported pure expression language.
type HumanTaskSpec struct {
	Assignee        string `json:"assignee,omitempty"`
	CandidateUsers  string `json:"candidateUsers,omitempty"`
	CandidateGroups string `json:"candidateGroups,omitempty"`
	FormKey         string `json:"formKey,omitempty"`
	DueDate         string `json:"dueDate,omitempty"`
	FollowUpDate    string `json:"followUpDate,omitempty"`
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
	ActivityID string               `json:"activityId,omitempty"`
	Blocks     []string             `json:"blocks"`
	Interrupts []ScopeInterruptSpec `json:"interrupts"`
}

type ScopeInterruptSpec struct {
	ID              string `json:"id"`
	Target          string `json:"target"`
	ArrivalID       string `json:"arrivalId,omitempty"`
	Duration        string `json:"duration,omitempty"`
	Condition       string `json:"condition,omitempty"`
	ErrorCode       string `json:"errorCode,omitempty"`
	EscalationCode  string `json:"escalationCode,omitempty"`
	NonInterrupting bool   `json:"nonInterrupting,omitempty"`
}

// Position preserves the source diagram coordinates without affecting execution.
type Position struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Mapping evaluates Expression in the current variables, or assigns Value literally.
type Mapping struct {
	Name       string `json:"name"`
	Expression string `json:"expression,omitempty"`
	Value      any    `json:"value,omitempty"`
}

const (
	SchemaVersion = "orqflow/v1"
	SemanticsBPMN = "bpmn"
)
