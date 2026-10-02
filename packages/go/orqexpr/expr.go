// Package orqexpr evaluates the deliberately small expression language used by
// workflow conditions and assignment mappings. It never executes host code.
package orqexpr

import (
	"encoding/json"
	"fmt"
	"math/big"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf16"
)

type evaluation struct {
	variables map[string]any
	el        bool
}

type node interface {
	eval(evaluation) (any, error)
}
type literal struct{ v any }

func (n literal) eval(_ evaluation) (any, error) { return n.v, nil }

type path struct {
	parts    []string
	original string
}

func (n path) eval(vars evaluation) (any, error) {
	v, ok := lookup(vars.variables, n.parts)
	if !ok {
		return nil, fmt.Errorf("unknown path %q", n.original)
	}
	return v, nil
}

type call struct {
	name string
	arg  string
}

func (n call) eval(vars evaluation) (any, error) {
	v, ok := lookup(vars.variables, strings.Split(n.arg, "."))
	if n.name == "execution.hasVariable" {
		return ok, nil
	}
	if !ok && !vars.el {
		return nil, fmt.Errorf("unknown path %q", n.arg)
	}
	return v, nil
}

type unary struct {
	op string
	x  node
}

func (n unary) eval(v evaluation) (any, error) {
	x, e := n.x.eval(v)
	if e != nil {
		return nil, e
	}
	b, ok := boolean(x, v.el)
	if !ok {
		return nil, fmt.Errorf("operator %s requires boolean operand", n.op)
	}
	return !b, nil
}

type binary struct {
	op   string
	l, r node
}

func (n binary) eval(v evaluation) (any, error) {
	l, e := n.l.eval(v)
	if e != nil {
		return nil, e
	}
	if n.op == "&&" {
		b, ok := boolean(l, v.el)
		if !ok {
			return nil, fmt.Errorf("operator and requires boolean operands")
		}
		if !b {
			return false, nil
		}
	}
	if n.op == "||" {
		b, ok := boolean(l, v.el)
		if !ok {
			return nil, fmt.Errorf("operator or requires boolean operands")
		}
		if b {
			return true, nil
		}
	}
	r, e := n.r.eval(v)
	if e != nil {
		return nil, e
	}
	if v.el && n.op != "&&" && n.op != "||" {
		return compareEL(n.op, l, r)
	}
	switch n.op {
	case "&&", "||":
		b, ok := boolean(r, v.el)
		if !ok {
			return nil, fmt.Errorf("operator %s requires boolean operands", n.op)
		}
		return b, nil
	case "==":
		return equal(l, r), nil
	case "!=":
		return !equal(l, r), nil
	case ">", ">=", "<", "<=":
		c, ok := compareNumber(l, r)
		if !ok {
			return nil, fmt.Errorf("operator %s requires numeric operands", n.op)
		}
		switch n.op {
		case ">":
			return c > 0, nil
		case ">=":
			return c >= 0, nil
		case "<":
			return c < 0, nil
		default:
			return c <= 0, nil
		}
	}
	return nil, fmt.Errorf("unsupported operator %q", n.op)
}

func equal(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if c, ok := compareNumber(a, b); ok {
		return c == 0
	}
	if reflect.TypeOf(a) != reflect.TypeOf(b) {
		return false
	}
	return reflect.DeepEqual(a, b)
}

func number(v any) (*big.Rat, bool) {
	if n, ok := v.(json.Number); ok {
		r, ok := new(big.Rat).SetString(string(n))
		return r, ok
	}
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return nil, false
	}
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return new(big.Rat).SetInt64(rv.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		z := new(big.Int).SetUint64(rv.Uint())
		return new(big.Rat).SetInt(z), true
	case reflect.Float32, reflect.Float64:
		f := rv.Float()
		if strings.ContainsAny(strconv.FormatFloat(f, 'g', -1, 64), "NaNInf") {
			return nil, false
		}
		return new(big.Rat).SetString(strconv.FormatFloat(f, 'g', -1, rv.Type().Bits()))
	}
	return nil, false
}

func compareNumber(a, b any) (int, bool) {
	x, ok := number(a)
	if !ok {
		return 0, false
	}
	y, ok := number(b)
	if !ok {
		return 0, false
	}
	return x.Cmp(y), true
}

func lookup(vars map[string]any, parts []string) (any, bool) {
	var v any = vars
	for _, p := range parts {
		switch m := v.(type) {
		case map[string]any:
			var ok bool
			v, ok = m[p]
			if !ok {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	return v, true
}

type token struct {
	k, s string
	pos  int
}
type parser struct {
	src string
	t   []token
	i   int
}

func Validate(expr string) error { _, e := parse(expr); return e }
func Evaluate(expr string, vars map[string]any) (any, error) {
	n, e := parse(expr)
	if e != nil {
		return nil, e
	}
	return n.eval(evaluation{variables: vars})
}

func EvaluateCondition(expr string, vars map[string]any) (bool, error) {
	v, e := Evaluate(expr, vars)
	if e != nil {
		return false, e
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("condition must evaluate to boolean")
	}
	return b, nil
}

func parse(src string) (node, error) {
	s := strings.TrimSpace(src)
	if strings.HasPrefix(s, "${") {
		if !strings.HasSuffix(s, "}") {
			return nil, fmt.Errorf("unterminated expression wrapper")
		}
		s = strings.TrimSpace(s[2 : len(s)-1])
	} else if strings.HasSuffix(s, "}") && strings.Contains(s, "${") {
		return nil, fmt.Errorf("malformed expression wrapper")
	}
	p := parser{src: s}
	ts, e := lex(s)
	if e != nil {
		return nil, e
	}
	p.t = ts
	if len(ts) == 0 {
		return nil, fmt.Errorf("expression is empty")
	}
	n, e := p.parseOr()
	if e != nil {
		return nil, e
	}
	if p.i < len(p.t) {
		return nil, fmt.Errorf("unexpected token %q", p.t[p.i].s)
	}
	return n, nil
}

func lex(s string) ([]token, error) {
	out := []token{}
	for i := 0; i < len(s); {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			i++
			continue
		}
		start := i
		if c == '\'' || c == '"' {
			quote := c
			i++
			var b strings.Builder
			closed := false
			for i < len(s) {
				ch := s[i]
				if ch == quote {
					i++
					closed = true
					break
				}
				if ch == '\\' {
					i++
					if i >= len(s) {
						break
					}
					switch s[i] {
					case 'n':
						b.WriteByte('\n')
					case 'r':
						b.WriteByte('\r')
					case 't':
						b.WriteByte('\t')
					case 'b':
						b.WriteByte('\b')
					case 'f':
						b.WriteByte('\f')
					case '/', '\\', '\'', '"':
						b.WriteByte(s[i])
					case 'u':
						if i+4 >= len(s) {
							return nil, fmt.Errorf("incomplete unicode escape at %d", i)
						}
						first, err := strconv.ParseUint(s[i+1:i+5], 16, 16)
						if err != nil {
							return nil, fmt.Errorf("invalid unicode escape at %d", i)
						}
						r := rune(first)
						if r >= 0xD800 && r <= 0xDBFF {
							if i+10 >= len(s) || s[i+5] != '\\' || s[i+6] != 'u' {
								return nil, fmt.Errorf("missing low surrogate at %d", i)
							}
							second, err := strconv.ParseUint(s[i+7:i+11], 16, 16)
							if err != nil || second < 0xDC00 || second > 0xDFFF {
								return nil, fmt.Errorf("invalid low surrogate at %d", i)
							}
							r = utf16.DecodeRune(r, rune(second))
							i += 10
						} else if r >= 0xDC00 && r <= 0xDFFF {
							return nil, fmt.Errorf("unexpected low surrogate at %d", i)
						} else {
							i += 4
						}
						b.WriteRune(r)
					default:
						return nil, fmt.Errorf("invalid string escape at %d", i)
					}
					i++
					continue
				}
				b.WriteByte(ch)
				i++
			}
			if !closed {
				return nil, fmt.Errorf("unterminated string at %d", start)
			}
			out = append(out, token{"value", b.String(), start})
			continue
		}
		if i+1 < len(s) {
			two := s[i : i+2]
			switch two {
			case "==", "!=", ">=", "<=", "&&", "||":
				out = append(out, token{"op", two, i})
				i += 2
				continue
			}
		}
		switch c {
		case '(':
			out = append(out, token{"(", "(", i})
			i++
			continue
		case ')':
			out = append(out, token{")", ")", i})
			i++
			continue
		case '!', '>', '<':
			out = append(out, token{"op", string(c), i})
			i++
			continue
		case '=', '&', '|':
			return nil, fmt.Errorf("unexpected character %q at %d", c, i)
		}
		if c >= '0' && c <= '9' || c == '-' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9' {
			i++
			for i < len(s) && ((s[i] >= '0' && s[i] <= '9') || strings.ContainsRune(".eE+-", rune(s[i]))) {
				i++
			}
			raw := s[start:i]
			if _, ok := new(big.Rat).SetString(raw); !ok {
				return nil, fmt.Errorf("invalid number %q", raw)
			}
			out = append(out, token{"number", raw, start})
			continue
		}
		if isIdent(c) {
			i++
			for i < len(s) && (isIdent(s[i]) || s[i] == '.') {
				i++
			}
			out = append(out, token{"word", s[start:i], start})
			continue
		}
		return nil, fmt.Errorf("unexpected character %q at %d", c, i)
	}
	return out, nil
}

func isIdent(c byte) bool {
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}
func (p *parser) peek(s string) bool { return p.i < len(p.t) && p.t[p.i].s == s }
func (p *parser) take() token        { t := p.t[p.i]; p.i++; return t }
func (p *parser) parseOr() (node, error) {
	n, e := p.parseAnd()
	if e != nil {
		return nil, e
	}
	for p.i < len(p.t) && isOp(p.t[p.i].s, "||", "or") {
		p.take()
		n2, e := p.parseAnd()
		if e != nil {
			return nil, e
		}
		n = binary{op: "||", l: n, r: n2}
	}
	return n, nil
}

func (p *parser) parseAnd() (node, error) {
	n, e := p.parseCompare()
	if e != nil {
		return nil, e
	}
	for p.i < len(p.t) && isOp(p.t[p.i].s, "&&", "and") {
		p.take()
		n2, e := p.parseCompare()
		if e != nil {
			return nil, e
		}
		n = binary{op: "&&", l: n, r: n2}
	}
	return n, nil
}

func isOp(s string, ops ...string) bool {
	for _, o := range ops {
		if s == o {
			return true
		}
	}
	return false
}

func (p *parser) parseCompare() (node, error) {
	n, e := p.parseUnary()
	if e != nil {
		return nil, e
	}
	if p.i < len(p.t) {
		op := p.t[p.i].s
		switch op {
		case "eq":
			op = "=="
		case "ne":
			op = "!="
		}
		if isOp(op, "==", "!=", ">", ">=", "<", "<=") {
			p.take()
			r, e := p.parseUnary()
			if e != nil {
				return nil, e
			}
			n = binary{op: op, l: n, r: r}
			if p.i < len(p.t) && isOp(p.t[p.i].s, "==", "!=", ">", ">=", "<", "<=", "eq", "ne") {
				return nil, fmt.Errorf("chained comparison is not supported")
			}
		}
	}
	return n, nil
}

func (p *parser) parseUnary() (node, error) {
	if p.i < len(p.t) && isOp(p.t[p.i].s, "!", "not") {
		p.take()
		n, e := p.parseUnary()
		if e != nil {
			return nil, e
		}
		return unary{"!", n}, nil
	}
	return p.parsePrimary()
}

func (p *parser) parsePrimary() (node, error) {
	if p.peek("(") {
		p.take()
		n, e := p.parseOr()
		if e != nil {
			return nil, e
		}
		if !p.peek(")") {
			return nil, fmt.Errorf("missing closing parenthesis")
		}
		p.take()
		return n, nil
	}
	if p.i >= len(p.t) {
		return nil, fmt.Errorf("unexpected end of expression")
	}
	t := p.take()
	switch t.k {
	case "value":
		return literal{t.s}, nil
	case "number":
		return literal{json.Number(t.s)}, nil
	case "word":
		switch t.s {
		case "true":
			return literal{true}, nil
		case "false":
			return literal{false}, nil
		case "null":
			return literal{nil}, nil
		case "and", "or", "eq", "ne":
			return nil, fmt.Errorf("unexpected operator %q", t.s)
		}
		if t.s == "execution.getVariable" || t.s == "execution.hasVariable" {
			if !p.peek("(") {
				return nil, fmt.Errorf("expected ( after %s", t.s)
			}
			p.take()
			if p.i >= len(p.t) || p.t[p.i].k != "value" {
				return nil, fmt.Errorf("%s requires a string literal", t.s)
			}
			arg := p.take().s
			if !p.peek(")") {
				return nil, fmt.Errorf("expected ) after %s argument", t.s)
			}
			p.take()
			return call{t.s, arg}, nil
		}
		parts := strings.Split(t.s, ".")
		for _, part := range parts {
			if part == "" {
				return nil, fmt.Errorf("invalid variable path %q", t.s)
			}
		}
		return path{parts, t.s}, nil
	}
	return nil, fmt.Errorf("unexpected token %q", t.s)
}

// ReferencedPaths returns variable paths used by an expression in encounter
// order. Static execution.getVariable/hasVariable calls are reported by name.
func ReferencedPaths(expr string) ([]string, error) {
	n, err := parse(expr)
	if err != nil {
		return nil, err
	}
	var paths []string
	seen := make(map[string]struct{})
	var visit func(node)
	visit = func(n node) {
		var candidate string
		switch x := n.(type) {
		case path:
			candidate = x.original
		case call:
			candidate = x.arg
		case unary:
			visit(x.x)
		case binary:
			visit(x.l)
			visit(x.r)
		}
		if candidate != "" {
			if _, ok := seen[candidate]; !ok {
				seen[candidate] = struct{}{}
				paths = append(paths, candidate)
			}
		}
	}
	visit(n)
	return paths, nil
}
