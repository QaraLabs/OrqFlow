package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/QaraLabs/OrqFlow/examples/typed-migration/contracts"
	"github.com/QaraLabs/OrqFlow/examples/typed-migration/gen/typedmigration"
	"github.com/QaraLabs/OrqFlow/packages/go/orqclient"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	baseURL := os.Getenv("ORQFLOW_URL")
	if baseURL == "" {
		baseURL = "http://127.0.0.1:17400"
	}
	worker := orqclient.New(orqclient.Config{BaseURL: baseURL, WorkerID: "typed-order-example", Token: os.Getenv("ORQFLOW_WORKER_TOKEN"), Concurrency: 4})
	if err := handlers().Register(worker); err != nil {
		log.Fatal(err)
	}
	if err := worker.Run(ctx); err != nil {
		log.Fatal(err)
	}
}

func handlers() typedmigration.WorkerHandlers {
	return typedmigration.WorkerHandlers{
		ValidateOrder: typedmigration.ValidateOrderHandlerFunc(validateOrder),
		ReserveStock: typedmigration.ReserveStockHandlerFunc(func(context.Context, contracts.OrderInput) (contracts.InventoryOutput, error) {
			return contracts.InventoryOutput{InventoryReserved: true}, nil
		}),
		ChargePayment: typedmigration.ChargePaymentHandlerFunc(chargePayment),
		DispatchOrder: typedmigration.DispatchOrderHandlerFunc(func(context.Context, contracts.OrderInput) (contracts.DispatchOutput, error) {
			return contracts.DispatchOutput{Dispatched: true}, nil
		}),
		NotifyCancellation: typedmigration.NotifyCancellationHandlerFunc(func(context.Context, contracts.OrderInput) (contracts.CancellationOutput, error) {
			return contracts.CancellationOutput{CancellationNotified: true}, nil
		}),
	}
}

func validateOrder(_ context.Context, input contracts.OrderInput) (contracts.ValidationOutput, error) {
	if input.SimulateIncident {
		return contracts.ValidationOutput{}, errors.New("demonstration: order validation unavailable")
	}
	if input.Amount <= 0 {
		return contracts.ValidationOutput{}, errors.New("amount must be positive")
	}
	return contracts.ValidationOutput{Validated: true}, nil
}

func chargePayment(_ context.Context, input contracts.OrderInput) (contracts.PaymentOutput, error) {
	if input.PaymentMode == "decline" {
		return contracts.PaymentOutput{}, &orqclient.BusinessError{Code: "PAYMENT_DECLINED", Message: "Payment declined"}
	}
	return contracts.PaymentOutput{PaymentCharged: true}, nil
}
