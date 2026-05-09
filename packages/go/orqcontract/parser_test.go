package orqcontract

import "testing"

func TestParseContract(t *testing.T) {
	doc, err := ParseBytes([]byte(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo;demov1";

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
  accepts CreateOrder;
  returns OrderCreated;
  emits OrderCreated;
}

receiver ApproveOrderReceiver {
  accepts CreateOrder;
  returns OrderCreated;
}

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;
}

flow CreateOrderFlow {
  receive CreateOrderReceiver;
  step validate = ValidateOrder;
  receive approval = ApproveOrderReceiver;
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
	if len(doc.Flows) != 1 || len(doc.Flows[0].Steps) != 2 {
		t.Fatalf("expected flow with service and receive steps, got %#v", doc.Flows)
	}
	if got := doc.Flows[0].Steps[1]; got.Kind != "receive" || got.Receiver != "ApproveOrderReceiver" {
		t.Fatalf("unexpected receive step %#v", got)
	}
	if got := doc.Structs[0].Relations[0].RemoteType; got != "Customer" {
		t.Fatalf("unexpected remote type %q", got)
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
  receive CreateOrderReceiver;
  returns start.output;
}

layout CreateOrderFlow {
  block start at -22,0;
  block finish at 352,44;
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
  receive CreateOrderReceiver;
  returns start.output;
}

layout CreateOrderFlow {
  block start at 0,0;
}

layout CreateOrderFlow {
  block finish at 352,0;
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
  receive CreateOrderReceiver;
  step validate = ValidateOrder -> wait_for_inventory;
  timer wait_for_inventory = 2s -> done;
  finish done;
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
	if got := doc.Flows[0].Steps[1]; got.Kind != "timer" || got.Duration != "2s" {
		t.Fatalf("unexpected timer step %+v", got)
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
  receive CreateOrderReceiver;
  step validate = ValidateOrder;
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
  receive CreateOrderReceiver;
  step validate = ValidateOrder;
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err == nil {
		t.Fatal("expected undeclared on_error validation error")
	}
}
