package orqgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

func TestGenerateGo(t *testing.T) {
	doc, err := orqcontract.ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo;demov1";

type UUID = uuid;

entity Order {
  id: UUID = 1;
}

command CreateOrder {
  order_id: UUID = 1;
}

event OrderCreated {
  order_id: UUID = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
  returns OrderCreated;
}

task ReviewOrder {
  input CreateOrder;
}

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;

  error OrderNotFound;
}
`))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := GenerateGo(doc, Options{OutDir: dir}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "demov1", "contract.gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	for _, want := range []string{"type Order struct", "var ErrValidateOrderOrderNotFound", "type CreateOrderReceiver interface", "type ReviewOrderTaskCompletion struct", "func (c *Client) CompleteReviewOrderTask", "func (s *Server) RegisterReviewOrderTaskCompleter", "case \"tasks/review-order/complete\"", "func (s *Server) RegisterGRPC", "func NewGateway"} {
		t.Run(want, func(t *testing.T) {
			if !strings.Contains(source, want) {
				t.Fatalf("generated source missing %q:\n%s", want, source)
			}
		})
	}
	for _, path := range []string{"contract.proto", "contract.gateway.yaml", "contract.pb.go", "contract_grpc.pb.go", "contract.pb.gw.go", "contract.swagger.json"} {
		t.Run(path, func(t *testing.T) {
			if _, err := os.Stat(filepath.Join(dir, "demov1", "rpc", path)); err != nil {
				t.Fatalf("generated RPC artifact %s: %v", path, err)
			}
		})
	}
	proto, err := os.ReadFile(filepath.Join(dir, "demov1", "rpc", "contract.proto"))
	if err != nil {
		t.Fatal(err)
	}
	protoSource := string(proto)
	for _, want := range []string{"import \"google/protobuf/struct.proto\"", "message ReviewOrderTaskCompletion", "service OrdersReceiverService", "service OrdersTaskService", "rpc CreateOrder(.demo.orders.v1.CreateOrder) returns (.demo.orders.v1.OrderCreated)", "rpc CompleteReviewOrderTask(.demo.orders.v1.ReviewOrderTaskCompletion) returns (google.protobuf.Empty)", "google.protobuf.Value output = 3 [json_name = \"output\"]", "string order_id = 1"} {
		if !strings.Contains(protoSource, want) {
			t.Fatalf("generated proto missing %q:\n%s", want, protoSource)
		}
	}
}

func TestGenerateGoRequiresGoPackageOption(t *testing.T) {
	doc, err := orqcontract.ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := GenerateGo(doc, Options{OutDir: t.TempDir()}); err == nil || !strings.Contains(err.Error(), "option go_package") {
		t.Fatalf("expected go_package option error, got %v", err)
	}
}

func TestGenerateGoDeprecatedReceiverWithoutReturns(t *testing.T) {
	doc, err := orqcontract.ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo;demov1";

command ApproveOrder {
  order_id: string = 1;
}

receiver ApproveOrderReceiver {
  @deprecated(reason="Use ApproveOrderReceiverV2")
  accepts ApproveOrder;
}
`))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := GenerateGo(doc, Options{OutDir: dir}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "demov1", "contract.gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	for _, want := range []string{"// Deprecated: Use ApproveOrderReceiverV2", "HandleApproveOrder(ctx context.Context, input ApproveOrder) error", "func (c *Client) ApproveOrder(ctx context.Context, input ApproveOrder) error", "w.WriteHeader(http.StatusNoContent)"} {
		if !strings.Contains(source, want) {
			t.Fatalf("generated source missing %q:\n%s", want, source)
		}
	}
}

func TestGenerateGoForOrdersMiniWorkflow(t *testing.T) {
	doc, _, err := orqcontract.ResolveFile(filepath.Join(repoRoot(t), "examples", "orders-mini", "workflow.orq"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := GenerateGo(doc, Options{OutDir: dir}); err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(filepath.Join(dir, "ordersv1", "contract.gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	generated := string(source)
	for _, want := range []string{
		"type OrderStatus int32",
		"OrderStatusPending",
		"Items      []CreateOrderItem",
		"var ErrValidateOrderCustomerNotFound",
		"type CreateOrderFlow struct",
		"var ErrStepsValidateOrderV2CustomerNotFound",
		"HandleApproveOrderReceiverV2(ctx context.Context, input ApproveOrderV2) error",
		"type ReviewOrderTaskCompletion struct",
		"func (c *Client) CompleteReviewOrderTask",
	} {
		if !strings.Contains(generated, want) {
			t.Fatalf("generated orders mini source missing %q", want)
		}
	}
	proto, err := os.ReadFile(filepath.Join(dir, "ordersv1", "rpc", "contract.proto"))
	if err != nil {
		t.Fatal(err)
	}
	protoSource := string(proto)
	for _, want := range []string{
		"enum OrderStatus",
		"repeated CreateOrderItem items = 2",
		"rpc ApproveOrderReceiverV2(.commerce.orders.v1.ApproveOrderV2) returns (google.protobuf.Empty)",
		"rpc CompleteReviewOrderTask(.commerce.orders.v1.ReviewOrderTaskCompletion) returns (google.protobuf.Empty)",
	} {
		if !strings.Contains(protoSource, want) {
			t.Fatalf("generated orders mini proto missing %q", want)
		}
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		next := filepath.Dir(dir)
		if next == dir {
			t.Fatal("could not find repo root")
		}
		dir = next
	}
}
