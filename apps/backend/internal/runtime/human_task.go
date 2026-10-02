package runtime

import (
	"fmt"
	"strings"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqexpr"
)

// initializeHumanTask fixes assignment, candidates and dates at task creation.
// A later variable update or unassignment must not reevaluate these defaults.
func initializeHumanTask(request *Request, index int, spec *workflow.HumanTaskSpec, now time.Time) error {
	if spec == nil || request.ActiveExecutions[index].HumanTask != nil {
		return nil
	}
	execution := request.ActiveExecutions[index]
	view := effectiveVariables(request, execution)
	state := &workflow.HumanTaskState{}
	var assignee string
	for _, field := range []struct {
		name, raw string
		apply     func(any) error
	}{
		{"assignee", spec.Assignee, func(v any) error { var err error; assignee, err = humanTaskString(v); return err }},
		{"candidateUsers", spec.CandidateUsers, func(v any) error { var err error; state.CandidateUsers, err = humanTaskCandidates(v); return err }},
		{"candidateGroups", spec.CandidateGroups, func(v any) error { var err error; state.CandidateGroups, err = humanTaskCandidates(v); return err }},
		{"formKey", spec.FormKey, func(v any) error { var err error; state.FormKey, err = humanTaskString(v); return err }},
		{"dueDate", spec.DueDate, func(v any) error { var err error; state.DueAt, err = humanTaskDate(v, now); return err }},
		{"followUpDate", spec.FollowUpDate, func(v any) error { var err error; state.FollowUpAt, err = humanTaskDate(v, now); return err }},
	} {
		var value any = field.raw
		raw := strings.TrimSpace(field.raw)
		if strings.HasPrefix(raw, "${") || strings.HasPrefix(raw, "#{") {
			var err error
			raw = "${" + raw[2:]
			value, err = orqexpr.EvaluateEL(raw, view)
			if err != nil {
				return fmt.Errorf("task %s: %w", field.name, err)
			}
		}
		if err := field.apply(value); err != nil {
			return fmt.Errorf("task %s: %w", field.name, err)
		}
	}
	request.ActiveExecutions[index].HumanTask = state
	request.ActiveExecutions[index].Assignee = assignee
	return nil
}

func humanTaskString(value any) (string, error) {
	if value == nil {
		return "", nil
	}
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("expected a string or null, got %T", value)
	}
	return strings.TrimSpace(text), nil
}

func humanTaskCandidates(value any) ([]string, error) {
	var values []string
	switch value := value.(type) {
	case nil:
		return nil, nil
	case string:
		return splitTaskCandidates(value), nil
	case []string:
		values = value
	case []any:
		for _, item := range value {
			text, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("candidate list must contain strings, got %T", item)
			}
			values = append(values, text)
		}
	default:
		return nil, fmt.Errorf("expected candidate string or string list, got %T", value)
	}
	result := make([]string, 0, len(values))
	for _, item := range values {
		if item = strings.TrimSpace(item); item != "" {
			result = append(result, item)
		}
	}
	return result, nil
}

func humanTaskDate(value any, now time.Time) (*time.Time, error) {
	raw, err := humanTaskString(value)
	if err != nil {
		return nil, err
	}
	if raw == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02"} {
		if date, err := time.Parse(layout, raw); err == nil {
			date = date.UTC()
			return &date, nil
		}
	}
	if strings.HasPrefix(raw, "P") {
		duration, err := resolveDuration(raw, nil)
		if err != nil {
			return nil, err
		}
		date := now.UTC().Add(duration)
		return &date, nil
	}
	return nil, fmt.Errorf("invalid task date %q: use an ISO-8601 date, timestamp or duration", raw)
}
