package workflow

import (
	"slices"
	"strings"
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

func TestValidateDefinitionRejectsCycles(t *testing.T) {
	issues := ValidateDefinition(WorkflowDefinition{
		Name: "demo",
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "service")}},
			{ID: "service", Kind: BlockKindService, Topic: "t", Outgoing: []FlowEdgeSpec{edge("service", "start")}},
			{ID: "finish", Kind: BlockKindFinish},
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
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "service")}},
			{ID: "service", Kind: BlockKindService, Topic: "t", Outgoing: []FlowEdgeSpec{edge("service", "finish")}},
			{ID: "finish", Kind: BlockKindFinish},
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
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "skip")}},
			{ID: "skip", Kind: BlockKindKill},
		},
	})
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %+v", issues)
	}
}

func TestDefinitionFromContractRequiresExactlyOneFlow(t *testing.T) {
	for _, count := range []int{0, 2} {
		flows := make([]orqcontract.Flow, count)
		if _, err := DefinitionFromContract(&orqcontract.Document{Flows: flows}); err == nil || !strings.Contains(err.Error(), "exactly one flow") {
			t.Fatalf("expected exactly-one-flow error for %d flows, got %v", count, err)
		}
	}
}

func TestDefinitionRejectsUnknownReceiverIdempotencyField(t *testing.T) {
	_, _, err := LoadDefinitionBytes([]byte(`syntax = "orq/v1";
package demo;
command Input {
  id: string = 1;
}
receiver Start {
  accepts Input;
  idempotency_key = missing;
}
flow Demo {
  start Start -> done;
  end ok done;
}
`))
	if err == nil || !strings.Contains(err.Error(), "idempotency_key references unknown field missing") {
		t.Fatalf("unexpected error %v", err)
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
  idempotency_key = customer_id;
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
  start CreateOrderReceiver -> validate;
  call validate ValidateOrder -> approval;
  wait approval ApproveOrderReceiver timeout 24h -> done;
  end ok done returns validate.output;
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
	if definition.Blocks[2].ID != "approval" || definition.Blocks[2].Kind != BlockKindReceive || definition.Blocks[2].Topic != "approve-order-receiver" || definition.Blocks[2].Duration != "24h" {
		t.Fatalf("unexpected wait block %+v", definition.Blocks[2])
	}
	if definition.Blocks[2].Input.Schema[SchemaKeyType] != string(SchemaTypeObject) || definition.Blocks[2].Input.Example["customer_id"] == nil {
		t.Fatalf("unexpected wait receiver input %+v", definition.Blocks[2].Input)
	}
	if got := definition.Blocks[1].Outgoing[0]; got.To != "approval" {
		t.Fatalf("unexpected explicit edge %+v", got)
	}
	if got := definition.Entry.Schema["type"]; got != "object" {
		t.Fatalf("unexpected entry schema type %v", got)
	}
	if definition.Entry.IdempotencyKey != "customer_id" {
		t.Fatalf("unexpected entry idempotency key %q", definition.Entry.IdempotencyKey)
	}
	properties, _ := definition.Entry.Schema[SchemaKeyProperties].(map[string]any)
	customerID, _ := properties["customer_id"].(map[string]any)
	if customerID[SchemaKeyType] != string(SchemaTypeString) || customerID[SchemaKeyFormat] != SchemaFormatUUID {
		t.Fatalf("expected UUID field to generate string uuid schema, got %+v", customerID)
	}
}

func TestLoadDefinitionBuildsInterruptibleScope(t *testing.T) {
	definition, _, err := LoadDefinitionBytes([]byte(`syntax = "orq/v1";
package demo;

command Input {
  cancelled: bool = 1;
}

receiver Start {
  accepts Input;
}

flow Demo {
  start Start -> review;
  task review -> done;
  end cancel cancelled;
  end ok done;
  scope approval {
    block review;
    after PT1H -> cancelled;
    when cancelled == true -> cancelled;
  }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(definition.Scopes) != 1 {
		t.Fatalf("expected one scope, got %+v", definition.Scopes)
	}
	scope := definition.Scopes[0]
	if scope.ID != "approval" || !slices.Equal(scope.Blocks, []string{"review"}) || len(scope.Interrupts) != 2 || scope.Interrupts[0].Target != "cancelled" || scope.Interrupts[0].Duration != "PT1H" || scope.Interrupts[1].Condition != "cancelled == true" {
		t.Fatalf("unexpected scope: %+v", scope)
	}
}

func TestLoadDefinitionFromContractBuildsTaskAndEnd(t *testing.T) {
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
  start CreateOrderReceiver -> review_needed;
  task review_needed -> skip_notify;
  end failure skip_notify;
}
`), "workflow.orq")
	if err != nil {
		t.Fatal(err)
	}
	if got := definition.Blocks[1]; got.ID != "review-needed" || got.Kind != BlockKindTask {
		t.Fatalf("unexpected task block %+v", got)
	}
	if got := definition.Blocks[2]; got.ID != "skip-notify" || got.Kind != BlockKindEnd || got.EndStatus != "failure" || len(got.Outgoing) != 0 {
		t.Fatalf("unexpected end block %+v", got)
	}
}

func TestLoadDefinitionFromContractBuildsSetBlock(t *testing.T) {
	definition, _, err := LoadDefinitionBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> enrich;
  set enrich {
    status = "accepted";
    copied_id = ${customer.id};
  } -> done;
  end ok done;
}
`), "workflow.orq")
	if err != nil {
		t.Fatal(err)
	}
	if len(definition.Blocks) != 3 {
		t.Fatalf("expected start/set/end blocks, got %+v", definition.Blocks)
	}
	block := definition.Blocks[1]
	if block.ID != "enrich" || block.Kind != BlockKindDefault || len(block.Set) != 2 {
		t.Fatalf("unexpected set block %+v", block)
	}
	if block.Set[0].Path != "status" || block.Set[0].Value != "accepted" {
		t.Fatalf("unexpected literal assignment %+v", block.Set[0])
	}
	if block.Set[1].Path != "copied_id" || block.Set[1].SourcePath != "customer.id" {
		t.Fatalf("unexpected source assignment %+v", block.Set[1])
	}
	if got := block.Outgoing[0]; got.To != "done" {
		t.Fatalf("unexpected set outgoing %+v", got)
	}
}

func TestLoadDefinitionFromContractBuildsChooseGateway(t *testing.T) {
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
  start CreateOrderReceiver -> route_order;
  choose route_order {
    when total > 1000 -> manual_review;
    default -> auto_approve;
  }
  end failure manual_review;
  end ok auto_approve;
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
	if gateway.Kind != BlockKindChoose || gateway.Gateway == nil || gateway.Gateway.Mode != GatewayModeExclusive || len(gateway.Outgoing) != 2 {
		t.Fatalf("unexpected gateway %+v", gateway)
	}
	if gateway.Outgoing[0].Condition != "total > 1000" || gateway.Outgoing[1].IsDefault != true {
		t.Fatalf("unexpected gateway routes %+v", gateway.Outgoing)
	}
}

func TestLoadDefinitionFromContractBuildsChooseDefaultGateway(t *testing.T) {
	definition, _, err := LoadDefinitionBytes([]byte(`syntax = "orq/v1"
package demo.orders.v1

command CreateOrder {
  customer_id: string = 1
}

receiver CreateOrderReceiver {
  accepts CreateOrder
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> finish_route
  choose finish_route {
    when customer_id != "" -> done
    default -> impossible
  }
  end ok done
  end failure impossible
}
`), "workflow.orq")
	if err != nil {
		t.Fatal(err)
	}
	var gateway BlockSpec
	for _, block := range definition.Blocks {
		if block.ID == "finish-route" {
			gateway = block
		}
	}
	if gateway.Kind != BlockKindChoose || gateway.Gateway == nil || gateway.Gateway.Mode != GatewayModeExclusive {
		t.Fatalf("unexpected choose/default gateway %+v", gateway)
	}
	if len(gateway.Outgoing) != 2 || gateway.Outgoing[0].Condition != `customer_id != ""` || gateway.Outgoing[0].To != "done" || !gateway.Outgoing[1].IsDefault || gateway.Outgoing[1].To != "impossible" {
		t.Fatalf("unexpected choose/default routes %+v", gateway.Outgoing)
	}
}

func TestLoadDefinitionFromContractBuildsForkAndChooseManyGateways(t *testing.T) {
	definition, _, err := LoadDefinitionBytes([]byte(`syntax = "orq/v1"
package demo.orders.v1

command CreateOrder {
  customer_id: string = 1
  items: []string = 2
}

receiver CreateOrderReceiver {
  accepts CreateOrder
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> notify_all
  fork notify_all {
    -> audit_order
    -> send_email
  }
  task audit_order -> optional_work
  task send_email -> optional_work
  choose optional_work mode many {
    when customer_id != "" -> done
    when items != null -> skip_optional
    default -> impossible
  }
  end cancel skip_optional
  end failure impossible
  end ok done
}
`), "workflow.orq")
	if err != nil {
		t.Fatal(err)
	}
	blocks := definition.BlockMap()
	fork := blocks["notify-all"]
	if fork.Kind != BlockKindFork || fork.Gateway == nil || fork.Gateway.Mode != GatewayModeParallel {
		t.Fatalf("unexpected fork gateway %+v", fork)
	}
	if len(fork.Outgoing) != 2 || fork.Outgoing[0].To != "audit-order" || fork.Outgoing[0].Condition != "" || fork.Outgoing[0].IsDefault {
		t.Fatalf("unexpected fork outgoing %+v", fork.Outgoing)
	}
	chooseMany := blocks["optional-work"]
	if chooseMany.Kind != BlockKindChoose || chooseMany.Gateway == nil || chooseMany.Gateway.Mode != GatewayModeInclusive {
		t.Fatalf("unexpected choose-many gateway %+v", chooseMany)
	}
	if len(chooseMany.Outgoing) != 3 || chooseMany.Outgoing[0].Condition != `customer_id != ""` || chooseMany.Outgoing[0].To != "done" || !chooseMany.Outgoing[2].IsDefault || chooseMany.Outgoing[2].To != "impossible" {
		t.Fatalf("unexpected choose-many outgoing %+v", chooseMany.Outgoing)
	}
}

func TestLoadDefinitionFromContractRejectsChooseWithoutDefault(t *testing.T) {
	_, _, err := LoadDefinitionBytes([]byte(`syntax = "orq/v1"
package demo.orders.v1

command CreateOrder {
  customer_id: string = 1
}

receiver CreateOrderReceiver {
  accepts CreateOrder
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> finish_route
  choose finish_route {
    when customer_id != "" -> done
  }
  end ok done
}
`), "workflow.orq")
	if err == nil {
		t.Fatal("expected missing default route validation error")
	}
	if !strings.Contains(err.Error(), "choose finish_route must define exactly one default route") {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestLoadDefinitionFromContractBuildsRepeatGateway(t *testing.T) {
	definition, _, err := LoadDefinitionBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo/ordersv1;ordersv1";

command CreateOrder {
  status: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> price;
  task price -> reprice;
  repeat reprice timeout 10m -> done {
    again when status == "retry" after 1m -> price;
    exit default -> done;
  }
  end ok done;
}
`), "workflow.orq")
	if err != nil {
		t.Fatal(err)
	}
	var repeat BlockSpec
	for _, block := range definition.Blocks {
		if block.ID == "reprice" {
			repeat = block
		}
	}
	if repeat.Kind != BlockKindLoopGateway || repeat.Gateway == nil || repeat.Gateway.Mode != GatewayModeLoop || repeat.Duration != "10m" {
		t.Fatalf("unexpected repeat block %+v", repeat)
	}
	if len(repeat.Outgoing) != 3 || repeat.Outgoing[1].LoopRole != LoopRoleRepeat || repeat.Outgoing[1].To != "price" || repeat.Outgoing[2].LoopRole != LoopRoleExit || !repeat.Outgoing[2].IsDefault {
		t.Fatalf("unexpected repeat routes %+v", repeat.Outgoing)
	}
}

func TestValidateDefinitionAcceptsExplicitLoopAndRejectsUnsafeCycles(t *testing.T) {
	accepted := ValidateDefinition(WorkflowDefinition{
		Name: "demo",
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "price")}},
			{ID: "price", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{edge("price", "reprice")}},
			{ID: "reprice", Kind: BlockKindLoopGateway, Outgoing: []FlowEdgeSpec{
				{ID: "reprice->price", From: "reprice", To: "price", Condition: `status == "retry"`, LoopRole: LoopRoleRepeat},
				{ID: "reprice->done", From: "reprice", To: "done", IsDefault: true, LoopRole: LoopRoleExit},
			}},
			{ID: "done", Kind: BlockKindFinish},
		},
	})
	if len(accepted) != 0 {
		t.Fatalf("expected explicit loop to validate, got %+v", accepted)
	}

	missingExit := ValidateDefinition(WorkflowDefinition{
		Name: "demo",
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "price")}},
			{ID: "price", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{edge("price", "reprice")}},
			{ID: "reprice", Kind: BlockKindLoopGateway, Outgoing: []FlowEdgeSpec{
				{ID: "reprice->price", From: "reprice", To: "price", Condition: `status == "retry"`, LoopRole: LoopRoleRepeat},
				{ID: "reprice->price-default", From: "reprice", To: "price", IsDefault: true, LoopRole: LoopRoleExit},
			}},
			{ID: "done", Kind: BlockKindFinish},
		},
	})
	if !slices.ContainsFunc(missingExit, func(issue ValidationIssue) bool { return issue.Type == "loop_exit_stays_in_cycle" }) {
		t.Fatalf("expected loop_exit_stays_in_cycle issue, got %+v", missingExit)
	}

	noLoop := ValidateDefinition(WorkflowDefinition{
		Name: "demo",
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "price")}},
			{ID: "price", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{edge("price", "review")}},
			{ID: "review", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{edge("review", "price")}},
			{ID: "done", Kind: BlockKindFinish},
		},
	})
	if !slices.ContainsFunc(noLoop, func(issue ValidationIssue) bool { return issue.Type == "cycle_detected" }) {
		t.Fatalf("expected cycle_detected issue, got %+v", noLoop)
	}
}

func TestValidateDefinitionLeavesGatewayShapeRulesToContractValidation(t *testing.T) {
	issues := ValidateDefinition(WorkflowDefinition{Name: "demo", Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "loop")}},
		{ID: "loop", Kind: BlockKindLoopGateway, Outgoing: []FlowEdgeSpec{
			{ID: "loop->start", From: "loop", To: "start"},
			{ID: "loop->done", From: "loop", To: "done"},
		}},
		{ID: "done", Kind: BlockKindFinish},
	}})
	for _, issueType := range []string{"missing_loop_route_condition", "invalid_loop_route_role", "invalid_loop_default_route_count"} {
		if !slices.ContainsFunc(issues, func(issue ValidationIssue) bool { return issue.Type == issueType }) {
			continue
		}
		t.Fatalf("workflow validation should not report DSL route shape issue %q in %+v", issueType, issues)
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

func TestDefinitionFromContractAppliesRetryErrorsAndDeprecatedTitles(t *testing.T) {
	definition, _, err := LoadDefinitionBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  id: string = 1;
}

receiver CreateOrderReceiver {
	@deprecated(reason="Use CreateOrderReceiverV2")
	accepts CreateOrder;
}

cube ValidateOrder {
  @deprecated(reason="Use ValidateOrderV2")
  input CreateOrder;
  output CreateOrder;

  retry {
    max_attempts = 2;
    backoff = 3s;
  }

  error CustomerNotFound;
  error FraudSuspected;
  on_error CustomerNotFound -> reject_order;
  on_fail -> fail_order;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate;
  call validate ValidateOrder -> done;
  end failure reject_order;
  end failure fail_order;
  end ok done;
}
`), "workflow.orq")
	if err != nil {
		t.Fatal(err)
	}
	blocks := definition.BlockMap()
	if got := blocks["start"]; got.Title != "CreateOrderReceiver" || got.Deprecated != "Use CreateOrderReceiverV2" {
		t.Fatalf("unexpected start block: %+v", got)
	}
	validate := blocks["validate"]
	if validate.Title != "ValidateOrder" || validate.Deprecated != "Use ValidateOrderV2" {
		t.Fatalf("unexpected validate block: %+v", validate)
	}
	if validate.Retry == nil || validate.Retry.MaxAttempts != 2 || validate.Retry.Backoff != "3s" {
		t.Fatalf("unexpected retry policy: %+v", validate.Retry)
	}
	if len(validate.Errors) != 2 || validate.Errors[0].Name != "CustomerNotFound" || validate.ErrorRoutes[0].Target != "reject-order" || validate.FailTarget != "fail-order" {
		t.Fatalf("unexpected errors/routes/fail target: %+v", validate)
	}
}

func TestDefinitionFromContractCoversEntrySchemaAndExamples(t *testing.T) {
	definition, _, err := LoadDefinitionBytes([]byte(`syntax = "orq/v1";
package demo.schema.v1;

type UUID = uuid;
type Money = decimal;

command CreateOrder {
  id: UUID = 1;
  active: bool = 2;
  count: int32 = 3;
  total: float64 = 4;
  balance: Money = 5;
  notes: []string = 6;
  address: Address = 7;
  tags: []Tag = 8;
}

command Address {
  city: string = 1;
}

command Tag {
  label: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> done;
  end ok done;
}
`), "workflow.orq")
	if err != nil {
		t.Fatal(err)
	}
	example := definition.Entry.Example
	if example["id"] != "11111111-1111-1111-1111-111111111111" || example["active"] != true || example["count"] != exampleIntegerValue || example["total"] != exampleDecimalValue || example["balance"] != exampleDecimalValue {
		t.Fatalf("unexpected scalar examples: %+v", example)
	}
	if notes, ok := example["notes"].([]any); !ok || len(notes) != 1 || notes[0] != "string_example" {
		t.Fatalf("unexpected repeated string example: %+v", example["notes"])
	}
	if address, ok := example["address"].(map[string]any); !ok || address["city"] != "string_example" {
		t.Fatalf("unexpected nested example: %+v", example["address"])
	}
	if tags, ok := example["tags"].([]any); !ok || len(tags) != 1 {
		t.Fatalf("unexpected repeated nested example: %+v", example["tags"])
	}

	properties := definition.Entry.Schema[SchemaKeyProperties].(map[string]any)
	assertSchemaType(t, properties["active"], SchemaTypeBoolean)
	assertSchemaType(t, properties["count"], SchemaTypeInteger)
	assertSchemaType(t, properties["total"], SchemaTypeNumber)
	assertSchemaType(t, properties["balance"], SchemaTypeString)
	if got := properties["notes"].(map[string]any); got[SchemaKeyType] != string(SchemaTypeArray) {
		t.Fatalf("unexpected repeated schema: %+v", got)
	}
	if got := properties["address"].(map[string]any); got[SchemaKeyType] != string(SchemaTypeObject) {
		t.Fatalf("unexpected nested schema: %+v", got)
	}
}

func TestDefinitionFromContractSupportsQualifiedImportedNames(t *testing.T) {
	definition, err := DefinitionFromContract(&orqcontract.Document{
		Syntax:  "orq/v1",
		Package: "demo.orders.v1",
		Structs: []orqcontract.Struct{
			{Kind: orqcontract.StructCommand, Name: "shared.CreateOrder", Fields: []orqcontract.Field{{Name: "id", Type: orqcontract.TypeRef{Name: "string"}, Tag: 1}}},
		},
		Receivers: []orqcontract.Receiver{
			{Name: "shared.CreateOrderReceiver", Accepts: "shared.CreateOrder"},
			{Name: "shared.ApproveOrderReceiver", Accepts: "shared.CreateOrder"},
		},
		Cubes: []orqcontract.Cube{
			{Name: "shared.ValidateOrder", Input: "shared.CreateOrder", Output: "shared.CreateOrder"},
		},
		Flows: []orqcontract.Flow{{
			Name:     "CreateOrderFlow",
			Receiver: "shared.CreateOrderReceiver",
			Steps: []orqcontract.FlowStep{
				{Name: "validate", Kind: orqcontract.FlowStepKindService, Cube: "shared.ValidateOrder", Next: "approval"},
				{Name: "approval", Kind: orqcontract.FlowStepKindReceive, Receiver: "shared.ApproveOrderReceiver"},
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	blocks := definition.BlockMap()
	if got := blocks["start"]; got.Title != "shared.CreateOrderReceiver" {
		t.Fatalf("unexpected qualified start block: %+v", got)
	}
	if got := blocks["validate"]; got.Topic != "shared-validate-order" || got.Title != "shared.ValidateOrder" {
		t.Fatalf("unexpected qualified cube block: %+v", got)
	}
	if got := blocks["approval"]; got.Topic != "shared-approve-order-receiver" || got.Title != "shared.ApproveOrderReceiver" {
		t.Fatalf("unexpected qualified receiver block: %+v", got)
	}
}

func TestDefinitionFromContractReportsUnresolvedQualifiedReferences(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		wantErr string
	}{
		{
			name: "entry accepts unresolved imported struct",
			source: `syntax = "orq/v1";
package demo.orders.v1;
import "shared.orq" shared;

receiver CreateOrderReceiver {
  accepts shared.CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> done;
  end ok done;
}
`,
			wantErr: "flow CreateOrderFlow entry receiver CreateOrderReceiver accepts references struct shared.CreateOrder that is not available in the resolved contract",
		},
		{
			name: "call references unresolved imported cube",
			source: `syntax = "orq/v1";
package demo.orders.v1;
import "shared.orq" shared;

command CreateOrder {
  id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate;
  call validate shared.ValidateOrder;
}
`,
			wantErr: "step validate references cube shared.ValidateOrder that is not available in the resolved contract",
		},
		{
			name: "wait references unresolved imported receiver",
			source: `syntax = "orq/v1";
package demo.orders.v1;
import "shared.orq" shared;

command CreateOrder {
  id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> approval;
  wait approval shared.ApproveOrderReceiver timeout 24h -> done;
  end ok done;
}
`,
			wantErr: "wait approval references receiver shared.ApproveOrderReceiver that is not available in the resolved contract",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := LoadDefinitionBytes([]byte(tt.source), "workflow.orq")
			if err == nil {
				t.Fatal("expected unresolved reference error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %q, want substring %q", err, tt.wantErr)
			}
		})
	}
}

func TestDefinitionHelpersCoverEmptyAndFormattingBranches(t *testing.T) {
	if got := (WorkflowDefinition{}).StartBlock(); got.ID != "" {
		t.Fatalf("expected empty start block, got %+v", got)
	}
	if titleFromReceiver("") != "Start" || titleFromReceiver("CreateOrderReceiver") != "CreateOrderReceiver" {
		t.Fatalf("unexpected receiver titles")
	}
	if titleFromID("validate_order-step") != "Validate Order Step" {
		t.Fatalf("unexpected titleFromID result")
	}
	if orqcontract.KebabName("HTTP/API.Validate_Order") != "h-t-t-p-a-p-i-validate-order" {
		t.Fatalf("unexpected KebabName result")
	}
	if got := retryFromContract(nil); got != nil {
		t.Fatalf("expected nil retry, got %+v", got)
	}
	if got := errorsFromContract(nil); got != nil {
		t.Fatalf("expected nil errors, got %+v", got)
	}
	if got := errorRoutesFromContract(nil); got != nil {
		t.Fatalf("expected nil error routes, got %+v", got)
	}
	if got := retryFromContract(&orqcontract.RetryPolicy{MaxAttempts: 4, Backoff: "1s"}); got == nil || got.MaxAttempts != 4 || got.Backoff != "1s" {
		t.Fatalf("unexpected retry: %+v", got)
	}
}

func TestDefinitionFromContractRejectsEmptyStepName(t *testing.T) {
	_, err := DefinitionFromContract(&orqcontract.Document{
		Syntax:    "orq/v1",
		Package:   "demo.orders.v1",
		Structs:   []orqcontract.Struct{{Kind: orqcontract.StructCommand, Name: "CreateOrder", Fields: []orqcontract.Field{{Name: "id", Type: orqcontract.TypeRef{Name: "string"}, Tag: 1}}}},
		Receivers: []orqcontract.Receiver{{Name: "CreateOrderReceiver", Accepts: "CreateOrder"}},
		Flows:     []orqcontract.Flow{{Name: "CreateOrderFlow", Receiver: "CreateOrderReceiver", Steps: []orqcontract.FlowStep{{Kind: orqcontract.FlowStepKindTask}}}},
	})
	if err == nil || !strings.Contains(err.Error(), "flow CreateOrderFlow contains empty step name") {
		t.Fatalf("expected empty step name error, got %v", err)
	}
}

func TestValidateDefinitionReportsEdgeAndErrorRouteIssues(t *testing.T) {
	issues := ValidateDefinition(WorkflowDefinition{
		Name: "demo",
		Blocks: []BlockSpec{
			{
				ID:          "start",
				Kind:        BlockKindStart,
				FailTarget:  "missing-fail",
				Errors:      []CubeErrorSpec{{Name: "Known"}},
				ErrorRoutes: []ErrorRouteSpec{{Error: "Missing", Target: "missing-target"}, {Error: "Missing", Target: "finish"}},
				Outgoing:    []FlowEdgeSpec{{ID: "dup", From: "wrong", To: "service"}, {ID: "dup", From: "start", To: "missing"}},
			},
			{ID: "service", Kind: BlockKindService, Topic: "service", Outgoing: []FlowEdgeSpec{{ID: "service->finish", From: "service", To: "finish"}}},
			{ID: "finish", Kind: BlockKindFinish},
			{ID: "orphan", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{{ID: "orphan->finish", From: "orphan", To: "finish"}}},
		},
	})
	for _, issueType := range []string{"missing_fail_target", "unknown_error_route", "duplicate_error_route", "missing_error_target", "invalid_edge_source", "duplicate_edge_id", "missing_edge_target", "unreachable_block"} {
		if !slices.ContainsFunc(issues, func(issue ValidationIssue) bool { return issue.Type == issueType }) {
			t.Fatalf("expected issue %q in %+v", issueType, issues)
		}
	}
}

func TestValidateDefinitionReportsShapeIssuesBeforeGraphWalk(t *testing.T) {
	issues := ValidateDefinition(WorkflowDefinition{})
	for _, issueType := range []string{"missing_name", "missing_blocks"} {
		if !slices.ContainsFunc(issues, func(issue ValidationIssue) bool { return issue.Type == issueType }) {
			t.Fatalf("expected issue %q in %+v", issueType, issues)
		}
	}

	issues = ValidateDefinition(WorkflowDefinition{Name: "demo", Blocks: []BlockSpec{
		{Kind: BlockKindTask},
		{ID: "start-a", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start-a", "finish")}},
		{ID: "start-b", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start-b", "finish")}},
		{ID: "finish", Kind: BlockKindFinish, Outgoing: []FlowEdgeSpec{edge("finish", "start-a")}},
		{ID: "timer", Kind: BlockKindTimer, Duration: "nope", Retry: &RetryPolicy{MaxAttempts: 0, Backoff: "later"}},
		{ID: "timer-missing", Kind: BlockKindTimer},
		{ID: "gateway", Kind: BlockKindExclusiveGateway, Outgoing: []FlowEdgeSpec{edge("gateway", "finish"), {ID: "gateway->start", From: "gateway", To: "start-a", IsDefault: true}, {ID: "gateway->start-b", From: "gateway", To: "start-b", IsDefault: true}}},
		{ID: "bad", Kind: "unknown"},
		{ID: "service", Kind: BlockKindService},
		{ID: "receive", Kind: BlockKindReceive},
		{ID: "service", Kind: BlockKindService},
	}})
	for _, issueType := range []string{"missing_block_id", "invalid_start_count", "terminal_has_outgoing", "missing_duration", "invalid_duration", "invalid_retry_backoff", "invalid_retry", "invalid_kind", "missing_topic", "duplicate_block_id"} {
		if !slices.ContainsFunc(issues, func(issue ValidationIssue) bool { return issue.Type == issueType }) {
			t.Fatalf("expected issue %q in %+v", issueType, issues)
		}
	}
}

func TestValidateRuntimeGraphReportsGraphOnlyIssues(t *testing.T) {
	issues := ValidateRuntimeGraph(WorkflowDefinition{Name: "demo", Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{{ID: "dup", From: "wrong", To: "missing"}}},
		{ID: "finish", Kind: BlockKindFinish, Outgoing: []FlowEdgeSpec{edge("finish", "start")}},
		{ID: "orphan", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{{ID: "dup", From: "orphan", To: "finish"}}},
	}})
	for _, issueType := range []string{"terminal_has_outgoing", "missing_edge_target", "invalid_edge_source", "duplicate_edge_id", "unreachable_block"} {
		if !slices.ContainsFunc(issues, func(issue ValidationIssue) bool { return issue.Type == issueType }) {
			t.Fatalf("expected graph issue %q in %+v", issueType, issues)
		}
	}
}

func assertSchemaType(t *testing.T, value any, want SchemaType) {
	t.Helper()
	schema, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("schema is %T, want map[string]any", value)
	}
	if schema[SchemaKeyType] != string(want) {
		t.Fatalf("schema type = %v, want %s in %+v", schema[SchemaKeyType], want, schema)
	}
}
