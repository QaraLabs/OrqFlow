package runtime

import (
	"slices"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

const (
	systemPathJoins = "joins"
)

func (step advanceStep) joinArrivals(joinID, groupID string) map[string]bool {
	value, ok := workflow.Get(step.request.Context, workflow.SystemContextKey+"."+systemPathJoins+"."+joinID+"."+groupID)
	if !ok {
		return map[string]bool{}
	}
	raw, _ := value.([]any)
	out := make(map[string]bool, len(raw))
	for _, item := range raw {
		if text, ok := item.(string); ok {
			out[text] = true
		}
	}
	return out
}

func (step advanceStep) setJoinArrivals(joinID, groupID string, arrived map[string]bool) {
	items := make([]string, 0, len(arrived))
	for arrivalID := range arrived {
		items = append(items, arrivalID)
	}
	slices.Sort(items)
	values := make([]any, 0, len(items))
	for _, item := range items {
		values = append(values, item)
	}
	workflow.SetSystemValue(step.request.Context, systemPathJoins+"."+joinID+"."+groupID, values)
}

func (step advanceStep) joinReady(block BlockSpec, arrived map[string]bool) bool {
	required := 0
	matched := 0
	for _, arrival := range block.JoinArrivals {
		if !arrival.Optional {
			required++
		}
		if arrived[arrival.ID] {
			matched++
		}
	}
	switch block.JoinMode {
	case "any":
		return matched >= 1
	case "quorum":
		return matched >= block.JoinQuorum
	default:
		return matched >= required
	}
}
