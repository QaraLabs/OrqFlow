package operator

import (
	"testing"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestSearchHistoricalAndLegacyRuntimeStates(t *testing.T) {
	waiting := workflow.Request{RequestID: "waiting", Status: workflow.RequestStatusActive, Context: map[string]any{}, Blocks: map[string]workflow.BlockState{"work": {BlockID: "work", Status: workflow.BlockRuntimeStatusWaiting, ExecutionID: "execution", WaitingTopic: "confirmation", LastError: "delayed"}}}
	if CurrentStep(waiting) != "work" || BusinessKey(waiting) != "n/a" {
		t.Fatal("missing legacy block display")
	}
	if !MatchesSearch(waiting, "waiting", "confirmation") || !MatchesSearch(waiting, "", "delayed") || MatchesSearch(waiting, "", "absent") {
		t.Fatal("legacy execution fields are not searchable")
	}
	completed := workflow.Request{RequestID: "completed", Status: workflow.RequestStatusCompleted}
	page := SearchRequests([]workflow.Request{waiting, completed}, SearchInput{Tab: SearchTabHistory})
	if page.Total != 1 || page.Items[0].RequestID != "completed" {
		t.Fatalf("history contains live requests: %+v", page)
	}
	if !MatchesTab(waiting, "unknown") {
		t.Fatal("unknown tab should preserve fallback")
	}
	waiting.Blocks["work"] = workflow.BlockState{BlockID: "work", Status: workflow.BlockRuntimeStatusCompleted}
	if CurrentStep(waiting) != "pending" {
		t.Fatal("completed legacy block displayed as active")
	}
}
