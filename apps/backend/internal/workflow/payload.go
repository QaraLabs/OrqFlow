package workflow

import (
	"fmt"
	"math"
	"strings"

	"github.com/google/uuid"
)

func ValidatePayload(schema map[string]any, payload map[string]any) []ValidationIssue {
	if len(schema) == 0 {
		return nil
	}
	issues := make([]ValidationIssue, 0)
	typeName, _ := schema[SchemaKeyType].(string)
	if typeName != "" && SchemaType(typeName) != SchemaTypeObject {
		issues = append(issues, issue("invalid_entry_schema", "entry.schema.type", typeName, "entry.schema.type must be object in MVP", "set schema.type to object"))
		return issues
	}
	required, _ := schema[SchemaKeyRequired].([]any)
	for _, item := range required {
		name, _ := item.(string)
		if _, ok := payload[name]; !ok {
			issues = append(issues, issue("missing_required_field", "payload."+name, name, fmt.Sprintf("payload is missing required field %q", name), "provide the required field in the create-request payload"))
		}
	}
	properties, _ := schema[SchemaKeyProperties].(map[string]any)
	for key, specAny := range properties {
		spec, _ := specAny.(map[string]any)
		value, ok := payload[key]
		if !ok {
			continue
		}
		expected, _ := spec[SchemaKeyType].(string)
		if expected == "" {
			continue
		}
		if !matchesType(expected, value) {
			issues = append(issues, issue("invalid_payload_type", "payload."+key, key, fmt.Sprintf("payload field %q must be %s", key, expected), "fix the payload field type to match entry.schema"))
			continue
		}
		if format, _ := spec[SchemaKeyFormat].(string); format != "" && !matchesFormat(format, value) {
			issues = append(issues, issue("invalid_payload_format", "payload."+key, key, fmt.Sprintf("payload field %q must use %s format", key, format), "fix the payload field format to match entry.schema"))
			continue
		}
		switch SchemaType(expected) {
		case SchemaTypeObject:
			childPayload, _ := value.(map[string]any)
			for _, childIssue := range ValidatePayload(spec, childPayload) {
				childIssue.Path = "payload." + key + strings.TrimPrefix(childIssue.Path, "payload")
				issues = append(issues, childIssue)
			}
		case SchemaTypeArray:
			items, _ := value.([]any)
			itemSpec, _ := spec[SchemaKeyItems].(map[string]any)
			for itemIndex, item := range items {
				itemPayload, ok := item.(map[string]any)
				if !ok || len(itemSpec) == 0 {
					continue
				}
				for _, childIssue := range ValidatePayload(itemSpec, itemPayload) {
					childIssue.Path = fmt.Sprintf("payload.%s[%d]%s", key, itemIndex, strings.TrimPrefix(childIssue.Path, "payload"))
					issues = append(issues, childIssue)
				}
			}
		}
	}
	return issues
}

func matchesFormat(format string, value any) bool {
	switch format {
	case SchemaFormatUUID:
		text, ok := value.(string)
		if !ok {
			return false
		}
		parsed, err := uuid.Parse(text)
		return err == nil && strings.EqualFold(parsed.String(), text)
	default:
		return true
	}
}

func matchesType(expected string, value any) bool {
	switch SchemaType(expected) {
	case SchemaTypeString:
		_, ok := value.(string)
		return ok
	case SchemaTypeNumber:
		switch value.(type) {
		case float64, float32, int, int32, int64:
			return true
		}
		return false
	case SchemaTypeInteger:
		switch value := value.(type) {
		case int, int32, int64:
			return true
		case float64:
			return value == math.Trunc(value)
		}
		return false
	case SchemaTypeBoolean:
		_, ok := value.(bool)
		return ok
	case SchemaTypeArray:
		_, ok := value.([]any)
		return ok
	case SchemaTypeObject:
		_, ok := value.(map[string]any)
		return ok
	}
	return true
}
