package workflow

import (
	"fmt"
	"strconv"
	"strings"
)

func isBaseVersion(value string) bool {
	if !strings.HasPrefix(value, "v") {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(value, "v"), ".")
	if len(parts) != 3 {
		return false
	}
	for _, part := range parts {
		if _, err := strconv.Atoi(part); err != nil {
			return false
		}
	}
	return true
}

func ParseEffectiveVersion(base string, revision int) (string, error) {
	if !isBaseVersion(base) {
		return "", fmt.Errorf("invalid base version %q", base)
	}
	if revision <= 1 {
		return base, nil
	}
	return fmt.Sprintf("%s-%d", base, revision), nil
}
