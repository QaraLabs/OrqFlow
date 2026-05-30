package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/examples/orders-mini/gen/ordersv1"
	rpc "github.com/QaraLabs/OrqFlow/examples/orders-mini/gen/ordersv1/rpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	reflectionv1alpha "google.golang.org/grpc/reflection/grpc_reflection_v1alpha"
)

func TestGeneratedTransportServesGRPCGatewaySwaggerAndReflection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	server := ordersv1.NewServer()
	server.RegisterCreateOrderReceiverFunc(createOrder)
	server.RegisterApproveOrderReceiverFunc(approveOrder)
	server.RegisterApproveOrderReceiverV2Func(approveOrderV2)
	var completed ordersv1.ReviewOrderTaskCompletion
	server.RegisterReviewOrderTaskCompleterFunc(func(_ context.Context, input ordersv1.ReviewOrderTaskCompletion) error {
		completed = input
		return nil
	})

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	grpcServer := server.NewGRPCServer()
	go func() {
		_ = grpcServer.Serve(listener)
	}()
	t.Cleanup(func() {
		grpcServer.Stop()
	})

	conn, err := grpc.DialContext(ctx, listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = conn.Close()
	})

	client := rpc.NewOrdersReceiverServiceClient(conn)
	created, err := client.CreateOrder(ctx, &rpc.CreateOrder{
		CustomerId: "44444444-4444-4444-4444-444444444444",
		Items: []*rpc.CreateOrderItem{{
			ProductId: "55555555-5555-5555-5555-555555555555",
			Quantity:  1,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.GetOrderId() != localOrderID.String() || created.GetCustomerId() != "44444444-4444-4444-4444-444444444444" {
		t.Fatalf("unexpected gRPC response: %+v", created)
	}

	gateway, err := ordersv1.NewGateway(ctx, listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(gateway)
	t.Cleanup(httpServer.Close)

	response, err := http.Post(httpServer.URL+"/receivers/create-order-receiver", "application/json", strings.NewReader(`{"customer_id":"66666666-6666-6666-6666-666666666666","items":[{"product_id":"77777777-7777-7777-7777-777777777777","quantity":2}]}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("unexpected gateway create status: %s", response.Status)
	}
	var gatewayCreated map[string]any
	if err := json.NewDecoder(response.Body).Decode(&gatewayCreated); err != nil {
		t.Fatal(err)
	}
	if gatewayCreated["order_id"] != localOrderID.String() || gatewayCreated["customer_id"] != "66666666-6666-6666-6666-666666666666" {
		t.Fatalf("unexpected gateway response: %+v", gatewayCreated)
	}

	response, err = http.Post(httpServer.URL+"/receivers/approve-order-receiver-v2", "application/json", strings.NewReader(`{"approved_by":"88888888-8888-8888-8888-888888888888","approved":true,"comment":"ok"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("unexpected gateway approve status: %s", response.Status)
	}

	response, err = http.Post(httpServer.URL+"/tasks/review-order/complete", "application/json", strings.NewReader(`{"requestId":"req-1","taskId":"task-1","output":{"approved":true,"comment":"ok"}}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("unexpected gateway task completion status: %s", response.Status)
	}
	output, ok := completed.Output.(map[string]any)
	if completed.RequestID != "req-1" || completed.TaskID != "task-1" || !ok || output["approved"] != true || output["comment"] != "ok" {
		t.Fatalf("unexpected task completion: %+v", completed)
	}

	response, err = http.Get(httpServer.URL + "/swagger.json")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var swagger map[string]any
	if err := json.NewDecoder(response.Body).Decode(&swagger); err != nil {
		t.Fatal(err)
	}
	paths, _ := swagger["paths"].(map[string]any)
	if _, ok := paths["/receivers/create-order-receiver"]; !ok {
		t.Fatalf("swagger missing receiver path: %+v", paths)
	}
	if _, ok := paths["/tasks/review-order/complete"]; !ok {
		t.Fatalf("swagger missing task completion path: %+v", paths)
	}

	reflectionClient := reflectionv1alpha.NewServerReflectionClient(conn)
	stream, err := reflectionClient.ServerReflectionInfo(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&reflectionv1alpha.ServerReflectionRequest{
		MessageRequest: &reflectionv1alpha.ServerReflectionRequest_ListServices{
			ListServices: "",
		},
	}); err != nil {
		t.Fatal(err)
	}
	reflectionResponse, err := stream.Recv()
	if err != nil {
		t.Fatal(err)
	}
	services := reflectionResponse.GetListServicesResponse().GetService()
	found := map[string]bool{}
	for _, service := range services {
		found[service.GetName()] = true
	}
	for _, want := range []string{"commerce.orders.v1.OrdersReceiverService", "commerce.orders.v1.OrdersTaskService"} {
		if !found[want] {
			t.Fatalf("reflection did not list %s: %+v", want, services)
		}
	}
}
