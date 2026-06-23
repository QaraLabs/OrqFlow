package orqcontract

import (
	"strings"
	"testing"
)

const compatibilityBaseline = `syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo;demov1";

backends {
  orders = order, legacy_order @default;
  pricing;
}

type UUID = uuid;

entity Order {
  id: UUID = 1;
  status: OrderStatus = 2;
}

type CreateOrderItem {
  product_id: UUID = 1;
  quantity: int32 = 2;
}

command CreateOrder {
  customer_id: UUID = 1;
  items: CreateOrderItem[] = 2;
}

event OrderCreated {
  order_id: UUID = 1;
}

enum OrderStatus {
  pending = 0;
  paid = 1;
}

receiver CreateOrderReceiver {
  backend = orders;
  accepts CreateOrder;
  returns OrderCreated;
}

cube ValidateOrder {
  backend = orders;
  input CreateOrder;
  output CreateOrder;
}

cube PriceOrder {
  backend = pricing;
  input CreateOrder;
  output Order;
}

task ReviewOrder {
  backend = orders;
  input CreateOrder;
  output Order;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate;
  call validate ValidateOrder -> done;
  end ok done returns validate.output;
}
`

func TestCheckCompatibilityAllowsAdditiveChanges(t *testing.T) {
	oldDoc := mustParseAndValidate(t, compatibilityBaseline)
	newDoc := mustParseAndValidate(t, compatibilityBaseline+`

event OrderPaid {
  order_id: UUID = 1;
}

receiver MarkPaidReceiver {
  accepts Order;
  returns OrderPaid;
}

cube MarkPaid {
  input Order;
  output OrderPaid;
}

flow MarkPaidFlow {
  start MarkPaidReceiver -> mark_paid;
  call mark_paid MarkPaid -> done;
  end ok done returns mark_paid.output;
}
`)
	newDoc.Structs[0].Fields = append(newDoc.Structs[0].Fields, Field{Name: "created_at", Type: TypeRef{Name: "string"}, Tag: 3})
	newDoc.Enums[0].Values = append(newDoc.Enums[0].Values, EnumValue{Name: "cancelled", Value: 2})
	newDoc.Flows[0].Steps = append(newDoc.Flows[0].Steps, FlowStep{Name: "price", Cube: "PriceOrder"})

	if err := CheckCompatibility(oldDoc, newDoc); err != nil {
		t.Fatalf("expected additive changes to be compatible: %v", err)
	}
}

func TestCheckCompatibilityRejectsBreakingChanges(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Document)
		message string
	}{
		{
			name: "syntax",
			mutate: func(doc *Document) {
				doc.Syntax = "orq/experimental"
			},
			message: "syntax changed",
		},
		{
			name: "package",
			mutate: func(doc *Document) {
				doc.Package = "demo.orders.v2"
			},
			message: "package changed",
		},
		{
			name: "go_package",
			mutate: func(doc *Document) {
				doc.Options["go_package"] = "github.com/acme/demo/v2;demov2"
			},
			message: "go_package changed",
		},
		{
			name: "backends block removed",
			mutate: func(doc *Document) {
				doc.Backends = BackendConfig{}
			},
			message: "backends block was removed",
		},
		{
			name: "backend removed",
			mutate: func(doc *Document) {
				doc.Backends.Entries = doc.Backends.Entries[:1]
			},
			message: "backend pricing was removed or renamed",
		},
		{
			name: "source alias removed",
			mutate: func(doc *Document) {
				doc.Backends.Entries[0].Sources = doc.Backends.Entries[0].Sources[:1]
			},
			message: "backend orders source alias legacy_order was removed",
		},
		{
			name: "source alias remapped",
			mutate: func(doc *Document) {
				doc.Backends.Entries[0].Sources = []string{"order"}
				doc.Backends.Entries[1].Sources = append(doc.Backends.Entries[1].Sources, "legacy_order")
			},
			message: "backend source alias legacy_order remapped from orders to pricing",
		},
		{
			name: "default backend changed",
			mutate: func(doc *Document) {
				doc.Backends.Entries[0].Default = false
				doc.Backends.Entries[1].Default = true
			},
			message: "default backend changed from orders to pricing",
		},
		{
			name: "alias removed",
			mutate: func(doc *Document) {
				doc.Aliases = nil
			},
			message: "alias UUID was removed or renamed",
		},
		{
			name: "alias target changed",
			mutate: func(doc *Document) {
				doc.Aliases[0].TargetType.Name = "int64"
			},
			message: "alias UUID target changed",
		},
		{
			name: "struct removed",
			mutate: func(doc *Document) {
				doc.Structs = doc.Structs[1:]
			},
			message: "entity Order was removed or renamed",
		},
		{
			name: "field removed",
			mutate: func(doc *Document) {
				doc.Structs[0].Fields = doc.Structs[0].Fields[:1]
			},
			message: "field status tag 2 was removed",
		},
		{
			name: "field name changed",
			mutate: func(doc *Document) {
				doc.Structs[0].Fields[0].Name = "order_id"
			},
			message: "field tag 1 changed name",
		},
		{
			name: "field type changed",
			mutate: func(doc *Document) {
				doc.Structs[0].Fields[0].Type.Name = "string"
			},
			message: "field id tag 1 changed type",
		},
		{
			name: "field repeated changed",
			mutate: func(doc *Document) {
				doc.Structs[2].Fields[1].Type.Repeated = false
			},
			message: "field items tag 2 changed repeated",
		},
		{
			name: "new field non-positive tag",
			mutate: func(doc *Document) {
				doc.Structs[0].Fields = append(doc.Structs[0].Fields, Field{Name: "bad", Type: TypeRef{Name: "string"}, Tag: 0})
			},
			message: "uses non-positive tag 0",
		},
		{
			name: "enum removed",
			mutate: func(doc *Document) {
				doc.Enums = nil
			},
			message: "enum OrderStatus was removed or renamed",
		},
		{
			name: "enum value removed",
			mutate: func(doc *Document) {
				doc.Enums[0].Values = doc.Enums[0].Values[:1]
			},
			message: "enum OrderStatus value paid was removed or renamed",
		},
		{
			name: "enum number changed",
			mutate: func(doc *Document) {
				doc.Enums[0].Values[1].Value = 2
			},
			message: "enum OrderStatus value paid changed number",
		},
		{
			name: "receiver removed",
			mutate: func(doc *Document) {
				doc.Receivers = nil
			},
			message: "receiver CreateOrderReceiver was removed or renamed",
		},
		{
			name: "receiver accepts changed",
			mutate: func(doc *Document) {
				doc.Receivers[0].Accepts = "Order"
			},
			message: "receiver CreateOrderReceiver accepts changed",
		},
		{
			name: "receiver returns changed",
			mutate: func(doc *Document) {
				doc.Receivers[0].Returns = "Order"
			},
			message: "receiver CreateOrderReceiver returns changed",
		},
		{
			name: "receiver backend changed",
			mutate: func(doc *Document) {
				doc.Receivers[0].Backend = "pricing"
			},
			message: "receiver CreateOrderReceiver backend changed from orders to pricing",
		},
		{
			name: "cube removed",
			mutate: func(doc *Document) {
				doc.Cubes = doc.Cubes[1:]
			},
			message: "cube ValidateOrder was removed or renamed",
		},
		{
			name: "cube input changed",
			mutate: func(doc *Document) {
				doc.Cubes[0].Input = "Order"
			},
			message: "cube ValidateOrder input changed",
		},
		{
			name: "cube output changed",
			mutate: func(doc *Document) {
				doc.Cubes[0].Output = "Order"
			},
			message: "cube ValidateOrder output changed",
		},
		{
			name: "cube backend changed",
			mutate: func(doc *Document) {
				doc.Cubes[0].Backend = "pricing"
			},
			message: "cube ValidateOrder backend changed from orders to pricing",
		},
		{
			name: "task removed",
			mutate: func(doc *Document) {
				doc.Tasks = nil
			},
			message: "task ReviewOrder was removed or renamed",
		},
		{
			name: "task input changed",
			mutate: func(doc *Document) {
				doc.Tasks[0].Input = "Order"
			},
			message: "task ReviewOrder input changed",
		},
		{
			name: "task output changed",
			mutate: func(doc *Document) {
				doc.Tasks[0].Output = "OrderCreated"
			},
			message: "task ReviewOrder output changed",
		},
		{
			name: "task backend changed",
			mutate: func(doc *Document) {
				doc.Tasks[0].Backend = "pricing"
			},
			message: "task ReviewOrder backend changed from orders to pricing",
		},
		{
			name: "flow removed",
			mutate: func(doc *Document) {
				doc.Flows = nil
			},
			message: "flow CreateOrderFlow was removed or renamed",
		},
		{
			name: "flow receive changed",
			mutate: func(doc *Document) {
				doc.Flows[0].Receiver = "OtherReceiver"
			},
			message: "flow CreateOrderFlow receive changed",
		},
		{
			name: "flow step removed",
			mutate: func(doc *Document) {
				doc.Flows[0].Steps = []FlowStep{doc.Flows[0].Steps[0]}
			},
			message: "flow CreateOrderFlow step validate was removed or renamed",
		},
		{
			name: "flow step cube changed",
			mutate: func(doc *Document) {
				doc.Flows[0].Steps[1].Cube = "PriceOrder"
			},
			message: "flow CreateOrderFlow step validate changed cube",
		},
	}

	oldDoc := mustParseAndValidate(t, compatibilityBaseline)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			newDoc := mustParseAndValidate(t, compatibilityBaseline)
			tt.mutate(newDoc)

			err := CheckCompatibility(oldDoc, newDoc)
			if err == nil {
				t.Fatal("expected compatibility error")
			}
			if !strings.Contains(err.Error(), tt.message) {
				t.Fatalf("expected error to contain %q, got %q", tt.message, err.Error())
			}
		})
	}
}

func mustParseAndValidate(t *testing.T, raw string) *Document {
	t.Helper()
	doc, err := ParseBytes([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err != nil {
		t.Fatal(err)
	}
	return doc
}
