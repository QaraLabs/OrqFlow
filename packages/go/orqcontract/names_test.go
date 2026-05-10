package orqcontract

import "testing"

func TestNameHelpers(t *testing.T) {
	tests := []struct {
		name       string
		exported   string
		unexported string
		pkg        string
	}{
		{name: "create_order", exported: "CreateOrder", unexported: "createOrder", pkg: "createorder"},
		{name: "demo.orders/v1", exported: "DemoOrdersV1", unexported: "demoOrdersV1", pkg: "demoordersv1"},
		{name: "  ", exported: "", unexported: "", pkg: "contract"},
		{name: "---", exported: "---", unexported: "---", pkg: "contract"},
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
		})
	}
}
