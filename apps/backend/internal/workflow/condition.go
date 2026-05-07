package workflow

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

type conditionParser struct {
	tokens []string
	pos    int
	ctx    map[string]any
}

func EvaluateCondition(expr string, ctx map[string]any) (bool, error) {
	parser := conditionParser{tokens: tokenizeCondition(expr), ctx: ctx}
	if len(parser.tokens) == 0 {
		return false, fmt.Errorf("condition is empty")
	}
	value, err := parser.parseOr()
	if err != nil {
		return false, err
	}
	if parser.pos != len(parser.tokens) {
		return false, fmt.Errorf("unexpected token %q", parser.tokens[parser.pos])
	}
	result, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("condition must evaluate to boolean")
	}
	return result, nil
}

func (p *conditionParser) parseOr() (any, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.match("||") {
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = truthy(left) || truthy(right)
	}
	return left, nil
}

func (p *conditionParser) parseAnd() (any, error) {
	left, err := p.parseCompare()
	if err != nil {
		return nil, err
	}
	for p.match("&&") {
		right, err := p.parseCompare()
		if err != nil {
			return nil, err
		}
		left = truthy(left) && truthy(right)
	}
	return left, nil
}

func (p *conditionParser) parseCompare() (any, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	if !p.hasAny("==", "!=", ">", ">=", "<", "<=") {
		return left, nil
	}
	op := p.next()
	right, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	return compareValues(left, right, op)
}

func (p *conditionParser) parseUnary() (any, error) {
	if p.match("!") {
		value, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return !truthy(value), nil
	}
	return p.parsePrimary()
}

func (p *conditionParser) parsePrimary() (any, error) {
	if p.match("(") {
		value, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if !p.match(")") {
			return nil, fmt.Errorf("missing closing parenthesis")
		}
		return value, nil
	}
	if p.pos >= len(p.tokens) {
		return nil, fmt.Errorf("unexpected end of condition")
	}
	token := p.next()
	switch token {
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "null":
		return nil, nil
	}
	if strings.HasPrefix(token, "\"") && strings.HasSuffix(token, "\"") {
		return strings.Trim(token, "\""), nil
	}
	if number, err := strconv.ParseFloat(token, 64); err == nil {
		return number, nil
	}
	value, ok := Get(p.ctx, token)
	if !ok {
		return nil, fmt.Errorf("unknown path %q", token)
	}
	return value, nil
}

func (p *conditionParser) match(token string) bool {
	if p.pos < len(p.tokens) && p.tokens[p.pos] == token {
		p.pos++
		return true
	}
	return false
}

func (p *conditionParser) hasAny(tokens ...string) bool {
	if p.pos >= len(p.tokens) {
		return false
	}
	for _, token := range tokens {
		if p.tokens[p.pos] == token {
			return true
		}
	}
	return false
}

func (p *conditionParser) next() string {
	token := p.tokens[p.pos]
	p.pos++
	return token
}

func compareValues(left, right any, op string) (bool, error) {
	if op == "==" || op == "!=" {
		equal := fmt.Sprintf("%v", normalizeNumber(left)) == fmt.Sprintf("%v", normalizeNumber(right))
		if left == nil || right == nil {
			equal = left == nil && right == nil
		}
		if op == "!=" {
			return !equal, nil
		}
		return equal, nil
	}
	leftNumber, leftOK := asFloat(left)
	rightNumber, rightOK := asFloat(right)
	if !leftOK || !rightOK {
		return false, fmt.Errorf("operator %s requires numeric operands", op)
	}
	switch op {
	case ">":
		return leftNumber > rightNumber, nil
	case ">=":
		return leftNumber >= rightNumber, nil
	case "<":
		return leftNumber < rightNumber, nil
	case "<=":
		return leftNumber <= rightNumber, nil
	default:
		return false, fmt.Errorf("unsupported operator %q", op)
	}
}

func normalizeNumber(value any) any {
	if number, ok := asFloat(value); ok {
		return number
	}
	return value
}

func asFloat(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case jsonNumber:
		parsed, err := strconv.ParseFloat(string(typed), 64)
		return parsed, err == nil
	}
	return 0, false
}

type jsonNumber string

func truthy(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case nil:
		return false
	case string:
		return typed != ""
	case float64:
		return typed != 0
	case int:
		return typed != 0
	default:
		return true
	}
}

func tokenizeCondition(expr string) []string {
	tokens := []string{}
	for index := 0; index < len(expr); {
		r := rune(expr[index])
		if unicode.IsSpace(r) {
			index++
			continue
		}
		if expr[index] == '"' {
			end := index + 1
			for end < len(expr) {
				if expr[end] == '"' && expr[end-1] != '\\' {
					break
				}
				end++
			}
			if end >= len(expr) {
				tokens = append(tokens, expr[index:])
				break
			}
			tokens = append(tokens, expr[index:end+1])
			index = end + 1
			continue
		}
		if index+1 < len(expr) {
			two := expr[index : index+2]
			if two == "==" || two == "!=" || two == ">=" || two == "<=" || two == "&&" || two == "||" {
				tokens = append(tokens, two)
				index += 2
				continue
			}
		}
		if strings.ContainsRune("()!><", r) {
			tokens = append(tokens, string(r))
			index++
			continue
		}
		end := index
		for end < len(expr) {
			if unicode.IsSpace(rune(expr[end])) || strings.ContainsRune("()!><=&|", rune(expr[end])) {
				break
			}
			end++
		}
		tokens = append(tokens, expr[index:end])
		index = end
	}
	return tokens
}
