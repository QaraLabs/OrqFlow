package main

import (
	"context"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/packages/go/orqclient"
	"github.com/QaraLabs/OrqFlow/packages/go/orqtest"
)

func TestMigrationOrderWorkerConsumerAgainstHTTPFixture(t *testing.T) {
	fixture := orqtest.New()
	defer fixture.Close()
	jobs := []orqtest.Job{
		{IdempotencyKey: "validate-ok", Topic: "validate-order", Input: map[string]any{"amount": 42.5}},
		{IdempotencyKey: "reserve-ok", Topic: "reserve-stock"},
		{IdempotencyKey: "charge-ok", Topic: "charge-payment", Input: map[string]any{"paymentMode": "card"}},
		{IdempotencyKey: "dispatch-ok", Topic: "dispatch-order"},
		{IdempotencyKey: "notify-ok", Topic: "notify-cancellation"},
		{IdempotencyKey: "charge-decline", Topic: "charge-payment", Input: map[string]any{"paymentMode": "decline"}},
		{IdempotencyKey: "validate-incident", Topic: "validate-order", Input: map[string]any{"amount": 42.5, "simulateIncident": true}},
	}
	for _, job := range jobs {
		if err := fixture.Enqueue(job); err != nil {
			t.Fatal(err)
		}
	}

	worker := orqclient.New(orqclient.Config{BaseURL: fixture.URL(), WorkerID: "migration-example", Concurrency: 5, LeaseDuration: time.Second})
	if err := handlers().Register(worker); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx) }()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		allFinished := true
		for _, expected := range jobs {
			job, ok := fixture.Get(expected.IdempotencyKey)
			if !ok || job.Status != "completed" && job.Status != "failed" {
				allFinished = false
				break
			}
		}
		if allFinished {
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(time.Second):
				t.Fatal("migration worker did not stop after completing its jobs")
			}
			assertMigrationConsumerResult(t, fixture, "validate-ok", "completed", "", "validated")
			assertMigrationConsumerResult(t, fixture, "reserve-ok", "completed", "", "inventoryReserved")
			assertMigrationConsumerResult(t, fixture, "charge-ok", "completed", "", "paymentCharged")
			assertMigrationConsumerResult(t, fixture, "dispatch-ok", "completed", "", "dispatched")
			assertMigrationConsumerResult(t, fixture, "notify-ok", "completed", "", "cancellationNotified")
			assertMigrationConsumerResult(t, fixture, "charge-decline", "failed", "PAYMENT_DECLINED", "")
			assertMigrationConsumerResult(t, fixture, "validate-incident", "failed", "", "")
			incident, _ := fixture.Get("validate-incident")
			if incident.Error != "demonstration: order validation unavailable" {
				t.Fatalf("technical failure = %q", incident.Error)
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("migration worker did not stop after cancellation")
	}
	t.Fatal("migration worker did not settle all order jobs")
}

func assertMigrationConsumerResult(t *testing.T, fixture *orqtest.Fixture, key, status, errorCode, responseField string) {
	t.Helper()
	job, ok := fixture.Get(key)
	if !ok {
		t.Fatalf("missing fixture job %q", key)
	}
	if job.Status != status || job.ErrorCode != errorCode {
		t.Fatalf("job %q status/errorCode = %q/%q, want %q/%q (error=%q)", key, job.Status, job.ErrorCode, status, errorCode, job.Error)
	}
	if responseField != "" && job.Response[responseField] != true {
		t.Fatalf("job %q response = %+v, missing %s=true", key, job.Response, responseField)
	}
}
