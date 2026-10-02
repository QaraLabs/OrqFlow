package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const modelerGraph = `{"schemaVersion":"orqflow/v1","semantics":"bpmn","name":"ModelerTest","entry":{},"blocks":[{"id":"start","kind":"start","title":"Start","input":{},"outgoing":[{"id":"edge","from":"start","to":"end"}]},{"id":"end","kind":"end","title":"End","input":{},"endStatus":"token"}]}`

func TestModelerImportsAndValidatesNativeDrafts(t *testing.T) {
	handler := New(newFakeService())
	for _, source := range []string{modelerGraph, strings.Replace(modelerGraph, `"to":"end"`, `"to":"missing"`, 1)} {
		body, _ := json.Marshal(map[string]string{"filename": "draft.orq.json", "content": source})
		response := perform(handler, http.MethodPost, "/api/v1/modeler/import", string(body))
		if response.Code != http.StatusOK {
			t.Fatal(response.Body.String())
		}
		var result modelerResult
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.Definition == nil || result.Definition.Name != "ModelerTest" {
			t.Fatalf("draft lost: %+v", result)
		}
		wantValid := source == modelerGraph
		if result.Valid != wantValid || (len(result.Issues) == 0) != wantValid {
			t.Fatalf("invalid validation: %+v", result)
		}
		validation := perform(handler, http.MethodPost, "/api/v1/modeler/validate", `{"definition":`+source+`}`)
		if validation.Code != http.StatusOK || !strings.Contains(validation.Body.String(), `"valid":`+map[bool]string{true: "true", false: "false"}[wantValid]) {
			t.Fatalf("validation: %s", validation.Body.String())
		}
	}
}

func TestModelerBPMNImportPreservesCorpusAndRejectsPartialTranslation(t *testing.T) {
	handler := New(newFakeService())
	source, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "examples", "bpmn", "process_a.bpmn"))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"filename": "process.bpmn", "content": string(source)})
	response := perform(handler, http.MethodPost, "/api/v1/modeler/import", string(body))
	var result modelerResult
	if response.Code != http.StatusOK {
		t.Fatal(response.Body.String())
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !result.Valid || result.Definition == nil || result.Report == nil || result.Report.ExecutableElements != 264 || result.Report.Flows != 347 {
		t.Fatalf("corpus conversion incomplete: %+v", result)
	}
	unsupported := `<definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL"><process id="Unsupported" isExecutable="true"><startEvent id="start"/><scriptTask id="script"><script>println(1)</script></scriptTask></process></definitions>`
	body, _ = json.Marshal(map[string]string{"filename": "script.bpmn", "content": unsupported})
	response = perform(handler, http.MethodPost, "/api/v1/modeler/import", string(body))
	result = modelerResult{}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Valid || result.Definition != nil || len(result.Issues) == 0 || result.Report == nil {
		t.Fatalf("partial translation exposed as editable graph: %+v", result)
	}
}

func TestModelerRejectsMalformedOrLossyInput(t *testing.T) {
	handler := New(newFakeService())
	for _, tc := range []struct{ path, body string }{
		{"import", `{"content":"<broken"}`},
		{"import", `{"content":"{} trailing"}`},
		{"import", `{"content":"{\"unknown\":true}"}`},
		{"validate", `{"definition":{"name":"a","name":"b"}}`},
		{"validate", `{"definition":{"unknown":true}}`},
		{"validate", `{`},
		{"validate", `{"definition":{}} {}`},
		{"validate", `{"definition":{},"unknown":true}`},
		{"validate", `{}`},
		{"import", `{"content":"` + strings.Repeat("a", 8<<20) + `"}`},
	} {
		t.Run(tc.path+tc.body[:min(len(tc.body), 40)], func(t *testing.T) {
			response := perform(handler, http.MethodPost, "/api/v1/modeler/"+tc.path, tc.body)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("bad payload accepted: %d %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestModelerRoutesRespectControlTokenAndMethod(t *testing.T) {
	handler := New(newFakeService(), Options{ControlToken: "control"})
	for _, path := range []string{"import", "validate"} {
		response := perform(handler, http.MethodPost, "/api/v1/modeler/"+path, `{}`)
		if response.Code != http.StatusUnauthorized {
			t.Fatal("modeler bypassed configured control token")
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/modeler/"+path, nil)
		req.Header.Set("Authorization", "Bearer control")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("method accepted: %d", rec.Code)
		}
	}
}
