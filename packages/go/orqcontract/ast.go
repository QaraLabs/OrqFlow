// Package orqcontract parses and validates OrqFlow contracts.
package orqcontract

type Document struct {
	Syntax    string            `json:"syntax"`
	Package   string            `json:"package"`
	Options   map[string]string `json:"options,omitempty"`
	Imports   []Import          `json:"imports,omitempty"`
	Backends  BackendConfig     `json:"backends,omitempty"`
	Aliases   []Alias           `json:"aliases,omitempty"`
	Structs   []Struct          `json:"structs,omitempty"`
	Enums     []Enum            `json:"enums,omitempty"`
	Receivers []Receiver        `json:"receivers,omitempty"`
	Cubes     []Cube            `json:"cubes,omitempty"`
	Tasks     []Task            `json:"tasks,omitempty"`
	Flows     []Flow            `json:"flows,omitempty"`
	Layouts   []Layout          `json:"layouts,omitempty"`
}

type Import struct {
	Path  string `json:"path"`
	Alias string `json:"alias"`
}

type BackendConfig struct {
	Declared bool      `json:"declared,omitempty"`
	Entries  []Backend `json:"entries,omitempty"`
}

type Backend struct {
	Name    string   `json:"name"`
	Sources []string `json:"sources,omitempty"`
	Default bool     `json:"default,omitempty"`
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
	Relations  []Relation `json:"relations,omitempty"`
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

type Relation struct {
	Name        string  `json:"name"`
	Target      TypeRef `json:"target"`
	LocalField  string  `json:"localField"`
	RemoteType  string  `json:"remoteType"`
	RemoteField string  `json:"remoteField"`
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
	Backend        string   `json:"backend,omitempty"`
	IdempotencyKey string   `json:"idempotencyKey,omitempty"`
	Timeout        string   `json:"timeout,omitempty"`
	Emits          []string `json:"emits,omitempty"`
	Deprecated     string   `json:"deprecated,omitempty"`
}

type Cube struct {
	Name       string       `json:"name"`
	Input      string       `json:"input"`
	Output     string       `json:"output"`
	Backend    string       `json:"backend,omitempty"`
	Undo       string       `json:"undo,omitempty"`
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
	Backend    string `json:"backend,omitempty"`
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
	Name       string     `json:"name"`
	Receiver   string     `json:"receiver"`
	Steps      []FlowStep `json:"steps,omitempty"`
	Returns    string     `json:"returns,omitempty"`
	Deprecated string     `json:"deprecated,omitempty"`
}

type FlowStep struct {
	Name       string       `json:"name"`
	Kind       FlowStepKind `json:"kind"`
	Cube       string       `json:"cube,omitempty"`
	Task       string       `json:"task,omitempty"`
	Receiver   string       `json:"receiver,omitempty"`
	Duration   string       `json:"duration,omitempty"`
	Timeout    string       `json:"timeout,omitempty"`
	Mode       string       `json:"mode,omitempty"`
	Status     string       `json:"status,omitempty"`
	Rollback   bool         `json:"rollback,omitempty"`
	JoinMode   string       `json:"joinMode,omitempty"`
	JoinQuorum int          `json:"joinQuorum,omitempty"`
	Color      string       `json:"color,omitempty"`
	Next       string       `json:"next,omitempty"`
	Note       string       `json:"note,omitempty"`
	Routes     []FlowRoute  `json:"routes,omitempty"`
	Deprecated string       `json:"deprecated,omitempty"`
}

type FlowRoute struct {
	Target     string        `json:"target"`
	Condition  string        `json:"condition,omitempty"`
	IsDefault  bool          `json:"default,omitempty"`
	Annotation string        `json:"annotation,omitempty"`
	Role       FlowRouteRole `json:"role,omitempty"`
	Source     string        `json:"source,omitempty"`
	Delay      string        `json:"delay,omitempty"`
	Optional   bool          `json:"optional,omitempty"`
}

type Layout struct {
	Flow   string        `json:"flow"`
	Blocks []LayoutBlock `json:"blocks,omitempty"`
}

type LayoutBlock struct {
	BlockID string `json:"blockId"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
}
