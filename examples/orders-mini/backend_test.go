package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestValidateServiceReturnsDomainOutputOnly(t *testing.T) {
	request := serviceTaskRequest{
		Context: map[string]any{
			"_orqflow":    map[string]any{"request": map[string]any{"requestId": "req-1"}},
			"customer_id": "99999999-9999-9999-9999-999999999999",
			"items": []any{
				map[string]any{"product_id": "aaaaaaaa-0000-0000-0000-aaaaaaaaaaaa", "quantity": float64(2)},
			},
		},
	}
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/services/validate-order-v2", bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	handleService(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var response struct {
		Output map[string]any `json:"output"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if _, ok := response.Output["_orqflow"]; ok {
		t.Fatalf("validation output leaked reserved context: %#v", response.Output)
	}
	if response.Output["customer_id"] != "99999999-9999-9999-9999-999999999999" || response.Output["items"] == nil {
		t.Fatalf("validation output lost domain fields: %#v", response.Output)
	}
}
