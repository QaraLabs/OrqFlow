package runtime

import (
	"fmt"
	"strings"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

func resolveDuration(raw string, context map[string]any) (time.Duration, error) {
	value := strings.TrimSpace(raw)
	if strings.HasPrefix(value, "${") && strings.HasSuffix(value, "}") {
		path := strings.TrimSpace(value[2 : len(value)-1])
		resolved, ok := workflow.Get(context, path)
		if !ok {
			return 0, fmt.Errorf("duration variable %s is missing", path)
		}
		value, ok = resolved.(string)
		if !ok {
			return 0, fmt.Errorf("duration variable %s must be a string", path)
		}
	}
	return orqcontract.ParseDuration(value)
}
