// Package orqcontract parses and validates OrqFlow contracts.
package orqcontract

type Document struct {
	Syntax    string
	Package   string
	Options   map[string]string
	Imports   []Import
	Backends  BackendConfig
	Aliases   []Alias
	Structs   []Struct
	Enums     []Enum
	Receivers []Receiver
	Cubes     []Cube
	Flows     []Flow
	Layouts   []Layout
}

type Import struct {
	Path  string
	Alias string
}

type BackendConfig struct {
	Declared bool
	Entries  []Backend
}

type Backend struct {
	Name    string
	Sources []string
	Default bool
}

type Alias struct {
	Name       string
	TargetType TypeRef
}

type StructKind string

const (
	StructEntity  StructKind = "entity"
	StructType    StructKind = "type"
	StructEvent   StructKind = "event"
	StructCommand StructKind = "command"
)

type Struct struct {
	Kind       StructKind
	Name       string
	Fields     []Field
	Relations  []Relation
	Deprecated string
}

type Field struct {
	Name       string
	Type       TypeRef
	Tag        int
	Attributes []string
	Deprecated string
}

type TypeRef struct {
	Name     string
	Repeated bool
}

type Relation struct {
	Name        string
	Target      TypeRef
	LocalField  string
	RemoteType  string
	RemoteField string
}

type Enum struct {
	Name       string
	Values     []EnumValue
	Deprecated string
}

type EnumValue struct {
	Name       string
	Value      int
	Deprecated string
}

type Receiver struct {
	Name           string
	Accepts        string
	Returns        string
	Backend        string
	IdempotencyKey string
	Timeout        string
	Emits          []string
	Deprecated     string
}

type Cube struct {
	Name       string
	Input      string
	Output     string
	Backend    string
	Errors     []string
	OnErrors   []ErrorRoute
	Retry      *RetryPolicy
	OnFail     string
	Deprecated string
}

type ErrorRoute struct {
	Error  string
	Target string
}

type RetryPolicy struct {
	MaxAttempts int
	Backoff     string
}

type Flow struct {
	Name       string
	Receiver   string
	Steps      []FlowStep
	Returns    string
	Deprecated string
}

type FlowStep struct {
	Name       string
	Kind       FlowStepKind
	Cube       string
	Receiver   string
	Duration   string
	Color      string
	Next       string
	Note       string
	Routes     []FlowRoute
	Deprecated string
}

type FlowRoute struct {
	Target     string
	Condition  string
	IsDefault  bool
	Annotation string
	Role       FlowRouteRole
}

type Layout struct {
	Flow   string
	Blocks []LayoutBlock
}

type LayoutBlock struct {
	BlockID string
	X       int
	Y       int
}
