package runtime

import (
	"context"
	"errors"
	"testing"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestMigrationPreservesWaitingTimerAndUsesRevisionCAS(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Name: "TimerMigration", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Title: "Start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "timer")}},
		{ID: "timer", Title: "Pause", Kind: BlockKindTimer, Duration: "10m", Outgoing: []FlowEdgeSpec{edge("timer", "done")}},
		{ID: "done", Title: "Done", Kind: BlockKindFinish},
	}}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{"x": 1}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	request, err = repo.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	deadline := *request.ActiveExecutions[0].WakeUpAt
	changed := definition
	changed.Blocks = append([]BlockSpec(nil), definition.Blocks...)
	changed.Blocks[1].Title = "Pause for review"
	target, err := service.publishWorkflowForTest(ctx, changed, "v2", SourceMetadataForContent([]byte("timer-v2")))
	if err != nil {
		t.Fatal(err)
	}
	input := MigrationInput{TargetSnapshotID: target.SnapshotID, ExpectedRevision: request.Revision, Mapping: map[string]string{}}
	preview, err := service.PreviewMigration(ctx, request.RequestID, input)
	if err != nil || !preview.CanMigrate || !preview.Diff.PresentationChanged || preview.Diff.ExecutableChanged {
		t.Fatalf("presentation migration preview=%+v err=%v", preview, err)
	}
	if _, err := service.ApplyMigration(ctx, request.RequestID, MigrationInput{TargetSnapshotID: target.SnapshotID, ExpectedRevision: request.Revision - 1}, "stale"); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale migration = %v", err)
	}
	migrated, err := service.ApplyMigration(ctx, request.RequestID, input, "apply")
	if err != nil {
		t.Fatal(err)
	}
	if migrated.WorkflowSnapshotID != target.SnapshotID || migrated.Revision != request.Revision+1 || migrated.ActiveExecutions[0].WakeUpAt == nil || !migrated.ActiveExecutions[0].WakeUpAt.Equal(deadline) || migrated.ActiveExecutions[0].ExecutionID != request.ActiveExecutions[0].ExecutionID || migrated.Context["x"] != 1 {
		t.Fatalf("migration changed live timer state: %+v", migrated)
	}
	if !hasEvent(repo.events, workflow.EventTypeMigrationApplied) {
		t.Fatal("migration event was not committed")
	}
}

func TestMigrationRejectsActiveServiceRename(t *testing.T) {
	definition := WorkflowDefinition{Name: "ServiceMigration", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "worker")}},
		{ID: "worker", Kind: BlockKindService, Topic: "work", Input: EntrySpec{Schema: map[string]any{"type": "object"}}, Outgoing: []FlowEdgeSpec{edge("worker", "done")}},
		{ID: "done", Kind: BlockKindFinish},
	}}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(context.Background(), definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	request, err = repo.GetRequest(context.Background(), request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	changed := definition
	changed.Blocks = append([]BlockSpec(nil), definition.Blocks...)
	changed.Blocks[1].ID = "worker-v2"
	changed.Blocks[1].Outgoing = []FlowEdgeSpec{edge("worker-v2", "done")}
	changed.Blocks[0].Outgoing = []FlowEdgeSpec{edge("start", "worker-v2")}
	target, err := service.publishWorkflowForTest(context.Background(), changed, "v2", SourceMetadataForContent([]byte("service-v2")))
	if err != nil {
		t.Fatal(err)
	}
	preview, err := service.PreviewMigration(context.Background(), request.RequestID, MigrationInput{TargetSnapshotID: target.SnapshotID, ExpectedRevision: request.Revision, Mapping: map[string]string{"worker": "worker-v2"}})
	if err != nil {
		t.Fatal(err)
	}
	if preview.CanMigrate {
		t.Fatalf("active service rename was allowed: %+v", preview)
	}
	found := false
	for _, issue := range preview.Issues {
		if issue.Code == "active_service_rename" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing active service identity issue: %+v", preview.Issues)
	}
}

func TestMigrationRejectsChangedActiveJoinAndDelayedRoutes(t *testing.T) {
	for _, test := range []struct {
		name      string
		block     BlockSpec
		changed   func(*WorkflowDefinition)
		execution ExecutionState
	}{
		{name: "join arrival", block: BlockSpec{ID: "join", Kind: BlockKindJoin, JoinArrivals: []workflow.JoinArrivalSpec{{ID: "arrive-a"}, {ID: "arrive-b"}}}, changed: func(d *WorkflowDefinition) { d.Blocks[1].JoinArrivals = []workflow.JoinArrivalSpec{{ID: "arrive-b"}} }, execution: ExecutionState{BlockID: "join", Status: ExecutionStatusWaiting, ArrivalID: "arrive-a"}},
		{name: "delayed route", block: BlockSpec{ID: "delay", Kind: BlockKindTimer, Outgoing: []FlowEdgeSpec{{ID: "timer-edge", From: "delay", To: "target"}}}, changed: func(d *WorkflowDefinition) { d.Blocks[1].Outgoing = nil }, execution: ExecutionState{BlockID: "delay", Status: ExecutionStatusWaiting, DelayedTarget: "target", DelayedEdgeID: "timer-edge"}},
		{name: "race route", block: BlockSpec{ID: "race", Kind: BlockKindRace, Outgoing: []FlowEdgeSpec{{ID: "race-edge", From: "race", To: "target"}}}, changed: func(d *WorkflowDefinition) { d.Blocks[1].Outgoing = nil }, execution: ExecutionState{BlockID: "race", Status: ExecutionStatusWaiting, RaceTarget: "target", RaceEdgeID: "race-edge"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			base := WorkflowDefinition{Name: "Marking", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{{ID: "start", Kind: BlockKindStart}, test.block, {ID: "target", Kind: BlockKindFinish}}}
			repo := newBenchmarkRepo(t, base)
			service := NewService(repo)
			initial := repo.snapshots[repo.activeWorkflowSnapshots[base.Name]]
			request := Request{RequestID: "marking-request", WorkflowID: base.Name, WorkflowName: base.Name, WorkflowSnapshotID: initial.SnapshotID, WorkflowCommitHash: initial.CommitHash, Status: RequestStatusActive, Revision: 4, Context: map[string]any{}, Blocks: map[string]BlockState{}, ActiveExecutions: []ExecutionState{test.execution}}
			changed := base
			changed.Blocks = append([]BlockSpec(nil), base.Blocks...)
			test.changed(&changed)
			target, err := service.publishWorkflowForTest(context.Background(), changed, "changed", SourceMetadataForContent([]byte(test.name)))
			if err != nil {
				t.Fatal(err)
			}
			preview, err := service.buildMigrationPreview(context.Background(), request, MigrationInput{TargetSnapshotID: target.SnapshotID, ExpectedRevision: request.Revision})
			if err != nil {
				t.Fatal(err)
			}
			if preview.CanMigrate {
				t.Fatalf("unsafe live marking accepted: %+v", preview)
			}
		})
	}
}

func TestMigrationPreservesAndRemapsActiveDelayedAndRaceRoutes(t *testing.T) {
	for _, test := range []struct {
		name      string
		kind      BlockKind
		execution ExecutionState
	}{
		{name: "delayed", kind: BlockKindTimer, execution: ExecutionState{BlockID: "route", Status: ExecutionStatusWaiting, DelayedTarget: "target", DelayedEdgeID: "route-edge"}},
		{name: "race", kind: BlockKindRace, execution: ExecutionState{BlockID: "route", Status: ExecutionStatusWaiting, RaceTarget: "target", RaceEdgeID: "route-edge"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := WorkflowDefinition{Name: "RouteMigration", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
				{ID: "route", Kind: test.kind, Outgoing: []FlowEdgeSpec{{ID: "route-edge", From: "route", To: "target"}}},
				{ID: "target", Kind: BlockKindFinish},
			}}
			repo := newBenchmarkRepo(t, before)
			service := NewService(repo)
			snapshot := repo.snapshots[repo.activeWorkflowSnapshots[before.Name]]
			request := Request{RequestID: "route-request", WorkflowID: before.Name, WorkflowName: before.Name, WorkflowSnapshotID: snapshot.SnapshotID, WorkflowCommitHash: snapshot.CommitHash, Status: RequestStatusActive, Revision: 9, Context: map[string]any{}, Blocks: map[string]BlockState{}, ActiveExecutions: []ExecutionState{test.execution}}
			after := before
			after.Blocks = append([]BlockSpec(nil), before.Blocks...)
			after.Blocks[0].Outgoing = []FlowEdgeSpec{{ID: "route-edge", From: "route", To: "target-v2"}}
			after.Blocks[1] = BlockSpec{ID: "target-v2", Kind: BlockKindFinish}
			target, err := service.publishWorkflowForTest(context.Background(), after, "target-remapped", SourceMetadataForContent([]byte(test.name+"-target")))
			if err != nil {
				t.Fatal(err)
			}
			input := MigrationInput{TargetSnapshotID: target.SnapshotID, ExpectedRevision: request.Revision, Mapping: map[string]string{"target": "target-v2"}}
			preview, err := service.buildMigrationPreview(context.Background(), request, input)
			if err != nil || !preview.CanMigrate {
				t.Fatalf("valid route remap preview=%+v err=%v", preview, err)
			}
			// Exercise the public CAS path too: a waiting timer/race retains its
			// activation identity while its future target follows the mapping.
			repo.requests[request.RequestID] = request
			migrated, err := service.ApplyMigration(context.Background(), request.RequestID, input, "route-remap")
			if err != nil {
				t.Fatal(err)
			}
			if migrated.ActiveExecutions[0].ExecutionID != test.execution.ExecutionID || (test.kind == BlockKindTimer && migrated.ActiveExecutions[0].DelayedTarget != "target-v2") || (test.kind == BlockKindRace && migrated.ActiveExecutions[0].RaceTarget != "target-v2") {
				t.Fatalf("migration did not preserve/remap active route: %+v", migrated.ActiveExecutions[0])
			}
		})
	}
}

func TestPreviewMigrationRejectsStaleInactiveAndForeignTargets(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Name: "PreviewValidation", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "done")}}, {ID: "done", Kind: BlockKindFinish}}}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	active := repo.snapshots[request.WorkflowSnapshotID]
	if _, err := service.PreviewMigration(ctx, request.RequestID, MigrationInput{TargetSnapshotID: active.SnapshotID}); !errors.Is(err, ErrConflict) {
		t.Fatalf("zero expected revision = %v", err)
	}
	if _, err := service.PreviewMigration(ctx, "missing-request", MigrationInput{TargetSnapshotID: active.SnapshotID, ExpectedRevision: request.Revision}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing request = %v", err)
	}
	if _, err := service.PreviewMigration(ctx, request.RequestID, MigrationInput{TargetSnapshotID: "missing-snapshot", ExpectedRevision: request.Revision}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing target = %v", err)
	}
	foreign := definition
	foreign.Name = "OtherWorkflow"
	foreignSnapshot, err := service.publishWorkflowForTest(ctx, foreign, "foreign", SourceMetadataForContent([]byte("foreign-workflow")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.PreviewMigration(ctx, request.RequestID, MigrationInput{TargetSnapshotID: foreignSnapshot.SnapshotID, ExpectedRevision: request.Revision}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign workflow target = %v", err)
	}
	request.Status = RequestStatusCompleted
	repo.requests[request.RequestID] = request
	if _, err := service.PreviewMigration(ctx, request.RequestID, MigrationInput{TargetSnapshotID: active.SnapshotID, ExpectedRevision: request.Revision}); !errors.Is(err, ErrInvalidOperator) {
		t.Fatalf("completed request = %v", err)
	}
}

func TestMigrationRejectsChangedFutureJoinRoutesWithLiveMarking(t *testing.T) {
	base := WorkflowDefinition{Semantics: "bpmn", Name: "FutureJoinMigration", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{{ID: "start-split", From: "start", To: "split"}}},
		{ID: "split", Kind: BlockKindParallelGateway, Outgoing: []FlowEdgeSpec{{ID: "split-a", From: "split", To: "a"}, {ID: "split-b", From: "split", To: "b"}}},
		{ID: "a", Kind: BlockKindDefault, Outgoing: []FlowEdgeSpec{{ID: "a-merge", From: "a", To: "merge", ArrivalID: "a-merge"}}},
		{ID: "b", Kind: BlockKindDefault, Outgoing: []FlowEdgeSpec{{ID: "b-merge", From: "b", To: "merge", ArrivalID: "b-merge"}}},
		{ID: "merge", Kind: BlockKindParallelGateway, Outgoing: []FlowEdgeSpec{{ID: "merge-done", From: "merge", To: "done"}}},
		{ID: "done", Kind: BlockKindFinish},
	}}
	for _, test := range []struct {
		name        string
		concurrent  bool
		persisted   bool
		change      func(*WorkflowDefinition)
		mapping     map[string]string
		wantAllowed bool
	}{
		{name: "concurrent marking catches future incoming edge change", concurrent: true, change: func(d *WorkflowDefinition) { d.Blocks[3].Outgoing[0].ArrivalID = "b-merge-v2" }},
		{name: "saved arrival catches future join topology change", persisted: true, change: func(d *WorkflowDefinition) { d.Blocks[3].Outgoing = nil }},
		{name: "saved arrivals forbid join ID remap", persisted: true, mapping: map[string]string{"merge": "merge-v2"}, change: func(d *WorkflowDefinition) {
			d.Blocks[4].ID = "merge-v2"
			d.Blocks[4].Outgoing[0].From = "merge-v2"
			d.Blocks[2].Outgoing[0].To = "merge-v2"
			d.Blocks[3].Outgoing[0].To = "merge-v2"
		}},
		{name: "presentation edge label remains migratable", concurrent: true, wantAllowed: true, change: func(d *WorkflowDefinition) { d.Blocks[3].Outgoing[0].Label = "updated diagram label" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := newBenchmarkRepo(t, base)
			service := NewService(repo)
			initial := repo.snapshots[repo.activeWorkflowSnapshots[base.Name]]
			request := Request{RequestID: "future-join", WorkflowID: base.Name, WorkflowName: base.Name, WorkflowSnapshotID: initial.SnapshotID, WorkflowCommitHash: initial.CommitHash, Status: RequestStatusActive, Revision: 3, Context: map[string]any{}, Blocks: map[string]BlockState{}}
			request.ActiveExecutions = []ExecutionState{{ExecutionID: "branch-a", BlockID: "a", Status: ExecutionStatusActive}}
			if test.concurrent {
				request.ActiveExecutions = append(request.ActiveExecutions, ExecutionState{ExecutionID: "branch-b", BlockID: "b", Status: ExecutionStatusActive})
			}
			if test.persisted {
				request.Context[workflow.SystemContextKey] = map[string]any{"joins": map[string]any{"merge": map[string]any{"root": []any{"a-merge"}}}}
			}
			changed := base
			changed.Blocks = append([]BlockSpec(nil), base.Blocks...)
			for index := range changed.Blocks {
				changed.Blocks[index].Outgoing = append([]FlowEdgeSpec(nil), base.Blocks[index].Outgoing...)
			}
			test.change(&changed)
			target, err := service.publishWorkflowForTest(context.Background(), changed, "changed", SourceMetadataForContent([]byte(test.name)))
			if err != nil {
				t.Fatal(err)
			}
			preview, err := service.buildMigrationPreview(context.Background(), request, MigrationInput{TargetSnapshotID: target.SnapshotID, ExpectedRevision: request.Revision, Mapping: test.mapping})
			if err != nil {
				t.Fatal(err)
			}
			if preview.CanMigrate != test.wantAllowed {
				t.Fatalf("preview CanMigrate=%v, want %v; issues=%+v", preview.CanMigrate, test.wantAllowed, preview.Issues)
			}
		})
	}
}
