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
option sdk = "go";

type UUID = string;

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

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;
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
	for _, want := range []string{"type Order struct", "type CreateOrderReceiver interface", "func (c *Client) CreateOrder", "func (s *Server) RegisterCreateOrderReceiver", "func (s *Server) RegisterGRPC", "func NewGateway"} {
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
	for _, want := range []string{"service OrdersReceiverService", "rpc CreateOrder(.demo.orders.v1.CreateOrder) returns (.demo.orders.v1.OrderCreated)", "string order_id = 1"} {
		if !strings.Contains(protoSource, want) {
			t.Fatalf("generated proto missing %q:\n%s", want, protoSource)
		}
	}
}

func TestGenerateGoRequiresGoSDKOption(t *testing.T) {
	doc, err := orqcontract.ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo;demov1";
option sdk = "java";
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := GenerateGo(doc, Options{OutDir: t.TempDir()}); err == nil || !strings.Contains(err.Error(), `option sdk = "go"`) {
		t.Fatalf("expected Go SDK option error, got %v", err)
	}
}

func TestGenerateGoDeprecatedReceiverWithoutReturns(t *testing.T) {
	doc, err := orqcontract.ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo;demov1";
option sdk = "go";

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
