package typedmigration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QaraLabs/OrqFlow/examples/typed-migration/contracts"
	"github.com/QaraLabs/OrqFlow/packages/go/orqclient"
)

func TestGeneratedClientAndTypedAdapters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/workflows/OrderFulfillment/requests":
			if r.Method != http.MethodPost {
				t.Errorf("start method=%s", r.Method)
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if r.Header.Get("X-OrqFlow-Business-Key") != "order-1" || body["orderId"] != "A-1" {
				t.Errorf("start body=%+v", body)
			}
			_, _ = w.Write([]byte(`{"requestId":"req-1"}`))
		case "/api/v1/requests/req-1":
			_, _ = w.Write([]byte(`{"requestId":"req-1"}`))
		case "/api/v1/messages/dispatch-approved":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body["workflowId"] == WorkflowID {
				_, _ = w.Write([]byte(`{"messageId":"msg-1","status":"pending","expiresAt":"2026-10-02T00:00:00Z"}`))
			} else {
				_, _ = w.Write([]byte(`{"requestId":"req-1"}`))
			}
		default:
			t.Errorf("unexpected generated-client path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	ctx := context.Background()
	input := contracts.StartOrderInput{OrderID: "A-1"}
	client := NewWorkflowClient(orqclient.Config{BaseURL: server.URL})
	for name, call := range map[string]func() error{
		"client start":  func() error { _, err := client.Start(ctx, "order-1", input); return err },
		"package start": func() error { _, err := StartOrderFulfillment(ctx, server.URL, "order-1", input); return err },
		"get request":   func() error { _, err := client.GetRequest(ctx, "req-1"); return err },
		"send": func() error {
			_, err := client.SendDispatchApproved(ctx, "req-1", "", contracts.DispatchApproval{Approved: true})
			return err
		},
		"publish": func() error {
			_, err := client.PublishDispatchApproved(ctx, "msg-1", "req-1", "", contracts.DispatchApproval{Approved: true})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := call(); err != nil {
				t.Fatal(err)
			}
		})
	}

	handlerInput := contracts.OrderInput{OrderID: "A-2"}
	handlers := WorkerHandlers{
		ChargePayment: ChargePaymentHandlerFunc(func(context.Context, contracts.OrderInput) (contracts.PaymentOutput, error) {
			return contracts.PaymentOutput{PaymentCharged: true}, nil
		}),
		DispatchOrder: DispatchOrderHandlerFunc(func(context.Context, contracts.OrderInput) (contracts.DispatchOutput, error) {
			return contracts.DispatchOutput{Dispatched: true}, nil
		}),
		NotifyCancellation: NotifyCancellationHandlerFunc(func(context.Context, contracts.OrderInput) (contracts.CancellationOutput, error) {
			return contracts.CancellationOutput{CancellationNotified: true}, nil
		}),
		ReserveStock: ReserveStockHandlerFunc(func(context.Context, contracts.OrderInput) (contracts.InventoryOutput, error) {
			return contracts.InventoryOutput{InventoryReserved: true}, nil
		}),
		ValidateOrder: ValidateOrderHandlerFunc(func(context.Context, contracts.OrderInput) (contracts.ValidationOutput, error) {
			return contracts.ValidationOutput{Validated: true}, nil
		}),
	}
	payment, err := handlers.ChargePayment.Run(ctx, handlerInput)
	if err != nil {
		t.Fatal(err)
	}
	dispatch, err := handlers.DispatchOrder.Run(ctx, handlerInput)
	if err != nil {
		t.Fatal(err)
	}
	cancellation, err := handlers.NotifyCancellation.Run(ctx, handlerInput)
	if err != nil {
		t.Fatal(err)
	}
	inventory, err := handlers.ReserveStock.Run(ctx, handlerInput)
	if err != nil {
		t.Fatal(err)
	}
	validation, err := handlers.ValidateOrder.Run(ctx, handlerInput)
	if err != nil {
		t.Fatal(err)
	}
	results := []bool{payment.PaymentCharged, dispatch.Dispatched, cancellation.CancellationNotified, inventory.InventoryReserved, validation.Validated}
	for _, result := range results {
		if !result {
			t.Fatal("typed handler adapter returned a zero result")
		}
	}
	worker := orqclient.New(orqclient.Config{BaseURL: server.URL})
	if err := handlers.Register(worker); err != nil {
		t.Fatal(err)
	}
}

func TestGeneratedRegistrationValidatesHandlers(t *testing.T) {
	worker := orqclient.New(orqclient.Config{BaseURL: "http://localhost"})
	if err := (WorkerHandlers{}).Register(nil); err == nil {
		t.Fatal("nil worker accepted")
	}
	base := WorkerHandlers{}
	fields := []struct {
		name string
		set  func(*WorkerHandlers)
	}{
		{"charge payment", func(h *WorkerHandlers) {
			h.ChargePayment = ChargePaymentHandlerFunc(func(context.Context, contracts.OrderInput) (contracts.PaymentOutput, error) {
				return contracts.PaymentOutput{}, nil
			})
		}},
		{"dispatch", func(h *WorkerHandlers) {
			h.DispatchOrder = DispatchOrderHandlerFunc(func(context.Context, contracts.OrderInput) (contracts.DispatchOutput, error) {
				return contracts.DispatchOutput{}, nil
			})
		}},
		{"cancellation", func(h *WorkerHandlers) {
			h.NotifyCancellation = NotifyCancellationHandlerFunc(func(context.Context, contracts.OrderInput) (contracts.CancellationOutput, error) {
				return contracts.CancellationOutput{}, nil
			})
		}},
		{"inventory", func(h *WorkerHandlers) {
			h.ReserveStock = ReserveStockHandlerFunc(func(context.Context, contracts.OrderInput) (contracts.InventoryOutput, error) {
				return contracts.InventoryOutput{}, nil
			})
		}},
		{"validation", func(h *WorkerHandlers) {
			h.ValidateOrder = ValidateOrderHandlerFunc(func(context.Context, contracts.OrderInput) (contracts.ValidationOutput, error) {
				return contracts.ValidationOutput{}, nil
			})
		}},
	}
	for _, field := range fields {
		if err := base.Register(worker); err == nil {
			t.Fatalf("missing %s handler accepted", field.name)
		}
		field.set(&base)
	}
	if err := base.Register(worker); err != nil {
		t.Fatalf("complete handlers rejected: %v", err)
	}
}
