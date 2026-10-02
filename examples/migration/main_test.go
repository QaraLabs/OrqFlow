package main

import (
	"context"
	"errors"
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqclient"
)

func TestOrderHandlers(t *testing.T) {
	ctx := context.Background()
	if result, err := validateOrder(ctx, map[string]any{"amount": 125.0}); err != nil || result["validated"] != true {
		t.Fatalf("validation: %v %v", result, err)
	}
	if _, err := validateOrder(ctx, map[string]any{"amount": "bad"}); err == nil {
		t.Fatal("accepted invalid amount")
	}
	if _, err := validateOrder(ctx, map[string]any{"amount": 125.0, "simulateIncident": true}); err == nil {
		t.Fatal("missing demonstration incident")
	}
	if result, err := chargePayment(ctx, nil); err != nil || result["paymentCharged"] != true {
		t.Fatalf("charge: %v %v", result, err)
	}
	_, err := chargePayment(ctx, map[string]any{"paymentMode": "decline"})
	var businessError orqclient.BusinessError
	if !errors.As(err, &businessError) || businessError.Code != "PAYMENT_DECLINED" {
		t.Fatalf("wrong business error: %v", err)
	}
	h := handlers()
	for name, handler := range map[string]func(context.Context, map[string]any) (map[string]any, error){"reserve": h.ReserveStock.Run, "dispatch": h.DispatchOrder.Run, "cancel": h.NotifyCancellation.Run} {
		if output, err := handler(ctx, nil); err != nil || len(output) != 1 {
			t.Fatalf("%s: %v %v", name, output, err)
		}
	}
}
