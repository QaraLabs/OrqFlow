package workflow

const (
	SchemaKeyItems      = "items"
	SchemaKeyFormat     = "format"
	SchemaKeyProperties = "properties"
	SchemaKeyRequired   = "required"
	SchemaKeyType       = "type"
)

const SchemaFormatUUID = "uuid"

type SchemaType string

const (
	SchemaTypeArray   SchemaType = "array"
	SchemaTypeBoolean SchemaType = "boolean"
	SchemaTypeInteger SchemaType = "integer"
	SchemaTypeNumber  SchemaType = "number"
	SchemaTypeObject  SchemaType = "object"
	SchemaTypeString  SchemaType = "string"
)
