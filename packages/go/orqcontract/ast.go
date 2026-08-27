// Package orqcontract parses and validates OrqFlow contracts.
package orqcontract

type Document struct {
	Syntax    string            `json:"syntax"`
	Package   string            `json:"package"`
	Options   map[string]string `json:"options,omitempty"`
	Imports   []Import          `json:"imports,omitempty"`
	Aliases   []Alias           `json:"aliases,omitempty"`
	Structs   []Struct          `json:"structs,omitempty"`
	Enums     []Enum            `json:"enums,omitempty"`
	Receivers []Receiver        `json:"receivers,omitempty"`
	Cubes     []Cube            `json:"cubes,omitempty"`
	Tasks     []Task            `json:"tasks,omitempty"`
	Flows     []Flow            `json:"flows,omitempty"`
}

type Import struct {
	Path  string `json:"path"`
	Alias string `json:"alias"`
}

type Alias struct {
	Name       string  `json:"name"`
	TargetType TypeRef `json:"targetType"`
}

type StructKind string

const (
	StructEntity  StructKind = "entity"
	StructType    StructKind = "type"
	StructEvent   StructKind = "event"
	StructCommand StructKind = "command"
)

type Struct struct {
	Kind       StructKind `json:"kind"`
	Name       string     `json:"name"`
	Fields     []Field    `json:"fields,omitempty"`
	Deprecated string     `json:"deprecated,omitempty"`
}

type Field struct {
	Name       string   `json:"name"`
	Type       TypeRef  `json:"type"`
	Tag        int      `json:"tag"`
	Attributes []string `json:"attributes,omitempty"`
	Deprecated string   `json:"deprecated,omitempty"`
}

type TypeRef struct {
	Name     string `json:"name"`
	Repeated bool   `json:"repeated,omitempty"`
}

type Enum struct {
	Name       string      `json:"name"`
	Values     []EnumValue `json:"values,omitempty"`
	Deprecated string      `json:"deprecated,omitempty"`
}

type EnumValue struct {
	Name       string `json:"name"`
	Value      int    `json:"value"`
	Deprecated string `json:"deprecated,omitempty"`
}

type Receiver struct {
	Name           string   `json:"name"`
	Accepts        string   `json:"accepts"`
	Returns        string   `json:"returns,omitempty"`
	IdempotencyKey string   `json:"idempotencyKey,omitempty"`
	Timeout        string   `json:"timeout,omitempty"`
	Emits          []string `json:"emits,omitempty"`
	Deprecated     string   `json:"deprecated,omitempty"`
}

type Cube struct {
	Name       string       `json:"name"`
	Input      string       `json:"input"`
	Output     string       `json:"output"`
	Errors     []string     `json:"errors,omitempty"`
	OnErrors   []ErrorRoute `json:"onErrors,omitempty"`
	Retry      *RetryPolicy `json:"retry,omitempty"`
	OnFail     string       `json:"onFail,omitempty"`
	Deprecated string       `json:"deprecated,omitempty"`
}

type Task struct {
	Name       string `json:"name"`
	Input      string `json:"input"`
	Output     string `json:"output,omitempty"`
	Timeout    string `json:"timeout,omitempty"`
	Deprecated string `json:"deprecated,omitempty"`
}

type ErrorRoute struct {
	Error  string `json:"error"`
	Target string `json:"target"`
}

type RetryPolicy struct {
	MaxAttempts int    `json:"maxAttempts"`
	Backoff     string `json:"backoff,omitempty"`
}

type Flow struct {
	Name       string      `json:"name"`
	Receiver   string      `json:"receiver"`
	Steps      []FlowStep  `json:"steps,omitempty"`
	Scopes     []FlowScope `json:"scopes,omitempty"`
	Returns    string      `json:"returns,omitempty"`
	Deprecated string      `json:"deprecated,omitempty"`
}

type FlowScope struct {
	Name       string      `json:"name"`
	Blocks     []string    `json:"blocks"`
	Interrupts []FlowRoute `json:"interrupts"`
}

type FlowStep struct {
	Name       string       `json:"name"`
	Kind       FlowStepKind `json:"kind"`
	Cube       string       `json:"cube,omitempty"`
	Set        []SetValue   `json:"set,omitempty"`
	Task       string       `json:"task,omitempty"`
	Receiver   string       `json:"receiver,omitempty"`
	Duration   string       `json:"duration,omitempty"`
	Timeout    string       `json:"timeout,omitempty"`
	Mode       string       `json:"mode,omitempty"`
	Status     string       `json:"status,omitempty"`
	JoinMode   string       `json:"joinMode,omitempty"`
	JoinQuorum int          `json:"joinQuorum,omitempty"`
	Next       string       `json:"next,omitempty"`
	Routes     []FlowRoute  `json:"routes,omitempty"`
	Deprecated string       `json:"deprecated,omitempty"`
}

type SetValue struct {
	Path       string `json:"path"`
	Value      any    `json:"value,omitempty"`
	SourcePath string `json:"sourcePath,omitempty"`
}

type FlowRoute struct {
	Target    string        `json:"target"`
	Condition string        `json:"condition,omitempty"`
	IsDefault bool          `json:"default,omitempty"`
	Role      FlowRouteRole `json:"role,omitempty"`
	Source    string        `json:"source,omitempty"`
	Delay     string        `json:"delay,omitempty"`
	Optional  bool          `json:"optional,omitempty"`
}
