package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/QaraLabs/OrqFlow/examples/orders-mini/gen/ordersv1"
	"github.com/google/uuid"
)

var localOrderID = uuid.MustParse("33333333-3333-3333-3333-333333333333")

func main() {
	const fn = "examples.orders-mini.main"

	addr := os.Getenv("ORDERS_BACKEND_ADDR")
	if addr == "" {
		addr = ":18080"
	}

	server := ordersv1.NewServer()
	server.RegisterCreateOrderReceiverFunc(createOrder)
	server.RegisterApproveOrderReceiverFunc(approveOrder)
	server.RegisterApproveOrderReceiverV2Func(approveOrderV2)

	mux := http.NewServeMux()
	mux.Handle("/", server)
	mux.HandleFunc("/services/", handleService)

	log.Printf("%s: orders mini backend listening on %s", fn, addr)
	log.Fatalf("%s: %v", fn, http.ListenAndServe(addr, mux))
}

func createOrder(_ context.Context, input ordersv1.CreateOrder) (ordersv1.OrderCreated, error) {
	return ordersv1.OrderCreated{
		OrderId:    localOrderID,
		CustomerId: input.CustomerId,
		Total:      ordersv1.Money("100.00"),
	}, nil
}

func approveOrder(_ context.Context, input ordersv1.ApproveOrder) (ordersv1.OrderCreated, error) {
	return ordersv1.OrderCreated{
		OrderId:    localOrderID,
		CustomerId: input.ApprovedBy,
		Total:      ordersv1.Money("100.00"),
	}, nil
}

func approveOrderV2(_ context.Context, input ordersv1.ApproveOrderV2) error {
	const fn = "examples.orders-mini.approveOrderV2"

	if !input.Approved {
		log.Printf("%s: order rejected by %s: %s", fn, input.ApprovedBy, input.Comment)
		return nil
	}
	log.Printf("%s: order approved by %s", fn, input.ApprovedBy)
	return nil
}

type serviceTaskRequest struct {
	RequestID   string         `json:"requestId"`
	ExecutionID string         `json:"executionId"`
	BlockID     string         `json:"blockId"`
	Topic       string         `json:"topic"`
	Input       map[string]any `json:"input"`
	Context     map[string]any `json:"context"`
}

func handleService(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var input serviceTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	topic := strings.TrimPrefix(r.URL.Path, "/services/")
	var output map[string]any
	switch topic {
	case "validate-order", "validate-order-v2":
		output = createOrderOutput(input.Context)
	case "price-order":
		output = map[string]any{
			"id":          localOrderID.String(),
			"customer_id": input.Context["customer_id"],
			"status":      "pending",
			"total":       "100.00",
		}
	default:
		http.Error(w, "unknown service topic", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"output": output})
}

func createOrderOutput(context map[string]any) map[string]any {
	return map[string]any{
		"customer_id": context["customer_id"],
		"items":       context["items"],
	}
}
