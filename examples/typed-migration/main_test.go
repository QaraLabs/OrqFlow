package main

import (
	"context"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/examples/typed-migration/contracts"
	"github.com/QaraLabs/OrqFlow/packages/go/orqclient"
	"github.com/QaraLabs/OrqFlow/packages/go/orqtest"
)

func TestTypedWorkerConsumerAgainstHTTPFixture(t *testing.T) {
	fixture := orqtest.New()
	defer fixture.Close()
	if err := fixture.Enqueue(orqtest.Job{IdempotencyKey: "typed-1", Topic: "validate-order", Input: map[string]any{"orderId": "A-1", "amount": 24.5}}); err != nil {
		t.Fatal(err)
	}
	worker := orqclient.New(orqclient.Config{BaseURL: fixture.URL(), WorkerID: "typed-example", LeaseDuration: time.Second})
	if err := handlers().Register(worker); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx) }()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		job, _ := fixture.Get("typed-1")
		if job.Status == "completed" {
			cancel()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if job.Response["validated"] != true {
				t.Fatalf("typed response=%+v", job.Response)
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
	t.Fatal("typed worker did not complete the fixture job")
}

func TestTypedHandlersRejectBusinessConditions(t *testing.T) {
	if _, err := validateOrder(context.Background(), contracts.OrderInput{Amount: 0}); err == nil {
		t.Fatal("zero amount accepted")
	}
	if _, err := validateOrder(context.Background(), contracts.OrderInput{Amount: 10, SimulateIncident: true}); err == nil {
		t.Fatal("simulated incident accepted")
	}
	_, err := chargePayment(context.Background(), contracts.OrderInput{PaymentMode: "decline"})
	if err == nil {
		t.Fatal("declined payment accepted")
	}
}
