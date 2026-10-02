package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/QaraLabs/OrqFlow/packages/go/orqbpmn"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

type modelerResult struct {
	Definition *orqgraph.WorkflowDefinition `json:"definition,omitempty"`
	Valid      bool                         `json:"valid"`
	Issues     []orqgraph.Issue             `json:"issues"`
	Report     *orqbpmn.Report              `json:"report,omitempty"`
}

func (h *Handler) registerModelerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/modeler/import", h.modelerImport)
	mux.HandleFunc("/api/v1/modeler/validate", h.modelerValidate)
}

func (h *Handler) modelerImport(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Filename string `json:"filename"`
		Content  string `json:"content"`
	}
	if !decodeModelerInput(w, r, &input) {
		return
	}
	result := modelerResult{Issues: []orqgraph.Issue{}}
	var definition orqgraph.WorkflowDefinition
	var err error
	if strings.HasPrefix(strings.TrimSpace(input.Content), "<") {
		imported, importErr := orqbpmn.Import([]byte(input.Content))
		if imported == nil {
			badRequest(w, ErrorCodeInvalidRequest, importErr.Error())
			return
		}
		result.Report = &imported.Report
		if importErr != nil {
			// A partial BPMN translation is never promoted to an editable/deployable
			// graph: doing so would silently lose unsupported executable semantics.
			for _, diagnostic := range imported.Report.Diagnostics {
				result.Issues = append(result.Issues, orqgraph.Issue{Code: diagnostic.Code, Path: diagnostic.ID, ID: diagnostic.ID, Message: diagnostic.Message})
			}
			writeJSON(w, http.StatusOK, result)
			return
		}
		definition = imported.Definition
	} else {
		definition, err = orqgraph.Decode([]byte(input.Content))
		if err != nil {
			badRequest(w, ErrorCodeInvalidRequest, err.Error())
			return
		}
	}
	result.Definition = &definition
	result.Issues = graphIssues(definition)
	result.Valid = len(result.Issues) == 0
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) modelerValidate(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Definition json.RawMessage `json:"definition"`
	}
	if !decodeModelerInput(w, r, &input) {
		return
	}
	definition, err := orqgraph.Decode(input.Definition)
	if err != nil {
		badRequest(w, ErrorCodeInvalidRequest, err.Error())
		return
	}
	issues := graphIssues(definition)
	writeJSON(w, http.StatusOK, modelerResult{Valid: len(issues) == 0, Issues: issues})
}

func graphIssues(definition orqgraph.WorkflowDefinition) []orqgraph.Issue {
	var invalid *orqgraph.ValidationError
	if errors.As(orqgraph.Validate(definition), &invalid) {
		return invalid.Issues
	}
	return []orqgraph.Issue{}
}

func decodeModelerInput(w http.ResponseWriter, r *http.Request, input any) bool {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(input); err != nil {
		badRequest(w, ErrorCodeInvalidRequest, "invalid modeler payload: "+err.Error())
		return false
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		badRequest(w, ErrorCodeInvalidRequest, "modeler payload must contain one JSON object")
		return false
	}
	return true
}
