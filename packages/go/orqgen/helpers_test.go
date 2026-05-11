package orqgen

import (
	"bytes"
	"strings"
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

func TestGeneratorHelperTypeMappings(t *testing.T) {
	doc := &orqcontract.Document{
		Aliases: []orqcontract.Alias{
			{Name: "UUID", TargetType: orqcontract.TypeRef{Name: "uuid"}},
			{Name: "Money", TargetType: orqcontract.TypeRef{Name: "decimal"}},
			{Name: "LoopA", TargetType: orqcontract.TypeRef{Name: "LoopB"}},
			{Name: "LoopB", TargetType: orqcontract.TypeRef{Name: "LoopA"}},
		},
		Structs: []orqcontract.Struct{{Name: "Order"}},
		Enums:   []orqcontract.Enum{{Name: "OrderStatus"}},
	}
	tests := []struct {
		name    string
		ref     orqcontract.TypeRef
		goType  string
		rpcType string
		toRPC   string
		fromRPC string
	}{
		{name: "uuid alias", ref: orqcontract.TypeRef{Name: "UUID"}, goType: "UUID", rpcType: "string", toRPC: "value.String()", fromRPC: "uuid.MustParse(value)"},
		{name: "decimal alias", ref: orqcontract.TypeRef{Name: "Money"}, goType: "Money", rpcType: "string", toRPC: "string(value)", fromRPC: "Money(value)"},
		{name: "struct", ref: orqcontract.TypeRef{Name: "Order"}, goType: "Order", rpcType: "*rpc.Order", toRPC: "toRPCOrder(value)", fromRPC: "fromRPCOrder(value)"},
		{name: "enum", ref: orqcontract.TypeRef{Name: "OrderStatus"}, goType: "OrderStatus", rpcType: "rpc.OrderStatus", toRPC: "rpc.OrderStatus(value)", fromRPC: "OrderStatus(value)"},
		{name: "int", ref: orqcontract.TypeRef{Name: "int"}, goType: "int", rpcType: "int64", toRPC: "int64(value)", fromRPC: "int(value)"},
		{name: "float32", ref: orqcontract.TypeRef{Name: "float32"}, goType: "float32", rpcType: "float32", toRPC: "float32(value)", fromRPC: "value"},
		{name: "bytes", ref: orqcontract.TypeRef{Name: "bytes"}, goType: "[]byte", rpcType: "[]byte", toRPC: "value", fromRPC: "value"},
		{name: "unknown", ref: orqcontract.TypeRef{Name: "External"}, goType: "External", rpcType: "*rpc.External", toRPC: "value", fromRPC: "External(value)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := goType(tt.ref); got != tt.goType {
				t.Fatalf("goType=%q, want %q", got, tt.goType)
			}
			if got := protoGoType(doc, tt.ref); got != tt.rpcType {
				t.Fatalf("protoGoType=%q, want %q", got, tt.rpcType)
			}
			if got := toRPCValueExpr(doc, tt.ref, "value"); got != tt.toRPC {
				t.Fatalf("toRPCValueExpr=%q, want %q", got, tt.toRPC)
			}
			if got := fromRPCValueExpr(doc, tt.ref, "value"); got != tt.fromRPC {
				t.Fatalf("fromRPCValueExpr=%q, want %q", got, tt.fromRPC)
			}
		})
	}
	if got := resolvedScalarName(doc, "LoopA"); got != "" {
		t.Fatalf("cyclic alias should not resolve to scalar, got %q", got)
	}
	repeated := orqcontract.TypeRef{Name: "Order", Repeated: true}
	if got := goType(repeated); got != "[]Order" {
		t.Fatalf("unexpected repeated Go type %q", got)
	}
	if got := protoGoType(doc, repeated); got != "[]*rpc.Order" {
		t.Fatalf("unexpected repeated RPC type %q", got)
	}
}

func TestGeneratorProtoRenderingHelpers(t *testing.T) {
	enum := orqcontract.Enum{
		Name:       "PaymentStatus",
		Deprecated: "Use OrderStatus",
		Values: []orqcontract.EnumValue{
			{Name: "paid", Value: 1, Deprecated: "Use completed"},
		},
	}
	var enumOut bytes.Buffer
	renderProtoEnum(&enumOut, enum)
	enumSource := enumOut.String()
	for _, want := range []string{
		"option deprecated = true;",
		"PAYMENT_STATUS_UNSPECIFIED = 0;",
		"PAYMENT_STATUS_PAID = 1 [deprecated = true];",
	} {
		if !strings.Contains(enumSource, want) {
			t.Fatalf("enum proto missing %q:\n%s", want, enumSource)
		}
	}

	doc := &orqcontract.Document{
		Aliases: []orqcontract.Alias{{Name: "UUID", TargetType: orqcontract.TypeRef{Name: "uuid"}}},
		Structs: []orqcontract.Struct{{Name: "LineItem"}},
	}
	message := orqcontract.Struct{
		Name:       "Order",
		Deprecated: "Use OrderV2",
		Fields: []orqcontract.Field{
			{Name: "customer_id", Tag: 1, Type: orqcontract.TypeRef{Name: "UUID"}, Deprecated: "Use account_id"},
			{Name: "items", Tag: 2, Type: orqcontract.TypeRef{Name: "LineItem", Repeated: true}},
		},
	}
	var messageOut bytes.Buffer
	renderProtoMessage(&messageOut, doc, message)
	messageSource := messageOut.String()
	for _, want := range []string{
		"option deprecated = true;",
		"string customer_id = 1 [json_name = \"customer_id\", deprecated = true];",
		"repeated LineItem items = 2 [json_name = \"items\"];",
	} {
		if !strings.Contains(messageSource, want) {
			t.Fatalf("message proto missing %q:\n%s", want, messageSource)
		}
	}
	if protoFieldName("customer-id") != "customer_id" || protoGoFieldName("customer-id") != "CustomerId" {
		t.Fatalf("unexpected proto field names")
	}
	if protoEnumPrefix("payment.status") != "PAYMENT_STATUS" || protoEnumPrefix("shared.ExternalStatus") != "SHARED_EXTERNAL_STATUS" || protoEnumValueName("partially-paid") != "PARTIALLY_PAID" {
		t.Fatalf("unexpected enum names")
	}
}

func TestGeneratorReceiverAndPackageHelpers(t *testing.T) {
	if got := receiverMethodName(orqcontract.Receiver{Name: "Receiver"}); got != "Receive" {
		t.Fatalf("unexpected empty receiver method name %q", got)
	}
	if got := receiverServiceName(&orqcontract.Document{Package: "v1"}); got != "OrqReceiverService" {
		t.Fatalf("unexpected fallback service name %q", got)
	}
	if !isVersionSegment("v10") || isVersionSegment("version1") || isVersionSegment("v1beta") {
		t.Fatalf("unexpected version segment detection")
	}
	if got := scalarType("decimal"); got != "string" {
		t.Fatalf("unexpected decimal Go type %q", got)
	}
	if got := protoScalarType("float64"); got != "double" {
		t.Fatalf("unexpected float64 proto type %q", got)
	}
	if got := protoScalarGoType("float32"); got != "float32" {
		t.Fatalf("unexpected float32 proto Go type %q", got)
	}
}
