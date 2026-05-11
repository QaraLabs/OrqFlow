package orqcontract

import "testing"

func TestNameHelpers(t *testing.T) {
	tests := []struct {
		name       string
		exported   string
		unexported string
		pkg        string
		kebab      string
	}{
		{name: "create_order", exported: "CreateOrder", unexported: "createOrder", pkg: "createorder", kebab: "create-order"},
		{name: "demo.orders/v1", exported: "DemoOrdersV1", unexported: "demoOrdersV1", pkg: "demoordersv1", kebab: "demo-orders-v1"},
		{name: "shared.ExternalReceiver", exported: "SharedExternalReceiver", unexported: "sharedExternalReceiver", pkg: "sharedexternalreceiver", kebab: "shared-external-receiver"},
		{name: "HTTP/API.Validate_Order", exported: "HTTPAPIValidateOrder", unexported: "hTTPAPIValidateOrder", pkg: "httpapivalidateorder", kebab: "h-t-t-p-a-p-i-validate-order"},
		{name: "  ", exported: "", unexported: "", pkg: "contract", kebab: ""},
		{name: "---", exported: "---", unexported: "---", pkg: "contract", kebab: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ExportName(tt.name); got != tt.exported {
				t.Fatalf("ExportName=%q, want %q", got, tt.exported)
			}
			if got := UnexportName(tt.name); got != tt.unexported {
				t.Fatalf("UnexportName=%q, want %q", got, tt.unexported)
			}
			if got := PackageName(tt.name); got != tt.pkg {
				t.Fatalf("PackageName=%q, want %q", got, tt.pkg)
			}
			if got := KebabName(tt.name); got != tt.kebab {
				t.Fatalf("KebabName=%q, want %q", got, tt.kebab)
			}
		})
	}
}

func TestSplitQualifiedName(t *testing.T) {
	alias, symbol, ok := SplitQualifiedName("shared.ExternalReceiver")
	if !ok || alias != "shared" || symbol != "ExternalReceiver" {
		t.Fatalf("SplitQualifiedName() = %q, %q, %v", alias, symbol, ok)
	}
	for _, name := range []string{"ExternalReceiver", ".ExternalReceiver", "shared."} {
		if _, _, ok := SplitQualifiedName(name); ok {
			t.Fatalf("SplitQualifiedName(%q) unexpectedly succeeded", name)
		}
	}
}
