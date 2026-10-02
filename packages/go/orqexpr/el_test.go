package orqexpr

import (
	"encoding/json"
	"testing"
)

func TestELScalarCoercion(t *testing.T) {
	vars := map[string]any{"flag": "true", "off": "false", "amount": "12.5", "decimal": 0.1, "large": json.Number("9007199254740993")}
	for _, expr := range []string{
		`flag == true`, `off == false`, `!off`, `flag and not off`,
		`amount > 12`, `amount == 12.5`, `decimal == 0.1`,
		`large > 9007199254740992`, `'b' > 'a'`,
		`execution.getVariable('missing') == null`,
		`not execution.hasVariable('missing')`,
		`true || missing`, `not (null > 1)`, `null <= null`,
		`'' == 0`, `'FALSE' == false`,
	} {
		t.Run(expr, func(t *testing.T) {
			v, err := EvaluateConditionEL(expr, vars)
			if err != nil || !v {
				t.Fatalf("got %v, %v", v, err)
			}
		})
	}
	for _, expr := range []string{`missing == null`, `1 == true`, `1 < 'invalid'`, `true && 1`, `not 1`, `flag`, `false && (`} {
		if _, err := EvaluateConditionEL(expr, vars); err == nil {
			t.Errorf("%q must fail", expr)
		}
	}
	if got, err := Evaluate(`flag == true`, vars); err != nil || got != false {
		t.Fatalf("strict mode changed: %v, %v", got, err)
	}
	if got, err := Evaluate(`decimal == 0.1`, vars); err != nil || got != true {
		t.Fatalf("decimal round trip: %v, %v", got, err)
	}
}

func TestELComplexAndNullComparisons(t *testing.T) {
	vars := map[string]any{"obj": map[string]any{"a": 1}}
	for _, expr := range []string{`obj == 'x'`, `obj == true`, `obj > obj`, `obj <= 'a'`} {
		if _, err := EvaluateEL(expr, vars); err == nil {
			t.Errorf("%q must reject coercion", expr)
		}
	}
	for _, expr := range []string{`null != false`, `null == null`, `obj == obj`, `'x' != 'y'`, `'a' <= 'b'`, `2 >= '2'`, `null >= null`} {
		if got, err := EvaluateConditionEL(expr, vars); err != nil || !got {
			t.Errorf("%q: %v, %v", expr, got, err)
		}
	}
}
