package orqcontract

import "testing"

func TestRewriteQualifiedReferences(t *testing.T) {
	doc := &Document{
		Aliases: []Alias{
			{Name: "CreateOrderInput", TargetType: TypeRef{Name: "steps.CreateOrder"}},
		},
		Structs: []Struct{{
			Kind: StructCommand,
			Name: "SubmitOrder",
			Fields: []Field{
				{Name: "payload", Type: TypeRef{Name: "steps.CreateOrder"}, Tag: 1},
			},
			Relations: []Relation{{
				Name:        "customer",
				Target:      TypeRef{Name: "steps.Customer"},
				LocalField:  "customer_id",
				RemoteType:  "steps.Customer",
				RemoteField: "id",
			}},
		}},
		Receivers: []Receiver{{
			Name:    "SubmitReceiver",
			Accepts: "steps.CreateOrder",
			Returns: "steps.OrderResult",
			Emits:   []string{"steps.OrderCreated"},
		}},
		Cubes: []Cube{{
			Name:   "ValidateOrder",
			Input:  "steps.CreateOrder",
			Output: "steps.OrderResult",
		}},
		Flows: []Flow{{
			Name:     "CreateOrderFlow",
			Receiver: "steps.SubmitReceiver",
			Returns:  "steps.OrderResult",
			Steps: []FlowStep{{
				Name: "validate_order",
				Kind: FlowStepKindService,
				Cube: "steps.ValidateOrder",
			}, {
				Name:     "receive_update",
				Kind:     FlowStepKindReceive,
				Receiver: "steps.StatusReceiver",
			}},
		}},
	}

	RewriteQualifiedReferences(doc, map[string]string{"steps": "shared"})

	if got := doc.Aliases[0].TargetType.Name; got != "shared.CreateOrder" {
		t.Fatalf("alias target = %q, want shared.CreateOrder", got)
	}
	if got := doc.Structs[0].Fields[0].Type.Name; got != "shared.CreateOrder" {
		t.Fatalf("field type = %q, want shared.CreateOrder", got)
	}
	if got := doc.Structs[0].Relations[0].Target.Name; got != "shared.Customer" {
		t.Fatalf("relation target = %q, want shared.Customer", got)
	}
	if got := doc.Structs[0].Relations[0].RemoteType; got != "shared.Customer" {
		t.Fatalf("relation remote type = %q, want shared.Customer", got)
	}
	if got := doc.Receivers[0].Accepts; got != "shared.CreateOrder" {
		t.Fatalf("receiver accepts = %q, want shared.CreateOrder", got)
	}
	if got := doc.Receivers[0].Returns; got != "shared.OrderResult" {
		t.Fatalf("receiver returns = %q, want shared.OrderResult", got)
	}
	if got := doc.Receivers[0].Emits[0]; got != "shared.OrderCreated" {
		t.Fatalf("receiver emits[0] = %q, want shared.OrderCreated", got)
	}
	if got := doc.Cubes[0].Input; got != "shared.CreateOrder" {
		t.Fatalf("cube input = %q, want shared.CreateOrder", got)
	}
	if got := doc.Cubes[0].Output; got != "shared.OrderResult" {
		t.Fatalf("cube output = %q, want shared.OrderResult", got)
	}
	if got := doc.Flows[0].Receiver; got != "shared.SubmitReceiver" {
		t.Fatalf("flow receiver = %q, want shared.SubmitReceiver", got)
	}
	if got := doc.Flows[0].Returns; got != "shared.OrderResult" {
		t.Fatalf("flow returns = %q, want shared.OrderResult", got)
	}
	if got := doc.Flows[0].Steps[0].Cube; got != "shared.ValidateOrder" {
		t.Fatalf("flow step cube = %q, want shared.ValidateOrder", got)
	}
	if got := doc.Flows[0].Steps[1].Receiver; got != "shared.StatusReceiver" {
		t.Fatalf("flow step receiver = %q, want shared.StatusReceiver", got)
	}
}
