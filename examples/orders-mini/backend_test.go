package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QaraLabs/OrqFlow/examples/orders-mini/gen/ordersv1"
	"github.com/google/uuid"
)

func TestValidateServiceReturnsDomainOutputOnly(t *testing.T) {
	request := serviceTaskRequest{
		Input: map[string]any{
			"customer_id": "99999999-9999-9999-9999-999999999999",
			"items": []any{
				map[string]any{"product_id": "aaaaaaaa-0000-0000-0000-aaaaaaaaaaaa", "quantity": float64(2)},
			},
		},
		Context: map[string]any{
			"_orqflow":    map[string]any{"request": map[string]any{"requestId": "req-1"}},
			"customer_id": "context-customer-should-not-win",
			"items":       []any{map[string]any{"product_id": "context-item-should-not-win"}},
		},
	}
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/services/steps-validate-order-v2", bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	handleOrdersService(rec, req)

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

func TestPriceOrderServiceUsesInputInsteadOfContext(t *testing.T) {
	raw, err := json.Marshal(serviceTaskRequest{
		Input:   map[string]any{"customer_id": "input-customer"},
		Context: map[string]any{"customer_id": "context-customer"},
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/services/steps-price-order", bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	handlePricingService(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected steps-price-order status 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var response struct {
		Output map[string]any `json:"output"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if response.Output["customer_id"] != "input-customer" {
		t.Fatalf("expected service input to win, got %#v", response.Output)
	}
}

func TestReceiversReturnExpectedOrderPayloads(t *testing.T) {
	customerID := uuid.MustParse("99999999-9999-9999-9999-999999999999")
	created, err := createOrder(context.Background(), ordersv1.CreateOrder{CustomerId: customerID})
	if err != nil {
		t.Fatal(err)
	}
	if created.OrderId != localOrderID || created.CustomerId != customerID || created.Total != "100.00" {
		t.Fatalf("unexpected create order output: %+v", created)
	}

	approved, err := approveOrder(context.Background(), ordersv1.ApproveOrder{ApprovedBy: customerID})
	if err != nil {
		t.Fatal(err)
	}
	if approved.CustomerId != customerID || approved.OrderId != localOrderID {
		t.Fatalf("unexpected approve order output: %+v", approved)
	}
	if err := approveOrderV2(context.Background(), ordersv1.ApproveOrderV2{ApprovedBy: customerID, Approved: false, Comment: "no"}); err != nil {
		t.Fatal(err)
	}
}

func TestServiceHandlerErrorsAndPriceOrder(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/services/price-order", nil)
	rec := httptest.NewRecorder()
	handlePricingService(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected method not allowed, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/services/price-order", bytes.NewBufferString(`{`))
	rec = httptest.NewRecorder()
	handlePricingService(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected bad request, got %d", rec.Code)
	}

	raw, err := json.Marshal(serviceTaskRequest{Context: map[string]any{"customer_id": "customer-1"}})
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodPost, "/services/price-order", bytes.NewReader(raw))
	rec = httptest.NewRecorder()
	handlePricingService(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected price-order status 200, got %d: %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/services/missing", bytes.NewReader(raw))
	rec = httptest.NewRecorder()
	handlePricingService(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected not found, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/services/price-order", bytes.NewReader(raw))
	rec = httptest.NewRecorder()
	handleOrdersService(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected orders backend not found for price-order, got %d", rec.Code)
	}
}
