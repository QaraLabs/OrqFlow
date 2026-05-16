package workflow

import (
	"testing"

	"github.com/samber/lo"
)

func TestValidatePayloadNestedObjectsAndArrays(t *testing.T) {
	schema := map[string]any{
		SchemaKeyType:     string(SchemaTypeObject),
		SchemaKeyRequired: []any{"customer", "items"},
		SchemaKeyProperties: map[string]any{
			"customer": map[string]any{
				SchemaKeyType:     string(SchemaTypeObject),
				SchemaKeyRequired: []any{"id"},
				SchemaKeyProperties: map[string]any{
					"id": map[string]any{SchemaKeyType: string(SchemaTypeString)},
				},
			},
			"items": map[string]any{
				SchemaKeyType: string(SchemaTypeArray),
				SchemaKeyItems: map[string]any{
					SchemaKeyType:     string(SchemaTypeObject),
					SchemaKeyRequired: []any{"quantity"},
					SchemaKeyProperties: map[string]any{
						"quantity": map[string]any{SchemaKeyType: string(SchemaTypeInteger)},
					},
				},
			},
		},
	}

	issues := ValidatePayload(schema, map[string]any{
		"customer": map[string]any{},
		"items":    []any{map[string]any{"quantity": 1.5}},
	})

	if len(issues) != 2 {
		t.Fatalf("expected two validation issues, got %+v", issues)
	}
	paths := lo.SliceToMap(issues, func(issue ValidationIssue) (string, bool) {
		return issue.Path, true
	})
	if !paths["payload.customer.id"] || !paths["payload.items[0].quantity"] {
		t.Fatalf("expected nested paths, got %+v", issues)
	}
}

func TestValidatePayloadAcceptsIntegerFloatAndRejectsInvalidEntrySchema(t *testing.T) {
	validSchema := map[string]any{
		SchemaKeyType: string(SchemaTypeObject),
		SchemaKeyProperties: map[string]any{
			"count": map[string]any{SchemaKeyType: string(SchemaTypeInteger)},
		},
	}
	if issues := ValidatePayload(validSchema, map[string]any{"count": float64(2)}); len(issues) != 0 {
		t.Fatalf("expected integer-valued float to pass, got %+v", issues)
	}

	invalidSchema := map[string]any{SchemaKeyType: string(SchemaTypeArray)}
	if issues := ValidatePayload(invalidSchema, map[string]any{}); len(issues) != 1 || issues[0].Type != "invalid_entry_schema" {
		t.Fatalf("expected invalid entry schema issue, got %+v", issues)
	}
}

func TestValidatePayloadRejectsInvalidUUIDFormat(t *testing.T) {
	schema := map[string]any{
		SchemaKeyType: string(SchemaTypeObject),
		SchemaKeyProperties: map[string]any{
			"customer_id": map[string]any{SchemaKeyType: string(SchemaTypeString), SchemaKeyFormat: SchemaFormatUUID},
		},
	}
	if issues := ValidatePayload(schema, map[string]any{"customer_id": "11111111-1111-1111-1111-111111111111"}); len(issues) != 0 {
		t.Fatalf("expected valid uuid to pass, got %+v", issues)
	}
	for _, input := range []string{
		"customer-1",
		"urn:uuid:11111111-1111-1111-1111-111111111111",
	} {
		issues := ValidatePayload(schema, map[string]any{"customer_id": input})
		if len(issues) != 1 || issues[0].Type != "invalid_payload_format" || issues[0].Path != "payload.customer_id" {
			t.Fatalf("expected invalid uuid format issue for %q, got %+v", input, issues)
		}
	}
}
