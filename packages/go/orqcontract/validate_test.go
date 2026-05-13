package orqcontract

import (
	"strings"
	"testing"
)

func TestValidateAllowsQualifiedImportReferences(t *testing.T) {
	doc, err := ParseBytes([]byte(`syntax = "orq/v1";
package root.v1;
import "shared.orq" shared;

command LocalCommand {
  id: string = 1;
  external: shared.ExternalCommand = 2;
}

receiver LocalReceiver {
  accepts LocalCommand;
  returns shared.ExternalEvent;
}

cube LocalCube {
  input shared.ExternalCommand;
  output shared.ExternalEvent;
}

flow LocalFlow {
  receive LocalReceiver;
  step imported = shared.ExternalCube;
  receive ack = shared.ExternalReceiver;
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRejectsInvalidTypes(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		wantErr string
	}{
		{
			name: "unknown field type",
			source: `syntax = "orq/v1";
package demo.v1;

command CreateOrder {
  customer: MissingType = 1;
}
`,
			wantErr: "CreateOrder.customer: unknown type MissingType",
		},
		{
			name: "unknown relation target",
			source: `syntax = "orq/v1";
package demo.v1;

entity Order {
  customer_id: string = 1;
  relation customer: MissingCustomer by customer_id -> MissingCustomer.id;
}
`,
			wantErr: "relation Order.customer: unknown type MissingCustomer",
		},
		{
			name: "unknown receiver accepts",
			source: `syntax = "orq/v1";
package demo.v1;

receiver CreateOrderReceiver {
  accepts MissingCommand;
}
`,
			wantErr: "receiver CreateOrderReceiver accepts: unknown type MissingCommand",
		},
		{
			name: "unknown cube output",
			source: `syntax = "orq/v1";
package demo.v1;

command CreateOrder {
  id: string = 1;
}

cube ValidateOrder {
  input CreateOrder;
  output MissingOutput;
}
`,
			wantErr: "cube ValidateOrder output: unknown type MissingOutput",
		},
		{
			name: "unknown import alias",
			source: `syntax = "orq/v1";
package demo.v1;
import "shared.orq" shared;

command CreateOrder {
  external: other.ExternalCommand = 1;
}
`,
			wantErr: "CreateOrder.external: unknown type other.ExternalCommand",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := ParseBytes([]byte(tt.source))
			if err != nil {
				t.Fatal(err)
			}
			err = Validate(doc)
			if err == nil {
				t.Fatal("expected validation error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Validate() error = %q, want substring %q", err, tt.wantErr)
			}
		})
	}
}

func TestValidateRejectsImportAndFlowShapeErrors(t *testing.T) {
	tests := []struct {
		name    string
		doc     *Document
		wantErr string
	}{
		{
			name: "duplicate import alias",
			doc: &Document{
				Syntax:  "orq/v1",
				Package: "demo.v1",
				Imports: []Import{
					{Path: "a.orq", Alias: "shared"},
					{Path: "b.orq", Alias: "shared"},
				},
			},
			wantErr: "import alias shared is declared more than once",
		},
		{
			name: "unsupported flow step kind",
			doc: &Document{
				Syntax:    "orq/v1",
				Package:   "demo.v1",
				Structs:   []Struct{{Kind: StructCommand, Name: "CreateOrder", Fields: []Field{{Name: "id", Type: TypeRef{Name: "string"}, Tag: 1}}}},
				Receivers: []Receiver{{Name: "CreateOrderReceiver", Accepts: "CreateOrder"}},
				Flows:     []Flow{{Name: "CreateOrderFlow", Receiver: "CreateOrderReceiver", Steps: []FlowStep{{Name: "custom", Kind: "custom"}}}},
			},
			wantErr: "flow CreateOrderFlow step custom has unsupported kind custom",
		},
		{
			name: "cube retry attempts",
			doc: &Document{
				Syntax:  "orq/v1",
				Package: "demo.v1",
				Structs: []Struct{{Kind: StructCommand, Name: "CreateOrder", Fields: []Field{{Name: "id", Type: TypeRef{Name: "string"}, Tag: 1}}}},
				Cubes:   []Cube{{Name: "ValidateOrder", Input: "CreateOrder", Output: "CreateOrder", Retry: &RetryPolicy{MaxAttempts: 0}}},
			},
			wantErr: "cube ValidateOrder retry max_attempts must be at least 1",
		},
		{
			name: "invalid receiver backend",
			doc: &Document{
				Syntax:    "orq/v1",
				Package:   "demo.v1",
				Structs:   []Struct{{Kind: StructCommand, Name: "CreateOrder", Fields: []Field{{Name: "id", Type: TypeRef{Name: "string"}, Tag: 1}}}},
				Receivers: []Receiver{{Name: "CreateOrderReceiver", Accepts: "CreateOrder", Backend: "orders api"}},
			},
			wantErr: `receiver CreateOrderReceiver backend: backend name "orders api" contains invalid character`,
		},
		{
			name: "invalid cube backend",
			doc: &Document{
				Syntax:  "orq/v1",
				Package: "demo.v1",
				Structs: []Struct{{Kind: StructCommand, Name: "CreateOrder", Fields: []Field{{Name: "id", Type: TypeRef{Name: "string"}, Tag: 1}}}},
				Cubes:   []Cube{{Name: "ValidateOrder", Input: "CreateOrder", Output: "CreateOrder", Backend: "risk/api"}},
			},
			wantErr: `cube ValidateOrder backend: backend name "risk/api" contains invalid character`,
		},
		{
			name: "invalid cube error name",
			doc: &Document{
				Syntax:  "orq/v1",
				Package: "demo.v1",
				Structs: []Struct{{Kind: StructCommand, Name: "CreateOrder", Fields: []Field{{Name: "id", Type: TypeRef{Name: "string"}, Tag: 1}}}},
				Cubes:   []Cube{{Name: "ValidateOrder", Input: "CreateOrder", Output: "CreateOrder", Errors: []string{"404"}}},
			},
			wantErr: "cube ValidateOrder declares invalid error 404",
		},
		{
			name: "loop route without role",
			doc: &Document{
				Syntax:    "orq/v1",
				Package:   "demo.v1",
				Structs:   []Struct{{Kind: StructCommand, Name: "CreateOrder", Fields: []Field{{Name: "status", Type: TypeRef{Name: "string"}, Tag: 1}}}},
				Receivers: []Receiver{{Name: "CreateOrderReceiver", Accepts: "CreateOrder"}},
				Flows: []Flow{{Name: "CreateOrderFlow", Receiver: "CreateOrderReceiver", Steps: []FlowStep{
					{Name: "reprice", Kind: FlowStepKindLoopGateway, Routes: []FlowRoute{{Target: "price", Condition: `status == "retry"`}, {Target: "done", Role: FlowRouteRoleExit, IsDefault: true}}},
				}}},
			},
			wantErr: "loop reprice route to price must be repeat or exit",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Validate(tt.doc)
			if err == nil {
				t.Fatal("expected validation error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Validate() error = %q, want substring %q", err, tt.wantErr)
			}
		})
	}
}

func TestValidateBackendsBlock(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		wantErr string
	}{
		{
			name: "receiver backend without backends block",
			source: `syntax = "orq/v1";
package demo.v1;

command CreateOrder {
  id: string = 1;
}

receiver CreateOrderReceiver {
  backend = orders;
  accepts CreateOrder;
}
`,
			wantErr: "receiver CreateOrderReceiver backend: backend orders is declared but no backends block exists",
		},
		{
			name: "cube backend missing from backends block",
			source: `syntax = "orq/v1";
package demo.v1;

backends {
  orders @default;
}

command CreateOrder {
  id: string = 1;
}

cube ValidateOrder {
  backend = risk;
  input CreateOrder;
  output CreateOrder;
}
`,
			wantErr: "cube ValidateOrder backend: backend risk is not declared in backends",
		},
		{
			name: "invalid backends value",
			source: `syntax = "orq/v1";
package demo.v1;

backends {
  orders_api;
  risk/api;
}
`,
			wantErr: `backend risk/api: backend name "risk/api" contains invalid character`,
		},
		{
			name: "multiple backends without default",
			source: `syntax = "orq/v1";
package demo.v1;

backends {
  orders;
  pricing;
}
`,
			wantErr: "backends block with multiple entries must declare exactly one @default backend",
		},
		{
			name: "duplicate backend source alias",
			source: `syntax = "orq/v1";
package demo.v1;

backends {
  orders = order @default;
  fulfillment = order;
}
`,
			wantErr: "backends maps source backend order more than once",
		},
		{
			name: "duplicate source alias in one backend",
			source: `syntax = "orq/v1";
package demo.v1;

backends {
  orders = order, order @default;
}
`,
			wantErr: "backend orders repeats source alias order",
		},
		{
			name: "backends after contract declarations",
			source: `syntax = "orq/v1";
package demo.v1;

command CreateOrder {
  id: string = 1;
}

backends {
  orders @default;
}
`,
			wantErr: "backends must be declared before contract declarations",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := ParseBytes([]byte(tt.source))
			if err != nil {
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("ParseBytes() error = %q, want substring %q", err, tt.wantErr)
				}
				return
			}
			err = Validate(doc)
			if err == nil {
				t.Fatal("expected validation error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Validate() error = %q, want substring %q", err, tt.wantErr)
			}
		})
	}
}

func TestValidateRejectsBranchRouteShapeErrors(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		wantErr string
	}{
		{
			name: "if without default",
			source: `syntax = "orq/v1"
package demo.v1

command CreateOrder {
  customer_id: string = 1
}

receiver CreateOrderReceiver {
  accepts CreateOrder
}

flow CreateOrderFlow {
  receive CreateOrderReceiver
  if finish_route when customer_id != "" {
    -> done
  }
  finish done
}
`,
			wantErr: "gateway finish_route must define exactly one default route",
		},
		{
			name: "exclusive route without condition",
			source: `syntax = "orq/v1"
package demo.v1

command CreateOrder {
  customer_id: string = 1
}

receiver CreateOrderReceiver {
  accepts CreateOrder
}

flow CreateOrderFlow {
  receive CreateOrderReceiver
  exclusive route_order {
    -> done
    default -> reject
  }
  finish done
  kill reject
}
`,
			wantErr: "gateway route_order has a non-default route to done without condition",
		},
		{
			name: "loop without exit",
			source: `syntax = "orq/v1"
package demo.v1

command CreateOrder {
  status: string = 1
}

receiver CreateOrderReceiver {
  accepts CreateOrder
}

flow CreateOrderFlow {
  receive CreateOrderReceiver
  loop reprice {
    repeat when status == "retry" -> price
    repeat default -> done
  }
  task price -> reprice
  finish done
}
`,
			wantErr: "loop reprice must define at least one exit route",
		},
		{
			name: "parallel single route",
			source: `syntax = "orq/v1"
package demo.v1

command CreateOrder {
  customer_id: string = 1
}

receiver CreateOrderReceiver {
  accepts CreateOrder
}

flow CreateOrderFlow {
  receive CreateOrderReceiver
  parallel notify {
    -> audit
  }
  task audit -> done
  finish done
}
`,
			wantErr: "parallel notify must define at least two routes",
		},
		{
			name: "parallel conditional route",
			source: `syntax = "orq/v1"
package demo.v1

command CreateOrder {
  customer_id: string = 1
}

receiver CreateOrderReceiver {
  accepts CreateOrder
}

flow CreateOrderFlow {
  receive CreateOrderReceiver
  parallel notify {
    when customer_id != "" -> audit
    -> email
  }
  task audit -> done
  task email -> done
  finish done
}
`,
			wantErr: "parallel notify route to audit must use an unconditional arrow route",
		},
		{
			name: "inclusive without default",
			source: `syntax = "orq/v1"
package demo.v1

command CreateOrder {
  customer_id: string = 1
}

receiver CreateOrderReceiver {
  accepts CreateOrder
}

flow CreateOrderFlow {
  receive CreateOrderReceiver
  inclusive notify {
    when customer_id != "" -> audit
  }
  task audit -> done
  finish done
}
`,
			wantErr: "inclusive notify must define exactly one default route",
		},
		{
			name: "inclusive route without condition",
			source: `syntax = "orq/v1"
package demo.v1

command CreateOrder {
  customer_id: string = 1
}

receiver CreateOrderReceiver {
  accepts CreateOrder
}

flow CreateOrderFlow {
  receive CreateOrderReceiver
  inclusive notify {
    -> audit
    default -> skip
  }
  task audit -> done
  kill skip
  finish done
}
`,
			wantErr: "inclusive notify has a non-default route to audit without condition",
		},
		{
			name: "inclusive duplicate route target",
			source: `syntax = "orq/v1"
package demo.v1

command CreateOrder {
  customer_id: string = 1
}

receiver CreateOrderReceiver {
  accepts CreateOrder
}

flow CreateOrderFlow {
  receive CreateOrderReceiver
  inclusive notify {
    when customer_id != "" -> audit
    default -> audit
  }
  task audit -> done
  finish done
}
`,
			wantErr: "inclusive notify repeats route target audit",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := ParseBytes([]byte(tt.source))
			if err != nil {
				t.Fatal(err)
			}
			err = Validate(doc)
			if err == nil {
				t.Fatal("expected validation error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Validate() error = %q, want substring %q", err, tt.wantErr)
			}
		})
	}
}
