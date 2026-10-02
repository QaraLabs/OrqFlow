package orqexpr

import (
	"math"
	"testing"
)

func TestLexerMalformedEscapesAndNumberKinds(t *testing.T) {
	for _, expr := range []string{`"\x"`, `"\u12"`, `"\uZZZZ"`, `"\uD800"`, `"\uDC00"`, `"\uD800\u0041"`, `"abc\`, `1e+`, `1..2`} {
		if err := Validate(expr); err == nil {
			t.Errorf("Validate(%q) unexpectedly succeeded", expr)
		}
	}
	for _, v := range []any{uint(2), uint8(3), uint16(4), uint32(5), uint64(math.MaxUint64), int8(-1), int16(-2), int32(-3), float32(1.25), math.NaN(), math.Inf(1), complex(1, 2), []int{1}} {
		if _, ok := number(v); ok {
			if _, err := Evaluate("1 == 1", nil); err != nil {
				t.Fatal(err)
			}
		}
		_, _ = number(v)
	}
}

func TestInternalErrorBranchesAndELScalarEdges(t *testing.T) {
	if _, err := (call{name: "execution.getVariable", arg: "missing"}).eval(evaluation{variables: map[string]any{}, el: true}); err != nil {
		t.Fatalf("EL missing variable should be null: %v", err)
	}
	if _, err := (binary{op: "?", l: literal{1}, r: literal{2}}).eval(evaluation{}); err == nil {
		t.Fatal("unknown operator should fail")
	}
	if _, err := (binary{op: "&&", l: literal{1}, r: literal{true}}).eval(evaluation{}); err == nil {
		t.Fatal("strict logical operator should reject non-bool")
	}
	if _, err := (binary{op: "||", l: literal{false}, r: literal{1}}).eval(evaluation{}); err == nil {
		t.Fatal("strict logical operator should reject non-bool right side")
	}
	if _, err := (unary{op: "!", x: literal{"not a bool"}}).eval(evaluation{}); err == nil {
		t.Fatal("unary not should reject non-bool")
	}
	if _, ok := lookup(map[string]any{"a": 1}, []string{"a", "b"}); ok {
		t.Fatal("lookup should reject descent through a scalar")
	}
	if _, ok := lookup(nil, nil); !ok {
		t.Fatal("empty path should resolve to root value")
	}
	if _, err := EvaluateConditionEL(`null`, nil); err == nil {
		t.Fatal("null is not a condition boolean")
	}
	if got, ok := scalarString(false); !ok || got != "false" {
		t.Fatalf("scalar bool: %q %v", got, ok)
	}
	if _, ok := scalarString(map[string]any{}); ok {
		t.Fatal("maps are not scalar strings")
	}
	if _, err := compareEL("<", "x", map[string]any{}); err == nil {
		t.Fatal("complex value must not coerce to string")
	}
	if _, ok := boolean(nil, true); !ok {
		t.Fatal("EL null converts to false")
	}
	if _, ok := boolean("TRUE", true); !ok {
		t.Fatal("EL strings convert to booleans")
	}
	if _, ok := boolean("TRUE", false); ok {
		t.Fatal("strict strings are not booleans")
	}
	if _, err := compareEL(">", map[string]any{}, map[string]any{}); err == nil {
		t.Fatal("non-equality object comparison should fail")
	}
	if _, err := compareEL("!=", true, map[string]any{}); err == nil {
		t.Fatal("boolean mismatch should fail")
	}
	if _, err := (binary{op: "==", l: path{parts: []string{"no"}, original: "no"}, r: literal{true}}).eval(evaluation{}); err == nil {
		t.Fatal("left operand error must propagate")
	}
	if _, err := (binary{op: "==", l: literal{true}, r: path{parts: []string{"no"}, original: "no"}}).eval(evaluation{}); err == nil {
		t.Fatal("right operand error must propagate")
	}
	if _, err := (unary{op: "!", x: path{parts: []string{"no"}, original: "no"}}).eval(evaluation{}); err == nil {
		t.Fatal("unary child error must propagate")
	}
	p := parser{t: []token{{k: "unexpected", s: "?"}}}
	if _, err := p.parsePrimary(); err == nil {
		t.Fatal("unknown primary token should fail")
	}
	p = parser{t: []token{{k: "word", s: "execution.getVariable"}}}
	if _, err := p.parsePrimary(); err == nil {
		t.Fatal("method call without parenthesis should fail")
	}
	p = parser{t: []token{{k: "word", s: "execution.getVariable"}, {k: "(", s: "("}, {k: "word", s: "x"}}}
	if _, err := p.parsePrimary(); err == nil {
		t.Fatal("method call with non-string arg should fail")
	}
	p = parser{t: []token{{k: "word", s: "execution.getVariable"}, {k: "(", s: "("}, {k: "value", s: "x"}}}
	if _, err := p.parsePrimary(); err == nil {
		t.Fatal("method call missing close should fail")
	}
	paths, err := ReferencedPaths(`true || x || x || execution.hasVariable('x')`)
	if err != nil || len(paths) != 1 || paths[0] != "x" {
		t.Fatalf("deduplicated references: %v, %v", paths, err)
	}
	if paths, err := ReferencedPaths(`true`); err != nil || len(paths) != 0 {
		t.Fatalf("literal references: %v, %v", paths, err)
	}
}
