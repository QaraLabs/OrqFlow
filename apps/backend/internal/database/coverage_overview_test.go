//go:build e2e

package database

import (
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestCoverageWorkflowOverviewKeepsSnapshotCountsAndActivityScoped(t *testing.T) {
	s, ctx := coverageStore(t)
	now := time.Now().UTC()
	for i, id := range []string{"snapshot", "older"} {
		snapshot := workflow.WorkflowSnapshot{SnapshotID: id, CommitHash: id, Revision: i + 1, Lifecycle: workflow.WorkflowSnapshotLifecycleActive, Definition: workflow.WorkflowDefinition{Name: "Approval"}, PublishedAt: now, LastContractUpdatedAt: now}
		if err := s.PublishSnapshot(ctx, snapshot); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		id, snapshot string
		status       workflow.RequestStatus
	}{{"waiting", "snapshot", workflow.RequestStatusActive}, {"incident", "snapshot", workflow.RequestStatusIncidentRestartable}, {"history", "older", workflow.RequestStatusCompleted}} {
		r := coverageRequest(tt.id, now)
		r.WorkflowSnapshotID = tt.snapshot
		r.Status = tt.status
		if tt.id == "waiting" {
			r = coverageWaitingRequest(tt.id, now)
		}
		if err := s.CreateRequest(ctx, r, nil); err != nil {
			t.Fatal(err)
		}
	}
	r := coverageRequest("unrelated", now)
	r.WorkflowID = "Other"
	r.WorkflowName = "Other"
	r.WorkflowSnapshotID = "unrelated"
	if err := s.CreateRequest(ctx, r, nil); err != nil {
		t.Fatal(err)
	}
	all, err := s.WorkflowOverview(ctx, "Approval", "")
	if err != nil || all.Counts.Active != 1 || all.Counts.Incidents != 1 || all.Counts.History != 1 || len(all.Activity) != 0 || len(all.Snapshots) != 2 {
		t.Fatalf("all versions overview: %+v %v", all, err)
	}
	if all.Snapshots[0].SnapshotID != "older" || all.Snapshots[0].Count != 1 || all.Snapshots[1].Count != 2 {
		t.Fatalf("version counts/order: %+v", all.Snapshots)
	}
	pinned, err := s.WorkflowOverview(ctx, "Approval", "snapshot")
	if err != nil || pinned.Counts.Active != 1 || pinned.Counts.Incidents != 1 || pinned.Counts.History != 0 || len(pinned.Activity) != 1 || pinned.Activity[0].BlockID != "review" || pinned.Activity[0].Waiting != 1 || pinned.Activity[0].Active != 0 {
		t.Fatalf("pinned overview: %+v %v", pinned, err)
	}
	claims, err := s.ClaimReadyExecutions(ctx, "worker", 0, now.Add(time.Minute), now)
	if err != nil || len(claims) != 0 {
		t.Fatalf("waiting queue should not be claimed: %+v %v", claims, err)
	}
}
