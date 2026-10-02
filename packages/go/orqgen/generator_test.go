package orqgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

func TestGenerateGoTypesAndWorkerAdapter(t *testing.T) {
	doc, err := orqcontract.ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo;demov1";

type Order {
  id: string = 1;
}
command ValidateOrder {
  order_id: string = 1;
}
cube ValidateOrder {
  input ValidateOrder;
  output Order;
  error Invalid;
}
receiver ValidateOrderReceiver {
  accepts ValidateOrder;
}
receiver ApproveOrderReceiver {
  accepts ValidateOrder;
}
flow ValidationFlow {
  start ValidateOrderReceiver -> approval;
  wait approval ApproveOrderReceiver timeout 24h -> done;
  end ok done;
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
	compileGeneratedPackage(t, dir, "demov1")
	source := string(raw)
	for _, want := range []string{
		"type Order struct",
		"type ValidateOrderCube interface",
		"type ValidateOrderCubeFunc",
		"func RegisterValidateOrderWorker(worker *orqclient.Worker",
		"worker.Handle(\"validate-order\", orqclient.Adapt(handler.Run))",
		"type WorkerHandlers struct",
		"func (handlers WorkerHandlers) Register(worker *orqclient.Worker) error",
		"func NewValidationFlowClient(config orqclient.Config) *ValidationFlowClient",
		"func (c *ValidationFlowClient) Start(ctx context.Context, businessKey string, input ValidateOrder)",
		"func (c *ValidationFlowClient) SendApproveOrderReceiver(ctx context.Context, requestID, businessKey string, input ValidateOrder)",
		"func (c *ValidationFlowClient) GetRequest(ctx context.Context, requestID string)",
		"var ErrValidateOrderInvalid",
		"func StartValidationFlow(ctx context.Context, baseURL, businessKey string, input ValidateOrder) (orqclient.Request, error)",
		`orqclient.StartRequest(ctx, baseURL, "ValidationFlow", businessKey, input)`,
		"func SendApproveOrderReceiver(ctx context.Context, baseURL, requestID, businessKey string, input ValidateOrder) (orqclient.Request, error)",
		`orqclient.SendMessage(ctx, baseURL, "approve-order-receiver", requestID, businessKey, input)`,
	} {
		if !strings.Contains(source, want) {
			t.Fatalf("generated source missing %q:\n%s", want, source)
		}
	}
	for _, forbidden := range []string{"grpc", "protobuf", "gateway", "Swagger", "type Client", "type Server", "contract.proto"} {
		if strings.Contains(strings.ToLower(source), strings.ToLower(forbidden)) {
			t.Fatalf("generated source contains removed transport %q:\n%s", forbidden, source)
		}
	}
	entries, err := os.ReadDir(filepath.Join(dir, "demov1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "contract.gen.go" {
		t.Fatalf("unexpected generated artifacts: %+v", entries)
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
