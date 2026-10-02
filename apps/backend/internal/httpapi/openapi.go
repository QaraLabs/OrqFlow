package httpapi

import (
	"net/http"
	"strconv"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func (h *Handler) openapi(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	workflowID := r.URL.Query().Get("workflowId")
	if workflowID == "" {
		badRequest(w, ErrorCodeInvalidRequest, "workflowId is required")
		return
	}
	snapshot, err := h.service.Workflow(r.Context(), workflowID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, openAPIDocument(snapshot))
}

func openAPIDocument(snapshot workflow.WorkflowSnapshot) map[string]any {
	workflowID := snapshot.Definition.Name
	paths := map[string]any{
		routeWorkflows + "/" + workflowID + "/requests": map[string]any{
			"post": startRequestOperation(workflowID, snapshot.Definition.Entry),
		},
	}
	for _, block := range snapshot.Definition.Blocks {
		if block.Kind != workflow.BlockKindReceive || block.Topic == "" {
			continue
		}
		paths[routeMessages+block.Topic] = map[string]any{
			"post": correlatedMessageOperation(workflowID, block),
		}
		paths[routeRequests+"/{requestId}/executions/{executionId}/messages/"+block.Topic] = map[string]any{
			"post": directMessageOperation(workflowID, block),
		}
	}
	version := snapshot.ShortCommitHash
	if version == "" {
		version = "0.0.0"
	}
	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       workflowID,
			"version":     version,
			"description": snapshot.Definition.Description,
		},
		"paths": paths,
	}
}

func startRequestOperation(workflowID string, input workflow.EntrySpec) map[string]any {
	return map[string]any{
		"tags":        []any{workflowID},
		"summary":     "Start " + workflowID,
		"operationId": "start" + workflowID,
		"parameters":  []any{headerParameter("X-OrqFlow-Business-Key")},
		"requestBody": jsonRequestBody(input.Schema, input.Example),
		"responses":   requestResponses(http.StatusCreated),
	}
}

func correlatedMessageOperation(workflowID string, block workflow.BlockSpec) map[string]any {
	legacySchema := map[string]any{
		"type":     "object",
		"required": []any{"payload"},
		"not":      map[string]any{"required": []any{"workflowId"}},
		"properties": map[string]any{
			"requestId":   map[string]any{"type": "string", "format": "uuid"},
			"businessKey": map[string]any{"type": "string"},
			"payload":     block.Input.Schema,
		},
		"anyOf": []any{
			map[string]any{"required": []any{"requestId"}},
			map[string]any{"required": []any{"businessKey"}},
		},
	}
	publishSchema := map[string]any{
		"type":     "object",
		"required": []any{"workflowId", "messageId", "payload"},
		"properties": map[string]any{
			"workflowId":  map[string]any{"type": "string", "const": workflowID},
			"messageId":   map[string]any{"type": "string"},
			"requestId":   map[string]any{"type": "string", "format": "uuid"},
			"businessKey": map[string]any{"type": "string"},
			"payload":     block.Input.Schema,
			"ttlSeconds":  map[string]any{"type": "integer", "minimum": 1, "maximum": 2592000, "default": 604800},
		},
		"oneOf": []any{
			map[string]any{"required": []any{"requestId"}},
			map[string]any{"required": []any{"businessKey"}},
		},
	}
	example := map[string]any{"workflowId": workflowID, "messageId": "decision-42", "businessKey": "business-key", "payload": block.Input.Example}
	responses := requestResponses(http.StatusOK)
	responses["202"] = map[string]any{
		"description": "Message durably accepted",
		"content": map[string]any{"application/json": map[string]any{"schema": map[string]any{
			"type": "object", "required": []any{"messageId", "status", "expiresAt"},
			"properties": map[string]any{
				"messageId": map[string]any{"type": "string"}, "status": map[string]any{"type": "string", "enum": []any{"pending", "consumed"}},
				"expiresAt":  map[string]any{"type": "string", "format": "date-time"},
				"consumedBy": map[string]any{"type": "object", "properties": map[string]any{"requestId": map[string]any{"type": "string"}, "executionId": map[string]any{"type": "string"}}},
			},
		}}},
	}
	return map[string]any{
		"tags":        []any{workflowID},
		"summary":     "Publish or correlate " + block.Title,
		"operationId": "publishOrCorrelate" + block.Title,
		"requestBody": jsonRequestBody(map[string]any{"oneOf": []any{publishSchema, legacySchema}}, example),
		"responses":   responses,
	}
}

func directMessageOperation(workflowID string, block workflow.BlockSpec) map[string]any {
	schema := map[string]any{
		"type":       "object",
		"required":   []any{"payload"},
		"properties": map[string]any{"payload": block.Input.Schema, "messageId": map[string]any{"type": "string"}},
	}
	return map[string]any{
		"tags":        []any{workflowID},
		"summary":     "Send " + block.Title + " to an execution",
		"operationId": "deliver" + block.Title,
		"parameters": []any{
			pathParameter("requestId"),
			pathParameter("executionId"),
		},
		"requestBody": jsonRequestBody(schema, map[string]any{"payload": block.Input.Example}),
		"responses":   requestResponses(http.StatusOK),
	}
}

func jsonRequestBody(schema map[string]any, example map[string]any) map[string]any {
	return map[string]any{
		"required": true,
		"content": map[string]any{
			"application/json": map[string]any{"schema": schema, "example": example},
		},
	}
}

func headerParameter(name string) map[string]any {
	return map[string]any{"name": name, "in": "header", "required": false, "schema": map[string]any{"type": "string"}}
}

func pathParameter(name string) map[string]any {
	return map[string]any{"name": name, "in": "path", "required": true, "schema": map[string]any{"type": "string", "format": "uuid"}}
}

func requestResponses(successStatus int) map[string]any {
	return map[string]any{
		strconv.Itoa(successStatus): map[string]any{
			"description": "Request accepted",
			"content": map[string]any{"application/json": map[string]any{"schema": map[string]any{
				"type":     "object",
				"required": []any{"requestId", "workflowId", "status"},
				"properties": map[string]any{
					"requestId":  map[string]any{"type": "string", "format": "uuid"},
					"workflowId": map[string]any{"type": "string"},
					"status":     map[string]any{"type": "string"},
				},
			}}},
		},
		"400": map[string]any{"description": "Invalid request payload"},
		"404": map[string]any{"description": "Workflow request or receiver not found"},
		"409": map[string]any{"description": "Message correlation is ambiguous"},
	}
}
