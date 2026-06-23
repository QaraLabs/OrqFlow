package orqcontract

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseContract(t *testing.T) {
	doc, err := ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo;demov1";

backends {
  orders = order, legacy_order @default;
  risk;
}

type UUID = uuid;

entity Order {
  id: UUID = 1;
  customer_id: UUID = 2;
  relation customer: Customer by customer_id -> Customer.id;
}

entity Customer {
  id: UUID = 1;
}

command CreateOrder {
  customer_id: UUID = 1;
}

event OrderCreated {
  order_id: UUID = 1;
}

receiver CreateOrderReceiver {
  backend = orders;
  accepts CreateOrder;
  returns OrderCreated;
  emits OrderCreated;
}

receiver ApproveOrderReceiver {
  accepts CreateOrder;
  returns OrderCreated;
}

cube ValidateOrder {
  backend = risk;
  input CreateOrder;
  output CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate;
  call validate ValidateOrder -> approval;
  wait approval ApproveOrderReceiver timeout 24h -> done;
  end ok done;
  returns validate.output;
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err != nil {
		t.Fatal(err)
	}
	if doc.Syntax != "orq/v1" || doc.Package != "demo.orders.v1" {
		t.Fatalf("unexpected header: %#v", doc)
	}
	if doc.Options["go_package"] != "github.com/acme/demo;demov1" {
		t.Fatalf("unexpected go_package option %q", doc.Options["go_package"])
	}
	if len(doc.Structs) != 4 {
		t.Fatalf("expected 4 structs, got %d", len(doc.Structs))
	}
	if len(doc.Flows) != 1 || len(doc.Flows[0].Steps) != 4 {
		t.Fatalf("expected flow with start, call, wait, and end steps, got %#v", doc.Flows)
	}
	if got := doc.Flows[0].Steps[2]; got.Kind != FlowStepKindWait || got.Receiver != "ApproveOrderReceiver" {
		t.Fatalf("unexpected wait step %#v", got)
	}
	if got := doc.Structs[0].Relations[0].RemoteType; got != "Customer" {
		t.Fatalf("unexpected remote type %q", got)
	}
	if doc.Receivers[0].Backend != "orders" || doc.Cubes[0].Backend != "risk" {
		t.Fatalf("unexpected backend metadata: receivers=%+v cubes=%+v", doc.Receivers, doc.Cubes)
	}
	if !doc.Backends.Declared || len(doc.Backends.Entries) != 2 || !slices.Equal(doc.Backends.Entries[0].Sources, []string{"order", "legacy_order"}) || !doc.Backends.Entries[0].Default {
		t.Fatalf("unexpected backends: %+v", doc.Backends)
	}
}

func TestParseFinalV1FlowSyntax(t *testing.T) {
	doc, err := ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;

/*
  block comments are contract documentation.
*/
command CreateOrder {
  id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

receiver ApproveOrderReceiver {
  accepts CreateOrder;
  timeout = 24h;
}

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;
  error InvalidOrder;
}

task ReviewOrder {
  input CreateOrder;
  timeout = 24h;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate;
  call validate ValidateOrder -> route {
    on_error InvalidOrder -> failed;
  }
  choose route mode many {
    when id != "" -> review;
    default -> failed;
  }
  task review ReviewOrder mode manual -> wait_approval;
  wait wait_approval ApproveOrderReceiver timeout 24h -> done;
  repeat retry timeout 2m -> timeout {
    again when id == "" after 1s -> validate;
    exit default -> done;
  }
  fork fanout {
    -> done;
    -> failed;
  }
  end failure failed rollback;
  end cancel timeout;
  end ok done returns validate.output;
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err != nil {
		t.Fatal(err)
	}
	flow := doc.Flows[0]
	if flow.Receiver != "CreateOrderReceiver" {
		t.Fatalf("unexpected flow receiver %q", flow.Receiver)
	}
	if got := flow.Steps[0]; got.Kind != FlowStepKindStart || got.Next != "validate" {
		t.Fatalf("unexpected start step %+v", got)
	}
	if got := flow.Steps[1]; got.Kind != FlowStepKindService || got.Cube != "ValidateOrder" || len(got.Routes) != 1 {
		t.Fatalf("unexpected call step %+v", got)
	}
	if got := flow.Steps[4]; got.Kind != FlowStepKindWait || got.Receiver != "ApproveOrderReceiver" || got.Timeout != "24h" {
		t.Fatalf("unexpected wait step %+v", got)
	}
	if got := flow.Steps[len(flow.Steps)-1]; got.Kind != FlowStepKindEnd || got.Status != "ok" || got.Next != "validate.output" {
		t.Fatalf("unexpected end step %+v", got)
	}
}

func TestParseFileAndChooseRoutes(t *testing.T) {
	source := `syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  total: float64 = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
  returns CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> choose;
  choose choose color purple {
    when total > 100 -> manual_review note "High value";
    default -> done;
  }
  task manual_review -> done;
  end ok done;
}
`
	path := filepath.Join(t.TempDir(), "workflow.orq")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	step := doc.Flows[0].Steps[1]
	if step.Kind != FlowStepKindChoose || step.Color != "purple" || len(step.Routes) != 2 {
		t.Fatalf("unexpected choose step: %+v", step)
	}
	if step.Routes[0].Condition != "total > 100" || step.Routes[0].Annotation != "High value" || !step.Routes[1].IsDefault {
		t.Fatalf("unexpected routes: %+v", step.Routes)
	}
}

func TestParseRejectsInvalidExclusiveRoutes(t *testing.T) {
	_, err := ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  total: float64 = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> choose;
  choose choose {
    when total > 100 manual_review;
  }
}
`))
	if err == nil {
		t.Fatal("expected invalid exclusive route error")
	}
}

func TestParseRejectsLegacyFlowKeywordsUnderV1(t *testing.T) {
	tests := []struct {
		keyword string
		line    string
	}{
		{keyword: "receive", line: "receive CreateOrderReceiver;"},
		{keyword: "step", line: "step validate = ValidateOrder;"},
		{keyword: "timer", line: "timer wait_for_inventory = 2s -> done;"},
		{keyword: "finish", line: "finish done;"},
		{keyword: "kill", line: "kill failed;"},
		{keyword: "exclusive", line: "exclusive route_order { default -> done; }"},
		{keyword: "if", line: "if route_order when id != \"\" { default -> done; }"},
		{keyword: "loop", line: "loop reprice { exit default -> done; }"},
		{keyword: "parallel", line: "parallel fanout { -> done; -> failed; }"},
		{keyword: "inclusive", line: "inclusive optional_work { default -> done; }"},
	}
	for _, tt := range tests {
		t.Run(tt.keyword, func(t *testing.T) {
			_, err := ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;

flow CreateOrderFlow {
  ` + tt.line + `
}
`))
			if err == nil {
				t.Fatal("expected legacy keyword rejection")
			}
			if got := err.Error(); !strings.Contains(got, `legacy flow keyword "`+tt.keyword+`"`) || !strings.Contains(got, `syntax = "orq/v1"`) {
				t.Fatalf("unexpected legacy keyword error: %s", got)
			}
		})
	}
}

func TestParseSuggestsKeywordTypoFixes(t *testing.T) {
	_, err := ParseBytes([]byte(`syntax = "orq/v1"
package demo.orders.v1

reciever CreateOrderReceiver {
  accepts CreateOrder
}
`))
	if err == nil {
		t.Fatal("expected typo diagnostic")
	}
	if got := err.Error(); !strings.Contains(got, `did you mean "receiver"`) || !strings.Contains(got, "use one of backends") {
		t.Fatalf("unexpected typo diagnostic: %s", got)
	}
}

func TestParseExplainsInvalidBlockStatements(t *testing.T) {
	_, err := ParseBytes([]byte(`syntax = "orq/v1"
package demo.orders.v1

receiver CreateOrderReceiver {
  accept CreateOrder
}
`))
	if err == nil {
		t.Fatal("expected receiver statement diagnostic")
	}
	if got := err.Error(); !strings.Contains(got, `did you mean "accepts"`) || !strings.Contains(got, "receiver blocks support") {
		t.Fatalf("unexpected receiver diagnostic: %s", got)
	}
}

func TestParseChooseArrowAndDefaultRoutes(t *testing.T) {
	doc, err := ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  total: float64 = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> choose;
  choose choose color green {
    -> auto_approve note "Fast lane";
    when total > 100 -> manual_review;
    default -> reject_order note "Fallback";
  }
  task auto_approve -> done;
  task manual_review -> done;
  end failure reject_order;
  end ok done;
}
`))
	if err != nil {
		t.Fatal(err)
	}
	step := doc.Flows[0].Steps[1]
	if step.Name != "choose" || step.Kind != FlowStepKindChoose || step.Color != "green" {
		t.Fatalf("unexpected choose step: %+v", step)
	}
	if len(step.Routes) != 3 {
		t.Fatalf("expected 3 routes, got %+v", step.Routes)
	}
	if got := step.Routes[0]; got.Target != "auto_approve" || got.Condition != "" || got.IsDefault || got.Annotation != "Fast lane" {
		t.Fatalf("unexpected arrow route: %+v", got)
	}
	if got := step.Routes[2]; got.Target != "reject_order" || !got.IsDefault || got.Annotation != "Fallback" {
		t.Fatalf("unexpected default route: %+v", got)
	}
}

func TestParseChooseDefaultGateway(t *testing.T) {
	doc, err := ParseBytes([]byte(`syntax = "orq/v1"
package demo.orders.v1

command CreateOrder {
  customer_id: string = 1
}

receiver CreateOrderReceiver {
  accepts CreateOrder
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> finish_route
  choose finish_route color purple {
    when customer_id != "" -> done note "Valid customer"
    default -> reject note "Fallback"
  }
  end ok done
  end failure reject
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err != nil {
		t.Fatal(err)
	}
	step := doc.Flows[0].Steps[1]
	if step.Name != "finish_route" || step.Kind != FlowStepKindChoose || step.Color != "purple" {
		t.Fatalf("unexpected choose step: %+v", step)
	}
	if len(step.Routes) != 2 {
		t.Fatalf("expected 2 routes, got %+v", step.Routes)
	}
	if got := step.Routes[0]; got.Condition != `customer_id != ""` || got.Target != "done" || got.Annotation != "Valid customer" {
		t.Fatalf("unexpected if route: %+v", got)
	}
	if got := step.Routes[1]; !got.IsDefault || got.Target != "reject" || got.Annotation != "Fallback" {
		t.Fatalf("unexpected default route: %+v", got)
	}
}

func TestParseRepeatRoutes(t *testing.T) {
	doc, err := ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  status: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> reprice;
  repeat reprice timeout 2m -> timeout color purple {
    again when status == "retry" after 1s -> price note "Try again";
    exit default -> done note "Accepted";
  }
  task price -> reprice;
  end cancel timeout;
  end ok done;
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err != nil {
		t.Fatal(err)
	}
	step := doc.Flows[0].Steps[1]
	if step.Name != "reprice" || step.Kind != FlowStepKindRepeat || step.Color != "purple" {
		t.Fatalf("unexpected repeat step: %+v", step)
	}
	if len(step.Routes) != 2 {
		t.Fatalf("expected 2 loop routes, got %+v", step.Routes)
	}
	if got := step.Routes[0]; got.Role != FlowRouteRoleAgain || got.Condition != `status == "retry"` || got.Delay != "1s" || got.Target != "price" || got.Annotation != "Try again" {
		t.Fatalf("unexpected again route: %+v", got)
	}
	if got := step.Routes[1]; got.Role != FlowRouteRoleExit || !got.IsDefault || got.Target != "done" || got.Annotation != "Accepted" {
		t.Fatalf("unexpected exit route: %+v", got)
	}
}

func TestParseForkRoutes(t *testing.T) {
	doc, err := ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  status: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> notify_all;
  fork notify_all color purple {
    -> send_email note "Notify customer";
    -> audit_order note "Audit trail";
  }
  task send_email -> done;
  task audit_order -> done;
  end ok done;
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err != nil {
		t.Fatal(err)
	}
	step := doc.Flows[0].Steps[1]
	if step.Name != "notify_all" || step.Kind != FlowStepKindFork || step.Color != "purple" {
		t.Fatalf("unexpected fork step: %+v", step)
	}
	if len(step.Routes) != 2 {
		t.Fatalf("expected 2 parallel routes, got %+v", step.Routes)
	}
	if got := step.Routes[0]; got.Target != "send_email" || got.Condition != "" || got.IsDefault || got.Annotation != "Notify customer" {
		t.Fatalf("unexpected parallel route: %+v", got)
	}
}

func TestParseChooseManyRoutes(t *testing.T) {
	doc, err := ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  needs_email: bool = 1;
  needs_audit: bool = 2;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> optional_work;
  choose optional_work mode many color purple {
    when needs_email == true -> send_email note "Optional email";
    when needs_audit == true -> audit_order note "Optional audit";
    default -> skip_optional note "Nothing optional";
  }
  task send_email -> done;
  task audit_order -> done;
  end cancel skip_optional;
  end ok done;
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err != nil {
		t.Fatal(err)
	}
	step := doc.Flows[0].Steps[1]
	if step.Name != "optional_work" || step.Kind != FlowStepKindChoose || step.Mode != "many" || step.Color != "purple" {
		t.Fatalf("unexpected choose many step: %+v", step)
	}
	if len(step.Routes) != 3 {
		t.Fatalf("expected 3 inclusive routes, got %+v", step.Routes)
	}
	if got := step.Routes[0]; got.Condition != "needs_email == true" || got.Target != "send_email" || got.Annotation != "Optional email" {
		t.Fatalf("unexpected inclusive conditional route: %+v", got)
	}
	if got := step.Routes[2]; !got.IsDefault || got.Target != "skip_optional" || got.Annotation != "Nothing optional" {
		t.Fatalf("unexpected inclusive default route: %+v", got)
	}
}

func TestParseRejectsEmptyArrowAndDefaultRouteTargets(t *testing.T) {
	tests := []struct {
		name  string
		route string
	}{
		{name: "arrow", route: "-> ;"},
		{name: "default", route: "default -> ;"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  total: float64 = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> choose;
  choose choose {
    ` + tt.route + `
  }
}
`))
			if err == nil {
				t.Fatal("expected empty route target error")
			}
		})
	}
}

func TestParseLayout(t *testing.T) {
	doc, err := ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;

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
  start CreateOrderReceiver -> done;
  end ok done returns start.output;
}

layout CreateOrderFlow {
  block start at -22,0;
  block done at 352,44;
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Layouts) != 1 {
		t.Fatalf("expected one layout, got %d", len(doc.Layouts))
	}
	blocks := doc.Layouts[0].Blocks
	if len(blocks) != 2 || blocks[0].BlockID != "start" || blocks[0].X != -22 || blocks[1].Y != 44 {
		t.Fatalf("unexpected layout blocks: %#v", blocks)
	}
}

func TestValidateRejectsDuplicateLayout(t *testing.T) {
	doc, err := ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;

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
  start CreateOrderReceiver -> done;
  end ok done returns start.output;
}

layout CreateOrderFlow {
  block start at 0,0;
}

layout CreateOrderFlow {
  block done at 352,0;
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err == nil {
		t.Fatal("expected duplicate layout validation error")
	}
}

func TestParseDeprecatedAndOptionalReceiverReturns(t *testing.T) {
	doc, err := ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  id: string = 1 @deprecated(reason="Use order_id");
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
    max_attempts = 3;
    backoff = 1s;
  }
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate;
  call validate ValidateOrder -> wait_for_inventory;
  wait wait_for_inventory 2s -> done;
  end ok done;
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err != nil {
		t.Fatal(err)
	}
	if got := doc.Receivers[0].Deprecated; got != "Use CreateOrderReceiverV2" {
		t.Fatalf("unexpected receiver deprecation %q", got)
	}
	if got := doc.Cubes[0].Deprecated; got != "Use ValidateOrderV2" {
		t.Fatalf("unexpected cube deprecation %q", got)
	}
	if got := doc.Cubes[0].Retry; got == nil || got.MaxAttempts != 3 || got.Backoff != "1s" {
		t.Fatalf("unexpected cube retry policy %+v", got)
	}
	if got := doc.Flows[0].Steps[2]; got.Kind != FlowStepKindWait || got.Duration != "2s" {
		t.Fatalf("unexpected wait step %+v", got)
	}
	if got := doc.Structs[0].Fields[0].Deprecated; got != "Use order_id" {
		t.Fatalf("unexpected field deprecation %q", got)
	}
}

func TestValidateCubeErrorRoutes(t *testing.T) {
	doc, err := ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  customer_id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;

  error CustomerNotFound;
  on_error CustomerNotFound -> reject_order;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate;
  call validate ValidateOrder;
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err != nil {
		t.Fatal(err)
	}
	if got := doc.Cubes[0].OnErrors; len(got) != 1 || got[0].Error != "CustomerNotFound" || got[0].Target != "reject_order" {
		t.Fatalf("unexpected on_error routes: %#v", got)
	}
}

func TestValidateRejectsUnknownCubeErrorRoute(t *testing.T) {
	doc, err := ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  customer_id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;

  on_error CustomerNotFound -> reject_order;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate;
  call validate ValidateOrder;
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err == nil {
		t.Fatal("expected undeclared on_error validation error")
	}
}

func TestParseJoinWithClosingArrowTarget(t *testing.T) {
	doc, err := ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> audit

  fork fanout {
    -> audit
    -> notify
  }

  task audit ReviewOrder mode system -> audit_done
  task notify ReviewOrder mode system -> notify_done

  join joined wait all {
    audit_done
    notify_done optional
  } -> done

  end ok done
}

task ReviewOrder {
  input CreateOrder;
}
`))
	if err != nil {
		t.Fatal(err)
	}
	join := doc.Flows[0].Steps[4]
	if join.Kind != FlowStepKindJoin || join.Next != "done" || len(join.Routes) != 2 || !join.Routes[1].Optional {
		t.Fatalf("unexpected join step: %+v", join)
	}
}
