package orqgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

func TestScalarAndAliasResolution(t *testing.T) {
	for name, want := range map[string]string{"uuid": "uuid.UUID", "string": "string", "bool": "bool", "int": "int", "int32": "int32", "int64": "int64", "uint": "uint", "uint32": "uint32", "uint64": "uint64", "float32": "float32", "float64": "float64", "decimal": "string", "bytes": "[]byte"} {
		if got := scalarType(name); got != want {
			t.Errorf("scalarType(%q)=%q want %q", name, got, want)
		}
	}
	if scalarType("Missing") != "" {
		t.Fatal("unknown scalar resolved")
	}
	if got := goType(orqcontract.TypeRef{Name: "bytes", Repeated: true}); got != "[][]byte" {
		t.Fatalf("repeated bytes=%q", got)
	}
	doc := &orqcontract.Document{Aliases: []orqcontract.Alias{{Name: "ID", TargetType: orqcontract.TypeRef{Name: "string"}}, {Name: "NestedID", TargetType: orqcontract.TypeRef{Name: "ID"}}, {Name: "UUID", TargetType: orqcontract.TypeRef{Name: "uuid"}}, {Name: "UUIDAgain", TargetType: orqcontract.TypeRef{Name: "UUID"}}, {Name: "LoopA", TargetType: orqcontract.TypeRef{Name: "LoopB"}}, {Name: "LoopB", TargetType: orqcontract.TypeRef{Name: "LoopA"}}}}
	for name, want := range map[string]string{"uuid": "uuid", "bool": "bool", "NestedID": "string", "UUIDAgain": "uuid", "Unknown": ""} {
		if got := resolvedScalarName(doc, name); got != want {
			t.Errorf("resolvedScalarName(%q)=%q want %q", name, got, want)
		}
	}
	if alias, ok := aliasByName(doc, "ID"); !ok || alias.TargetType.Name != "string" {
		t.Fatalf("alias lookup=%+v %t", alias, ok)
	}
	if _, ok := aliasByName(doc, "absent"); ok {
		t.Fatal("found absent alias")
	}
}

func TestRenderNativeGoAliasesEnumsAndDeprecatedStructs(t *testing.T) {
	doc := &orqcontract.Document{
		Aliases: []orqcontract.Alias{{Name: "OrderID", TargetType: orqcontract.TypeRef{Name: "string"}}, {Name: "CustomerID", TargetType: orqcontract.TypeRef{Name: "OrderID"}}, {Name: "UUID", TargetType: orqcontract.TypeRef{Name: "uuid"}}},
		Enums:   []orqcontract.Enum{{Name: "Status", Deprecated: "use State", Values: []orqcontract.EnumValue{{Name: "Ready", Value: 1, Deprecated: "renamed"}}}},
		Structs: []orqcontract.Struct{{Name: "Order", Kind: orqcontract.StructType, Deprecated: "use NewOrder", Fields: []orqcontract.Field{{Name: "id", Type: orqcontract.TypeRef{Name: "CustomerID"}, Tag: 1, Deprecated: "stable id"}, {Name: "tokens", Type: orqcontract.TypeRef{Name: "string", Repeated: true}, Tag: 2}, {Name: "request_id", Type: orqcontract.TypeRef{Name: "UUID"}, Tag: 3}}}},
	}
	source, err := renderNativeGo(doc, "contracts")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"type OrderID string", "type CustomerID OrderID", "type UUID = uuid.UUID", "type Status int32", "StatusReady Status = 1", "type Order struct", "Id        CustomerID", "Tokens    []string", "RequestId UUID", "Deprecated: use State", "Deprecated: stable id", "github.com/google/uuid"} {
		if !strings.Contains(string(source), want) {
			t.Errorf("missing %q:\n%s", want, source)
		}
	}
	if !usesUUIDScalar(doc) {
		t.Fatal("uuid alias not detected")
	}
	if !usesUUIDScalar(&orqcontract.Document{Structs: []orqcontract.Struct{{Fields: []orqcontract.Field{{Type: orqcontract.TypeRef{Name: "uuid"}}}}}}) {
		t.Fatal("uuid field not detected")
	}
	if usesUUIDScalar(&orqcontract.Document{Structs: []orqcontract.Struct{{Fields: []orqcontract.Field{{Type: orqcontract.TypeRef{Name: "string"}}}}}}) {
		t.Fatal("string field mistaken for uuid")
	}
}

func TestGenerateGoValidationAndPackagePaths(t *testing.T) {
	if err := GenerateGo(&orqcontract.Document{}, Options{OutDir: t.TempDir()}); err == nil {
		t.Fatal("invalid document accepted")
	}
	valid := &orqcontract.Document{Syntax: "orq/v1", Package: "demo.orders.v1", Options: map[string]string{"go_package": "example.com/orders;orders"}}
	if got := generatedPackage(valid); got != "orders" {
		t.Fatalf("package=%q", got)
	}
	if got, err := generatedGoPackagePath(valid); err != nil || got != "example.com/orders" {
		t.Fatalf("path=%q err=%v", got, err)
	}
	for _, raw := range []string{"", "orders"} {
		doc := *valid
		doc.Options = map[string]string{"go_package": raw}
		if _, err := generatedGoPackagePath(&doc); err == nil {
			t.Errorf("accepted go_package %q", raw)
		}
	}
	if got := generatedPackage(&orqcontract.Document{Package: "demo.orders"}); got != "orders" {
		t.Fatalf("fallback package=%q", got)
	}
	if got := generatedPackage(&orqcontract.Document{Options: map[string]string{"go_package": "orders"}}); got != "orders" {
		t.Fatalf("unqualified generated package=%q", got)
	}
	valid.Options = map[string]string{"go_package": "example.com/orders;orders"}
	badOut := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(badOut, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := GenerateGo(valid, Options{OutDir: badOut}); err == nil {
		t.Fatal("file used as output directory unexpectedly succeeded")
	}
}
