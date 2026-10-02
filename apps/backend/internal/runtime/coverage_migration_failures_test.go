package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func migrationFailureFixture(t *testing.T) (*benchmarkRepo, *durabilityCoverageRepo, *Service, Request, MigrationInput) {
	t.Helper()
	ctx := context.Background()
	definition := benchmarkDefinition()
	base := newBenchmarkRepo(t, definition)
	repo := &durabilityCoverageRepo{Repository: base}
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, benchmarkPayload("migration-customer"), "create")
	if err != nil {
		t.Fatal(err)
	}
	changed := definition
	changed.Blocks = append([]BlockSpec(nil), definition.Blocks...)
	changed.Blocks[0].Title = "Updated start title"
	target, err := service.publishWorkflowForTest(ctx, changed, "updated presentation", SourceMetadataForContent([]byte("migration-failure-target")))
	if err != nil {
		t.Fatal(err)
	}
	input := MigrationInput{TargetSnapshotID: target.SnapshotID, ExpectedRevision: request.Revision, Mapping: map[string]string{}}
	preview, err := service.PreviewMigration(ctx, request.RequestID, input)
	if err != nil || !preview.CanMigrate {
		t.Fatalf("compatible migration fixture: %+v %v", preview, err)
	}
	return base, repo, service, request, input
}

type migrationReadFailureRepo struct {
	*durabilityCoverageRepo
	snapshotID string
	failCall   int
	calls      int
	failure    error
}

func (r *migrationReadFailureRepo) WorkflowSnapshot(ctx context.Context, id string) (WorkflowSnapshot, error) {
	if id == r.snapshotID {
		r.calls++
		if r.calls == r.failCall {
			return WorkflowSnapshot{}, r.failure
		}
	}
	return r.durabilityCoverageRepo.WorkflowSnapshot(ctx, id)
}

func TestCoverageMigrationPersistenceReadFailuresLeaveSourcePinned(t *testing.T) {
	for _, phase := range []string{"request read", "source snapshot", "target preview", "target apply reload", "request write"} {
		t.Run(phase, func(t *testing.T) {
			base, repo, _, request, input := migrationFailureFixture(t)
			failure := errors.New("migration storage unavailable")
			readRepo := &migrationReadFailureRepo{durabilityCoverageRepo: repo, failure: failure}
			service := NewService(readRepo)
			switch phase {
			case "request read":
				repo.getErr = failure
			case "source snapshot":
				readRepo.snapshotID = request.WorkflowSnapshotID
				readRepo.failCall = 1
			case "target preview":
				readRepo.snapshotID = input.TargetSnapshotID
				readRepo.failCall = 1
			case "target apply reload":
				readRepo.snapshotID = input.TargetSnapshotID
				readRepo.failCall = 2
			case "request write":
				repo.updateErr = failure
			}
			before, err := json.Marshal(base.requests[request.RequestID])
			if err != nil {
				t.Fatal(err)
			}
			events := len(base.events)
			if _, err := service.ApplyMigration(context.Background(), request.RequestID, input, "migration"); !errors.Is(err, failure) {
				t.Fatalf("migration fault was acknowledged: %v", err)
			}
			after, err := json.Marshal(base.requests[request.RequestID])
			if err != nil {
				t.Fatal(err)
			}
			if string(before) != string(after) || len(base.events) != events || len(base.serviceCalls) != 0 {
				t.Fatalf("failed migration altered request, events or jobs in phase %s", phase)
			}
			if phase == "source snapshot" {
				readRepo.calls = 0
				if _, err := service.PreviewMigration(context.Background(), request.RequestID, input); !errors.Is(err, failure) {
					t.Fatalf("preview lost source snapshot error: %v", err)
				}
			}
		})
	}
}

type migrationCASWinnerRepo struct {
	*durabilityCoverageRepo
	winner Request
}

func (r *migrationCASWinnerRepo) UpdateRequest(ctx context.Context, loser Request, events []RequestEvent, revision int64) error {
	winner, err := r.GetRequest(ctx, loser.RequestID)
	if err != nil {
		return err
	}
	winner.Revision++
	winner.Context["winningUpdate"] = "operator"
	if err := r.Repository.UpdateRequest(ctx, winner, nil, revision); err != nil {
		return err
	}
	r.winner = winner
	return r.Repository.UpdateRequest(ctx, loser, events, revision)
}

func TestCoverageMigrationCASRacePreservesWinningOperatorUpdate(t *testing.T) {
	base, repo, _, request, input := migrationFailureFixture(t)
	racing := &migrationCASWinnerRepo{durabilityCoverageRepo: repo}
	service := NewService(racing)
	beforeEvents := len(base.events)
	if _, err := service.ApplyMigration(context.Background(), request.RequestID, input, "losing-migration"); !errors.Is(err, ErrConflict) {
		t.Fatalf("migration overwrite won against concurrent revision: %v", err)
	}
	stored := base.requests[request.RequestID]
	if stored.Revision != request.Revision+1 || stored.WorkflowSnapshotID != request.WorkflowSnapshotID || stored.Context["winningUpdate"] != "operator" || stored.ActiveExecutions[0].ExecutionID != request.ActiveExecutions[0].ExecutionID || len(base.events) != beforeEvents {
		t.Fatalf("losing migration overwrote winning state: %+v", stored)
	}
	snapshotID, ok := workflow.Get(stored.Context, workflow.SystemContextKey+"."+workflow.SystemPathWorkflowSnapshotID)
	if !ok || snapshotID != request.WorkflowSnapshotID {
		t.Fatalf("losing migration overwrote pinned context metadata: %+v", stored.Context)
	}
}

func TestCoverageMigrationRejectsUnsafePlanWithoutWritingRequest(t *testing.T) {
	base, repo, service, request, input := migrationFailureFixture(t)
	source := base.snapshots[request.WorkflowSnapshotID]
	changed := source.Definition
	changed.Blocks = append([]BlockSpec(nil), source.Definition.Blocks...)
	changed.Blocks[0].Kind = BlockKindService
	changed.Blocks[0].Topic = "new-work"
	target, err := service.publishWorkflowForTest(context.Background(), changed, "breaking", SourceMetadataForContent([]byte("breaking-migration-kind")))
	if err != nil {
		t.Fatal(err)
	}
	input.TargetSnapshotID = target.SnapshotID
	before, err := json.Marshal(base.requests[request.RequestID])
	if err != nil {
		t.Fatal(err)
	}
	eventCount := len(base.events)
	if _, err := NewService(repo).ApplyMigration(context.Background(), request.RequestID, input, "unsafe"); !errors.Is(err, ErrInvalidMigration) {
		t.Fatalf("unsafe active kind change migrated: %v", err)
	}
	after, err := json.Marshal(base.requests[request.RequestID])
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) || len(base.events) != eventCount {
		t.Fatal("unsafe migration wrote request or event")
	}
}

func TestCoverageIncidentMigrationRemapsPositionWithoutRestartingExecution(t *testing.T) {
	ctx := context.Background()
	definition := linearDefinition("IncidentMigration", BlockSpec{ID: "work", Kind: BlockKindDefault, Outgoing: []FlowEdgeSpec{edge("work", "done")}})
	base := newBenchmarkRepo(t, definition)
	repo := &durabilityCoverageRepo{Repository: base}
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 1)
	request = base.requests[request.RequestID]
	request.Status = RequestStatusIncidentRestartable
	request.ActiveExecutions[0].Status = ExecutionStatusIncident
	request.ActiveExecutions[0].Attempts = 3
	request.Incident = &Incident{ExecutionID: request.ActiveExecutions[0].ExecutionID, BlockID: "work", Reason: "requires operator", CreatedAt: request.UpdatedAt}
	base.requests[request.RequestID] = request
	changed := definition
	changed.Blocks = append([]BlockSpec(nil), definition.Blocks...)
	changed.Blocks[0].Outgoing = append([]FlowEdgeSpec(nil), definition.Blocks[0].Outgoing...)
	changed.Blocks[0].Outgoing[0].To = "work-v2"
	changed.Blocks[1].ID = "work-v2"
	changed.Blocks[1].Outgoing = append([]FlowEdgeSpec(nil), definition.Blocks[1].Outgoing...)
	changed.Blocks[1].Outgoing[0].From = "work-v2"
	target, err := service.publishWorkflowForTest(ctx, changed, "renamed work", SourceMetadataForContent([]byte("incident-remap")))
	if err != nil {
		t.Fatal(err)
	}
	migrated, err := service.ApplyMigration(ctx, request.RequestID, MigrationInput{TargetSnapshotID: target.SnapshotID, ExpectedRevision: request.Revision, Mapping: map[string]string{"work": "work-v2"}}, "migrate-incident")
	if err != nil || migrated.Status != RequestStatusIncidentRestartable || migrated.Incident == nil || migrated.Incident.BlockID != "work-v2" || migrated.Incident.Reason != "requires operator" || migrated.ActiveExecutions[0].ExecutionID != request.ActiveExecutions[0].ExecutionID || migrated.ActiveExecutions[0].Status != ExecutionStatusIncident || migrated.ActiveExecutions[0].Attempts != 3 || migrated.Blocks["work-v2"].BlockID != "work-v2" {
		t.Fatalf("incident migration restarted or lost token state: %+v %v", migrated, err)
	}
}

func TestCoverageCollidingMigrationMappingHasDeterministicRejection(t *testing.T) {
	base, _, service, request, input := migrationFailureFixture(t)
	input.Mapping = map[string]string{"start": "done"}
	beforeEvents := len(base.events)
	var expected []byte
	for iteration := 0; iteration < 32; iteration++ {
		preview, err := service.PreviewMigration(context.Background(), request.RequestID, input)
		if err != nil {
			t.Fatal(err)
		}
		if preview.CanMigrate {
			t.Fatal("two source blocks collapsed into one target")
		}
		found := false
		for _, issue := range preview.Issues {
			if issue.Code == "non_injective_mapping" {
				found = true
			}
		}
		if !found {
			t.Fatalf("collision was not reported: %+v", preview.Issues)
		}
		encoded, err := json.Marshal(preview.Issues)
		if err != nil {
			t.Fatal(err)
		}
		if iteration == 0 {
			expected = encoded
		} else if string(encoded) != string(expected) {
			t.Fatalf("unchanged mapping produced nondeterministic issues: first=%s subsequent=%s", expected, encoded)
		}
	}
	if _, err := service.ApplyMigration(context.Background(), request.RequestID, input, "colliding"); !errors.Is(err, ErrInvalidMigration) {
		t.Fatalf("colliding mapping applied: %v", err)
	}
	if base.requests[request.RequestID].Revision != request.Revision || len(base.events) != beforeEvents {
		t.Fatal("rejected colliding mapping wrote request")
	}
}

func TestCoverageMigrationIgnoresTerminalTokensWhenCheckingLiveCoordination(t *testing.T) {
	base, repo, service, request, input := migrationFailureFixture(t)
	request.ActiveExecutions = append(request.ActiveExecutions, ExecutionState{ExecutionID: "completed", BlockID: "done", Status: ExecutionStatusCompleted}, ExecutionState{ExecutionID: "cancelled", BlockID: "done", Status: ExecutionStatusCancelled}, ExecutionState{ExecutionID: "killed", BlockID: "done", Status: ExecutionStatusKilled})
	base.requests[request.RequestID] = request
	preview, err := service.PreviewMigration(context.Background(), request.RequestID, input)
	if err != nil || !preview.CanMigrate {
		t.Fatalf("terminal tokens were treated as live coordinator state: %+v %v", preview, err)
	}
	migrated, err := NewService(repo).ApplyMigration(context.Background(), request.RequestID, input, "preserve-history")
	if err != nil || len(migrated.ActiveExecutions) != 4 || migrated.ActiveExecutions[1].Status != ExecutionStatusCompleted || migrated.ActiveExecutions[2].Status != ExecutionStatusCancelled || migrated.ActiveExecutions[3].Status != ExecutionStatusKilled {
		t.Fatalf("migration reactivated terminal token history: %+v %v", migrated, err)
	}
}
