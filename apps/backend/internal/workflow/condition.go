package workflow

import (
	"encoding/json"

	"github.com/QaraLabs/OrqFlow/packages/go/orqexpr"
)

// jsonNumber remains an alias for tests and callers that retain JSON numeric
// precision in workflow context values.
type jsonNumber = json.Number

func EvaluateCondition(expr string, ctx map[string]any) (bool, error) {
	return orqexpr.EvaluateCondition(expr, ctx)
}
