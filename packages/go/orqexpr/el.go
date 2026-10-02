package orqexpr

import (
	"fmt"
	"math/big"
	"strings"
)

// EvaluateEL evaluates the supported expression subset with Unified EL scalar
// coercion. BPMN string mappings therefore compare correctly to boolean and
// numeric literals. This does not enable Java methods, scripts, or host access.
func EvaluateEL(expr string, vars map[string]any) (any, error) {
	n, err := parse(expr)
	if err != nil {
		return nil, err
	}
	return n.eval(evaluation{variables: vars, el: true})
}

// EvaluateConditionEL requires a Boolean result, as BPMN sequence flows do.
func EvaluateConditionEL(expr string, vars map[string]any) (bool, error) {
	v, err := EvaluateEL(expr, vars)
	if err != nil {
		return false, err
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("condition must evaluate to boolean")
	}
	return b, nil
}

func boolean(v any, el bool) (bool, bool) {
	if b, ok := v.(bool); ok {
		return b, true
	}
	if el {
		if v == nil {
			return false, true
		}
		if s, ok := v.(string); ok {
			return strings.EqualFold(s, "true"), true
		}
	}
	return false, false
}

func numberEL(v any) (*big.Rat, bool) {
	if s, ok := v.(string); ok {
		if s == "" {
			return new(big.Rat), true
		}
		return new(big.Rat).SetString(s)
	}
	return number(v)
}

func compareEL(op string, a, b any) (bool, error) {
	isEquality := op == "==" || op == "!="
	if a == nil || b == nil {
		eq := a == nil && b == nil
		switch op {
		case "==", "<=", ">=":
			return eq, nil
		case "!=":
			return !eq, nil
		default:
			return false, nil
		}
	}
	var c int
	_, aNumber := number(a)
	_, bNumber := number(b)
	_, aBool := a.(bool)
	_, bBool := b.(bool)
	_, aString := a.(string)
	_, bString := b.(string)
	switch {
	case aNumber || bNumber:
		x, xOK := numberEL(a)
		y, yOK := numberEL(b)
		if !xOK || !yOK {
			return false, fmt.Errorf("operator %s cannot coerce operands to numbers", op)
		}
		c = x.Cmp(y)
	case isEquality && (aBool || bBool):
		x, xOK := boolean(a, true)
		y, yOK := boolean(b, true)
		if !xOK || !yOK {
			return false, fmt.Errorf("operator %s cannot coerce operands to booleans", op)
		}
		if x != y {
			c = 1
		}
	case aString || bString:
		// The public value domain is JSON. Complex objects have no stable Java
		// toString equivalent and are intentionally rejected.
		x, xOK := scalarString(a)
		y, yOK := scalarString(b)
		if !xOK || !yOK {
			return false, fmt.Errorf("operator %s requires scalar operands", op)
		}
		c = strings.Compare(x, y)
	case isEquality:
		if !equal(a, b) {
			c = 1
		}
	default:
		return false, fmt.Errorf("operator %s requires comparable operands", op)
	}
	switch op {
	case "==":
		return c == 0, nil
	case "!=":
		return c != 0, nil
	case "<":
		return c < 0, nil
	case "<=":
		return c <= 0, nil
	case ">":
		return c > 0, nil
	default:
		return c >= 0, nil
	}
}

func scalarString(v any) (string, bool) {
	switch v := v.(type) {
	case string:
		return v, true
	case bool:
		return fmt.Sprint(v), true
	}
	return "", false
}
