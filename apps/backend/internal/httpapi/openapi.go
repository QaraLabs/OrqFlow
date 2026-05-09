package httpapi

import (
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/getkin/kin-openapi/openapi3"
)

func BuildOpenAPI(snapshot workflow.WorkflowSnapshot) *openapi3.T {
	schema := schemaFromMap(snapshot.Definition.Entry.Schema)
	doc := &openapi3.T{
		OpenAPI: "3.1.0",
		Info: &openapi3.Info{
			Title:   "OrqFlow Runtime API",
			Version: snapshot.ShortCommitHash,
		},
		Paths: openapi3.NewPaths(),
	}
	createdDescription := "Request created"
	validationDescription := "Validation error"
	responses := openapi3.NewResponses()
	responses.Set("201", &openapi3.ResponseRef{Value: &openapi3.Response{Description: &createdDescription}})
	responses.Set("400", &openapi3.ResponseRef{Value: &openapi3.Response{Description: &validationDescription}})
	doc.Paths.Set("/api/v1/requests", &openapi3.PathItem{
		Post: &openapi3.Operation{
			RequestBody: &openapi3.RequestBodyRef{Value: &openapi3.RequestBody{
				Required: true,
				Content: openapi3.Content{
					"application/json": &openapi3.MediaType{Schema: &openapi3.SchemaRef{Value: schema}, Example: snapshot.Definition.Entry.Example},
				},
			}},
			Responses: responses,
		},
	})
	readDescription := "Successful response"
	genericResponses := openapi3.NewResponses()
	genericResponses.Set("200", &openapi3.ResponseRef{Value: &openapi3.Response{Description: &readDescription}})
	doc.Paths.Set("/api/v1/workflow", &openapi3.PathItem{Get: &openapi3.Operation{Responses: genericResponses}})
	doc.Paths.Set("/api/v1/requests/{requestId}", &openapi3.PathItem{Get: &openapi3.Operation{Responses: genericResponses}})
	doc.Paths.Set("/api/v1/requests/{requestId}/executions/{executionId}/messages/{topic}", &openapi3.PathItem{Post: &openapi3.Operation{Responses: genericResponses}})
	doc.Paths.Set("/api/v1/operator/requests", &openapi3.PathItem{Get: &openapi3.Operation{Responses: genericResponses}})
	doc.Paths.Set("/api/v1/operator/requests/search", &openapi3.PathItem{Get: &openapi3.Operation{Responses: genericResponses}})
	doc.Paths.Set("/api/v1/operator/runtime", &openapi3.PathItem{Get: &openapi3.Operation{Responses: genericResponses}})
	doc.Paths.Set("/api/v1/operator/topics", &openapi3.PathItem{Get: &openapi3.Operation{Responses: genericResponses}})
	doc.Paths.Set("/api/v1/operator/stream", &openapi3.PathItem{Get: &openapi3.Operation{Responses: genericResponses}})
	doc.Paths.Set("/api/v1/operator/logs", &openapi3.PathItem{Get: &openapi3.Operation{Responses: genericResponses}})
	doc.Paths.Set("/api/v1/operator/mock", &openapi3.PathItem{
		Get:  &openapi3.Operation{Responses: genericResponses},
		Post: &openapi3.Operation{Responses: genericResponses},
	})
	doc.Paths.Set("/api/v1/operator/requests/{requestId}/actions", &openapi3.PathItem{Post: &openapi3.Operation{Responses: genericResponses}})
	doc.Paths.Set("/api/v1/operator/requests/{requestId}/teleport", &openapi3.PathItem{Post: &openapi3.Operation{Responses: genericResponses}})
	return doc
}

func schemaFromMap(input map[string]any) *openapi3.Schema {
	schema := &openapi3.Schema{Properties: openapi3.Schemas{}}
	if typeName, ok := input[workflow.SchemaKeyType].(string); ok && typeName != "" {
		schema.Type = &openapi3.Types{typeName}
	}
	if required, ok := input[workflow.SchemaKeyRequired].([]any); ok {
		for _, item := range required {
			if name, ok := item.(string); ok {
				schema.Required = append(schema.Required, name)
			}
		}
	}
	if properties, ok := input[workflow.SchemaKeyProperties].(map[string]any); ok {
		for name, raw := range properties {
			mapping, _ := raw.(map[string]any)
			schema.Properties[name] = &openapi3.SchemaRef{Value: schemaFromMap(mapping)}
		}
	}
	if items, ok := input[workflow.SchemaKeyItems].(map[string]any); ok {
		schema.Items = &openapi3.SchemaRef{Value: schemaFromMap(items)}
	}
	return schema
}
