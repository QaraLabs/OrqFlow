package orqexpr

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEvaluate(t *testing.T) {
	vars := map[string]any{"enabled": true, "customer": map[string]any{"tier": "gold", "vip": true}, "count": int64(2), "amount": json.Number("9007199254740993")}
	cases := []struct {
		expr string
		want any
	}{
		{`${enabled and customer.vip}`, true},
		{`not false && !false`, true},
		{`customer.tier eq 'gold'`, true},
		{`customer.tier ne "silver"`, true},
		{`amount > 9007199254740992`, true},
		{`2 == 2.0`, true},
		{`true == "true"`, false},
		{`null == null`, true},
		{`execution.getVariable('enabled')`, true},
		{`execution.hasVariable('customer.tier')`, true},
		{`execution.hasVariable('absent')`, false},
		{`'a\'b\n' == "a'b\n"`, true},
		{`"\u0041" == 'A'`, true},
		{`"\uD83D\uDE00" == '😀'`, true},
	}
	for _, tc := range cases {
		t.Run(tc.expr, func(t *testing.T) {
			got, err := Evaluate(tc.expr, vars)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got %#v want %#v", got, tc.want)
			}
		})
	}
}

func TestShortCircuitStillValidatesSyntax(t *testing.T) {
	vars := map[string]any{}
	cases := []struct {
		expr string
		want bool
	}{{`false && missing.path`, false}, {`true || missing.path`, true}, {`false and execution.getVariable('missing') == 1`, false}}
	for _, tc := range cases {
		got, err := EvaluateCondition(tc.expr, vars)
		if err != nil || got != tc.want {
			t.Fatalf("%q got %v, %v", tc.expr, got, err)
		}
	}
	for _, expr := range []string{`false && (`, `true || missing ==`, `false && @`} {
		if _, err := Evaluate(expr, vars); err == nil {
			t.Fatalf("%q should fail parsing", expr)
		}
	}
}

func TestErrorsAndStrictTypes(t *testing.T) {
	exprs := []string{"", "${true", "true}", "a = b", "a & b", "a | b", `"unfinished`, "(true", "true false", "1 < 'x'", "true && 1", "1 < 2 < 3", `execution.getVariable(1)`, `execution.hasVariable('x'`, "a..b", "01e+"}
	for _, expr := range exprs {
		_, err := Evaluate(expr, map[string]any{"a": 1, "b": 1})
		if err == nil {
			t.Errorf("%q expected an error", expr)
		}
	}
	_, err := EvaluateCondition(`missing.x`, nil)
	if err == nil || !strings.HasPrefix(err.Error(), "unknown path ") {
		t.Fatalf("expected unknown path error, got %v", err)
	}
	if _, err := Evaluate(`1 == true`, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := EvaluateCondition(`'yes'`, nil); err == nil {
		t.Fatal("expected non-boolean result error")
	}
}

func TestValidateAndRepeatability(t *testing.T) {
	expr := `${(count >= 2 and customer.tier eq "gold") or false}`
	if err := Validate(expr); err != nil {
		t.Fatal(err)
	}
	vars := map[string]any{"count": 2, "customer": map[string]any{"tier": "gold"}}
	for i := 0; i < 1000; i++ {
		value, err := Evaluate(expr, vars)
		if err != nil || value != true {
			t.Fatalf("iteration %d: %v %v", i, value, err)
		}
	}
}

func FuzzValidate(f *testing.F) {
	for _, seed := range []string{`true`, `${x != null}`, `false && missing`, `execution.hasVariable('x')`, `a = b`, `"x\"y" == 'x"y'`, `a & b`, `(`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) { _ = Validate(s) })
}

func TestReferencedPaths(t *testing.T) {
	got, err := ReferencedPaths(`a.x == execution.getVariable('a.x') || execution.hasVariable('b')`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a.x", "b"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}
