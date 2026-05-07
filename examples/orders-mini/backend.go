package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/QaraLabs/OrqFlow/examples/orders-mini/gen/ordersv1"
)

func main() {
	addr := os.Getenv("ORDERS_BACKEND_ADDR")
	if addr == "" {
		addr = ":18080"
	}

	server := ordersv1.NewServer()
	server.RegisterCreateOrderReceiverFunc(createOrder)
	server.RegisterApproveOrderReceiverFunc(approveOrder)
	server.RegisterApproveOrderReceiverV2Func(approveOrderV2)

	log.Printf("orders mini backend listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, server))
}

func createOrder(_ context.Context, input ordersv1.CreateOrder) (ordersv1.OrderCreated, error) {
	return ordersv1.OrderCreated{
		OrderId:    ordersv1.UUID("ord_local_001"),
		CustomerId: input.CustomerId,
		Total:      ordersv1.Money("100.00"),
	}, nil
}

func approveOrder(_ context.Context, input ordersv1.ApproveOrder) (ordersv1.OrderCreated, error) {
	return ordersv1.OrderCreated{
		OrderId:    ordersv1.UUID("ord_local_001"),
		CustomerId: ordersv1.UUID(input.ApprovedBy),
		Total:      ordersv1.Money("100.00"),
	}, nil
}

func approveOrderV2(_ context.Context, input ordersv1.ApproveOrderV2) error {
	if !input.Approved {
		log.Printf("order rejected by %s: %s", input.ApprovedBy, input.Comment)
		return nil
	}
	log.Printf("order approved by %s", input.ApprovedBy)
	return nil
}
