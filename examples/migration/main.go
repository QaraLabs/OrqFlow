// The migration example runs generated workers for the imported order process.
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/QaraLabs/OrqFlow/examples/migration/gen/order"
	"github.com/QaraLabs/OrqFlow/packages/go/orqclient"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	baseURL := os.Getenv("ORQFLOW_URL")
	if baseURL == "" {
		baseURL = "http://127.0.0.1:17400"
	}
	worker := orqclient.New(orqclient.Config{
		BaseURL: baseURL, WorkerID: "order-example", Token: os.Getenv("ORQFLOW_WORKER_TOKEN"), Concurrency: 4,
	})
	if err := handlers().Register(worker); err != nil {
		log.Fatal(err)
	}
	log.Printf("Order workers ready: %s (%s)", order.WorkflowID, order.SemanticGraphHash)
	if err := worker.Run(ctx); err != nil {
		log.Fatal(err)
	}
}

func handlers() order.WorkerHandlers {
	return order.WorkerHandlers{
		ValidateOrder: order.ValidateOrderHandlerFunc(validateOrder),
		ReserveStock: order.ReserveStockHandlerFunc(func(_ context.Context, _ map[string]any) (map[string]any, error) {
			return map[string]any{"inventoryReserved": true}, nil
		}),
		ChargePayment: order.ChargePaymentHandlerFunc(chargePayment),
		DispatchOrder: order.DispatchOrderHandlerFunc(func(_ context.Context, _ map[string]any) (map[string]any, error) {
			return map[string]any{"dispatched": true}, nil
		}),
		NotifyCancellation: order.NotifyCancellationHandlerFunc(func(_ context.Context, _ map[string]any) (map[string]any, error) {
			return map[string]any{"cancellationNotified": true}, nil
		}),
	}
}

func validateOrder(_ context.Context, input map[string]any) (map[string]any, error) {
	if fail, _ := input["simulateIncident"].(bool); fail {
		return nil, errors.New("demonstration: order validation unavailable")
	}
	if _, ok := input["amount"].(float64); !ok {
		return nil, errors.New("amount must be a JSON number")
	}
	return map[string]any{"validated": true}, nil
}

func chargePayment(_ context.Context, input map[string]any) (map[string]any, error) {
	if input["paymentMode"] == "decline" {
		return nil, orqclient.BusinessError{Code: "PAYMENT_DECLINED", Message: "Payment declined"}
	}
	return map[string]any{"paymentCharged": true}, nil
}
