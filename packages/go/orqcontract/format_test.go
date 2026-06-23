package orqcontract

import (
	"strings"
	"testing"
)

func TestFormatDocumentRoundTrip(t *testing.T) {
	source := strings.TrimSpace(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo/ordersv1;ordersv1";

import "./cubes.orq" steps;

backends {
  orders = legacy_order, order @default;
  pricing;
}

type Money = decimal;

command CreateOrder {
  customer_id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
  returns CreateOrder;
  backend = orders;
  idempotency_key = customer_id;
  timeout = 5s;
}

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;
  backend = orders;
  error ValidationError;
  on_error ValidationError -> reject;
  on_fail -> reject;
  retry {
    max_attempts = 3;
    backoff = 5s;
  }
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate_order;
  call validate_order ValidateOrder color blue -> done note "Ship it";
  end ok done;
  returns start.output;
}

layout CreateOrderFlow {
  block start at 0,0;
  block validate-order at 520,0;
  block done at 1040,0;
}`) + "\n"

	doc, err := ParseBytes([]byte(source))
	if err != nil {
		t.Fatalf("ParseBytes() error = %v", err)
	}

	formatted, err := FormatDocument(doc)
	if err != nil {
		t.Fatalf("FormatDocument() error = %v", err)
	}

	parsedAgain, err := ParseBytes(formatted)
	if err != nil {
		t.Fatalf("ParseBytes(formatted) error = %v\n%s", err, string(formatted))
	}
	if err := Validate(parsedAgain); err != nil {
		t.Fatalf("Validate(formatted) error = %v\n%s", err, string(formatted))
	}
	if got, want := string(formatted), "import \"./cubes.orq\" steps;"; !strings.Contains(got, want) {
		t.Fatalf("formatted contract missing import alias line %q:\n%s", want, got)
	}
}

func TestFormatDocumentSortsOptions(t *testing.T) {
	doc := &Document{
		Syntax:  "orq/v1",
		Package: "demo.orders.v1",
		Options: map[string]string{
			"zeta":  "2",
			"alpha": "1",
		},
	}

	formatted, err := FormatDocument(doc)
	if err != nil {
		t.Fatal(err)
	}

	got := string(formatted)
	alpha := strings.Index(got, `option alpha = "1";`)
	zeta := strings.Index(got, `option zeta = "2";`)
	if alpha == -1 || zeta == -1 || alpha >= zeta {
		t.Fatalf("FormatDocument() did not sort options:\n%s", got)
	}
}
