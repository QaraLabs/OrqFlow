package workflow

import (
	"slices"
	"testing"
)

func TestValidateDefinitionRejectsCycles(t *testing.T) {
	issues := ValidateDefinition(WorkflowDefinition{
		Name: "demo",
		Blocks: []BlockSpec{
			{ID: "start", Kind: "start", Outgoing: []FlowEdgeSpec{edge("start", "service")}},
			{ID: "service", Kind: "service", Topic: "t", Outgoing: []FlowEdgeSpec{edge("service", "start")}},
			{ID: "finish", Kind: "finish"},
		},
	})
	if !slices.ContainsFunc(issues, func(issue ValidationIssue) bool {
		return issue.Type == "cycle_detected"
	}) {
		t.Fatalf("expected cycle_detected issue, got %+v", issues)
	}
}

func TestValidateDefinitionAcceptsLinearWorkflow(t *testing.T) {
	issues := ValidateDefinition(WorkflowDefinition{
		Name: "demo",
		Blocks: []BlockSpec{
			{ID: "start", Kind: "start", Outgoing: []FlowEdgeSpec{edge("start", "service")}},
			{ID: "service", Kind: "service", Topic: "t", Outgoing: []FlowEdgeSpec{edge("service", "finish")}},
			{ID: "finish", Kind: "finish"},
		},
	})
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func TestValidateDefinitionAcceptsKillTerminal(t *testing.T) {
	issues := ValidateDefinition(WorkflowDefinition{
		Name: "demo",
		Blocks: []BlockSpec{
			{ID: "start", Kind: "start", Outgoing: []FlowEdgeSpec{edge("start", "skip")}},
			{ID: "skip", Kind: "kill"},
		},
	})
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func TestValidateDefinitionRejectsInvalidColor(t *testing.T) {
	issues := ValidateDefinition(WorkflowDefinition{
		Name: "demo",
		Blocks: []BlockSpec{
			{ID: "start", Kind: "start", Color: "red", Outgoing: []FlowEdgeSpec{edge("start", "finish")}},
			{ID: "finish", Kind: "finish"},
		},
	})
	if !slices.ContainsFunc(issues, func(issue ValidationIssue) bool {
		return issue.Type == "invalid_color"
	}) {
		t.Fatalf("expected invalid_color issue, got %+v", issues)
	}
}

func TestLoadDefinitionFromContractBuildsRuntimeFlow(t *testing.T) {
	definition, _, err := LoadDefinitionBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo/ordersv1;ordersv1";

type UUID = uuid;

command CreateOrder {
  customer_id: UUID = 1;
}

event OrderCreated {
  order_id: UUID = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
  returns OrderCreated;
}

receiver ApproveOrderReceiver {
  accepts CreateOrder;
  returns OrderCreated;
}

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;

  error CustomerNotFound;
  on_error CustomerNotFound -> approval;
}

flow CreateOrderFlow {
  receive CreateOrderReceiver;
  step validate = ValidateOrder -> approval note "Needs approval";
  receive approval = ApproveOrderReceiver;
  returns validate.output;
}
`), "workflow.orq")
	if err != nil {
		t.Fatal(err)
	}
	if definition.Name != "CreateOrderFlow" {
		t.Fatalf("unexpected workflow name %q", definition.Name)
	}
	if len(definition.Blocks) != 4 {
		t.Fatalf("expected start/service/receive/finish blocks, got %+v", definition.Blocks)
	}
	if definition.Blocks[1].ID != "validate" || definition.Blocks[1].Topic != "validate-order" {
		t.Fatalf("unexpected service block %+v", definition.Blocks[1])
	}
	if got := definition.Blocks[1].Errors; len(got) != 1 || got[0].Name != "CustomerNotFound" {
		t.Fatalf("unexpected service errors %+v", got)
	}
	if got := definition.Blocks[1].ErrorRoutes; len(got) != 1 || got[0].Error != "CustomerNotFound" || got[0].Target != "approval" {
		t.Fatalf("unexpected service error routes %+v", got)
	}
	if definition.Blocks[2].ID != "approval" || definition.Blocks[2].Kind != "receive" || definition.Blocks[2].Topic != "approve-order-receiver" {
		t.Fatalf("unexpected receive block %+v", definition.Blocks[2])
	}
	if got := definition.Blocks[1].Outgoing[0]; got.To != "approval" || got.Annotation != "Needs approval" {
		t.Fatalf("unexpected explicit edge %+v", got)
	}
	if got := definition.Entry.Schema["type"]; got != "object" {
		t.Fatalf("unexpected entry schema type %v", got)
	}
	properties, _ := definition.Entry.Schema[SchemaKeyProperties].(map[string]any)
	customerID, _ := properties["customer_id"].(map[string]any)
	if customerID[SchemaKeyType] != string(SchemaTypeString) || customerID[SchemaKeyFormat] != SchemaFormatUUID {
		t.Fatalf("expected UUID field to generate string uuid schema, got %+v", customerID)
	}
}

func TestLoadDefinitionFromContractBuildsTaskKillAndColors(t *testing.T) {
	definition, _, err := LoadDefinitionBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo/ordersv1;ordersv1";

command CreateOrder {
  id: string = 1;
}

event OrderCreated {
  id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
  returns OrderCreated;
}

flow CreateOrderFlow {
  receive CreateOrderReceiver;
  task review_needed color amber;
  kill skip_notify color black;
  returns start.output;
}
`), "workflow.orq")
	if err != nil {
		t.Fatal(err)
	}
	if got := definition.Blocks[1]; got.ID != "review-needed" || got.Kind != "task" || got.Color != "amber" {
		t.Fatalf("unexpected task block %+v", got)
	}
	if got := definition.Blocks[2]; got.ID != "skip-notify" || got.Kind != "kill" || got.Color != "black" || len(got.Outgoing) != 0 {
		t.Fatalf("unexpected kill block %+v", got)
	}
}

func TestLoadDefinitionFromContractBuildsExclusiveGateway(t *testing.T) {
	definition, _, err := LoadDefinitionBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo/ordersv1;ordersv1";

command CreateOrder {
  total: float64 = 1;
}

event OrderCreated {
  id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
  returns OrderCreated;
}

flow CreateOrderFlow {
  receive CreateOrderReceiver;
  exclusive route_order color purple {
    when total > 1000 -> manual_review note "High value order";
    default -> auto_approve note "Straight-through processing";
  }
  kill manual_review color amber;
  kill auto_approve color green;
}
`), "workflow.orq")
	if err != nil {
		t.Fatal(err)
	}
	var gateway BlockSpec
	for _, block := range definition.Blocks {
		if block.ID == "route-order" {
			gateway = block
		}
	}
	if gateway.Kind != "exclusive_gateway" || gateway.Color != "purple" || len(gateway.Outgoing) != 2 {
		t.Fatalf("unexpected gateway %+v", gateway)
	}
	if gateway.Outgoing[0].Condition != "total > 1000" || gateway.Outgoing[0].Annotation != "High value order" || gateway.Outgoing[1].IsDefault != true {
		t.Fatalf("unexpected gateway routes %+v", gateway.Outgoing)
	}
}

func TestEvaluateCondition(t *testing.T) {
	matched, err := EvaluateCondition(`(total >= 1000 && customer.vip == true) || status == "manual"`, map[string]any{
		"total":    1000.0,
		"customer": map[string]any{"vip": true},
		"status":   "auto",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !matched {
		t.Fatal("expected condition to match")
	}
}
