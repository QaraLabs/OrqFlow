package workflow

const (
	SchemaKeyItems      = "items"
	SchemaKeyProperties = "properties"
	SchemaKeyRequired   = "required"
	SchemaKeyType       = "type"
)

type SchemaType string

const (
	SchemaTypeArray   SchemaType = "array"
	SchemaTypeBoolean SchemaType = "boolean"
	SchemaTypeInteger SchemaType = "integer"
	SchemaTypeNumber  SchemaType = "number"
	SchemaTypeObject  SchemaType = "object"
	SchemaTypeString  SchemaType = "string"
)
