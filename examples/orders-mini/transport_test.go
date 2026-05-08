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
		CustomerId: "cust_001",
		Items: []*rpc.CreateOrderItem{{
			ProductId: "prod_001",
			Quantity:  1,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.GetOrderId() != "ord_local_001" || created.GetCustomerId() != "cust_001" {
		t.Fatalf("unexpected gRPC response: %+v", created)
	}

	gateway, err := ordersv1.NewGateway(ctx, listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(gateway)
	t.Cleanup(httpServer.Close)

	response, err := http.Post(httpServer.URL+"/receivers/create-order-receiver", "application/json", strings.NewReader(`{"customer_id":"cust_002","items":[{"product_id":"prod_002","quantity":2}]}`))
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
	if gatewayCreated["order_id"] != "ord_local_001" || gatewayCreated["customer_id"] != "cust_002" {
		t.Fatalf("unexpected gateway response: %+v", gatewayCreated)
	}

	response, err = http.Post(httpServer.URL+"/receivers/approve-order-receiver-v2", "application/json", strings.NewReader(`{"approved_by":"operator_001","approved":true,"comment":"ok"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("unexpected gateway approve status: %s", response.Status)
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
	for _, service := range services {
		if service.GetName() == "commerce.orders.v1.OrdersReceiverService" {
			return
		}
	}
	t.Fatalf("reflection did not list receiver service: %+v", services)
}
