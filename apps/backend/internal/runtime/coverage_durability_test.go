package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

// The boundary wrapper injects persistence faults while keeping the production
// service, workflow validation, request transitions and successful storage paths.
type durabilityCoverageRepo struct {
	Repository
	pendingErr                                                                         error
	getErr, versionErr, claimErr, commitErr, updateErr, eventErr, jobErr, eventPageErr error
	activeErr, keyErr, createErr, latestErr                                            error
	createWinner                                                                       bool
	claims                                                                             []WorkflowExecution
	commits                                                                            []ServiceJobWrite
}

func (r *durabilityCoverageRepo) ActiveWorkflow(ctx context.Context, id string) (WorkflowSnapshot, error) {
	if r.activeErr != nil {
		return WorkflowSnapshot{}, r.activeErr
	}
	return r.Repository.ActiveWorkflow(ctx, id)
}

func (r *durabilityCoverageRepo) PendingInboxMessage(ctx context.Context, workflowID, requestID, businessKey, topic string, now time.Time) (InboxMessage, error) {
	if r.pendingErr != nil {
		return InboxMessage{}, r.pendingErr
	}
	return r.Repository.PendingInboxMessage(ctx, workflowID, requestID, businessKey, topic, now)
}

func (r *durabilityCoverageRepo) LatestWorkflowSnapshotRevision(ctx context.Context, id string) (int, error) {
	if r.latestErr != nil {
		return 0, r.latestErr
	}
	return r.Repository.LatestWorkflowSnapshotRevision(ctx, id)
}

func (r *durabilityCoverageRepo) RequestByIdempotencyKey(ctx context.Context, id, key string) (Request, error) {
	if r.keyErr != nil {
		return Request{}, r.keyErr
	}
	return r.Repository.RequestByIdempotencyKey(ctx, id, key)
}

func (r *durabilityCoverageRepo) CreateRequest(ctx context.Context, request Request, events []RequestEvent) error {
	if r.createWinner {
		request.RequestID = "concurrent-winner"
		if err := r.Repository.CreateRequest(ctx, request, nil); err != nil {
			return err
		}
		return ErrConflict
	}
	if r.createErr != nil {
		return r.createErr
	}
	return r.Repository.CreateRequest(ctx, request, events)
}

func (r *durabilityCoverageRepo) ServiceCall(ctx context.Context, id string) (ServiceCallResult, error) {
	if r.jobErr != nil {
		return ServiceCallResult{}, r.jobErr
	}
	return r.Repository.ServiceCall(ctx, id)
}

func (r *durabilityCoverageRepo) ListEventsPage(ctx context.Context, id string, offset, limit int) ([]RequestEvent, int, error) {
	if r.eventPageErr != nil {
		return nil, 0, r.eventPageErr
	}
	return r.Repository.ListEventsPage(ctx, id, offset, limit)
}

func (r *durabilityCoverageRepo) GetRequest(ctx context.Context, id string) (Request, error) {
	if r.getErr != nil {
		return Request{}, r.getErr
	}
	request, err := r.Repository.GetRequest(ctx, id)
	if err != nil {
		return Request{}, err
	}
	raw, err := json.Marshal(request)
	if err != nil {
		return Request{}, err
	}
	var isolated Request
	err = json.Unmarshal(raw, &isolated)
	return isolated, err
}

func (r *durabilityCoverageRepo) WorkflowSnapshot(ctx context.Context, id string) (WorkflowSnapshot, error) {
	if r.versionErr != nil {
		return WorkflowSnapshot{}, r.versionErr
	}
	return r.Repository.WorkflowSnapshot(ctx, id)
}

func (r *durabilityCoverageRepo) ClaimReadyExecutions(ctx context.Context, owner string, limit int, expires, now time.Time) ([]WorkflowExecution, error) {
	if r.claimErr != nil {
		return nil, r.claimErr
	}
	if r.claims != nil {
		return r.claims, nil
	}
	return r.Repository.ClaimReadyExecutions(ctx, owner, limit, expires, now)
}

func (r *durabilityCoverageRepo) CommitRequestTransition(ctx context.Context, request Request, events []RequestEvent, revision int64, writes []ServiceJobWrite) error {
	r.commits = append(r.commits, writes...)
	if r.commitErr != nil {
		return r.commitErr
	}
	return r.Repository.CommitRequestTransition(ctx, request, events, revision, writes)
}

func (r *durabilityCoverageRepo) UpdateRequest(ctx context.Context, request Request, events []RequestEvent, revision int64) error {
	if r.updateErr != nil {
		return r.updateErr
	}
	return r.Repository.UpdateRequest(ctx, request, events, revision)
}

func (r *durabilityCoverageRepo) ListEvents(ctx context.Context, id string, limit int) ([]RequestEvent, error) {
	if r.eventErr != nil {
		return nil, r.eventErr
	}
	return r.Repository.ListEvents(ctx, id, limit)
}

func TestCoverageDurableAdvanceSurfacesStorageAndPinnedVersionFailures(t *testing.T) {
	for _, phase := range []string{"request read", "pinned version", "transition CAS", "queue claim", "event history"} {
		t.Run(phase, func(t *testing.T) {
			ctx := context.Background()
			base := newBenchmarkRepo(t, benchmarkDefinition())
			repo := &durabilityCoverageRepo{Repository: base}
			service := NewService(repo)
			request, err := service.CreateWorkflowRequest(ctx, benchmarkDefinition().Name, benchmarkPayload("customer"), "create")
			if err != nil {
				t.Fatal(err)
			}
			beforeEvents := len(base.events)
			failure := errors.New("persistence unavailable")
			switch phase {
			case "request read":
				repo.getErr = failure
			case "pinned version":
				repo.versionErr = failure
			case "transition CAS":
				repo.commitErr = ErrConflict
				failure = ErrConflict
			case "queue claim":
				repo.claimErr = failure
			case "event history":
				repo.eventErr = failure
			}
			switch phase {
			case "queue claim":
				_, err = service.AdvanceAllWithCount(ctx)
			case "event history":
				_, err = service.GetRequest(ctx, request.RequestID)
			default:
				err = service.AdvanceRequest(ctx, request.RequestID)
			}
			if !errors.Is(err, failure) {
				t.Fatalf("lost storage failure: %v", err)
			}
			if base.requests[request.RequestID].Revision != request.Revision || len(base.events) != beforeEvents {
				t.Fatal("failed transition acknowledged a revision/event")
			}
		})
	}
}

func TestCoverageAdvanceBatchReportsEveryFailedClaim(t *testing.T) {
	repo := &durabilityCoverageRepo{Repository: newBenchmarkRepo(t, benchmarkDefinition()), claims: []WorkflowExecution{{RequestID: "missing-one", ExecutionID: "one"}, {RequestID: "missing-two", ExecutionID: "two"}}}
	service := NewService(repo)
	service.ConfigureWorker("worker", 10, 2, time.Minute)
	count, err := service.AdvanceAllWithCount(context.Background())
	if count != 2 || !errors.Is(err, ErrNotFound) {
		t.Fatalf("batch omitted claimed failures: %d %v", count, err)
	}
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok || len(joined.Unwrap()) != 2 {
		t.Fatalf("worker batch discarded one error: %v", err)
	}
}

func TestCoverageAdvanceTerminalAndStaleExecutionAreNoops(t *testing.T) {
	ctx := context.Background()
	base := newBenchmarkRepo(t, benchmarkDefinition())
	service := NewService(base)
	request, err := service.CreateWorkflowRequest(ctx, benchmarkDefinition().Name, benchmarkPayload("customer"), "create")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceExecution(ctx, WorkflowExecution{RequestID: request.RequestID, ExecutionID: "stale-lease"}); err != nil {
		t.Fatal(err)
	}
	if base.requests[request.RequestID].Revision != request.Revision {
		t.Fatal("stale execution advanced another token")
	}
	cancelled, err := service.ApplyOperatorAction(ctx, request.RequestID, OperatorAction{Action: string(OperatorActionCancel), ExpectedRevision: request.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	if base.requests[request.RequestID].Revision != cancelled.Revision || base.requests[request.RequestID].Status != RequestStatusCancelled {
		t.Fatal("terminal request advanced")
	}
}

func TestCoverageOperatorRestartRejectsInconsistentIncidentIdentity(t *testing.T) {
	for _, state := range []string{"wrong revision", "not incident", "nil incident", "missing token", "wrong block", "wrong status"} {
		t.Run(state, func(t *testing.T) {
			base := newBenchmarkRepo(t, benchmarkDefinition())
			request := Request{RequestID: "request", WorkflowID: benchmarkDefinition().Name, WorkflowName: benchmarkDefinition().Name, Status: RequestStatusIncidentRestartable, Revision: 4, Context: map[string]any{}, Blocks: map[string]BlockState{}, Incident: &Incident{ExecutionID: "incident", BlockID: "work"}, ActiveExecutions: []ExecutionState{{ExecutionID: "incident", BlockID: "work", Status: ExecutionStatusIncident}}}
			switch state {
			case "not incident":
				request.Status = RequestStatusActive
			case "nil incident":
				request.Incident = nil
			case "missing token":
				request.ActiveExecutions = nil
			case "wrong block":
				request.ActiveExecutions[0].BlockID = "different"
			case "wrong status":
				request.ActiveExecutions[0].Status = ExecutionStatusActive
			}
			base.requests[request.RequestID] = request
			service := NewService(&durabilityCoverageRepo{Repository: base})
			revision := int64(4)
			want := ErrInvalidOperator
			if state == "wrong revision" {
				revision = 3
				want = ErrConflict
			}
			if _, err := service.ApplyOperatorAction(context.Background(), request.RequestID, OperatorAction{Action: string(OperatorActionRestart), ExpectedRevision: revision}); !errors.Is(err, want) {
				t.Fatalf("unsafe restart accepted: %v", err)
			}
			if base.requests[request.RequestID].Revision != 4 || len(base.events) != 0 {
				t.Fatal("rejected action altered audit state")
			}
		})
	}
}

func TestCoverageOperatorRestartAndCancelPropagateCommitFailure(t *testing.T) {
	for _, action := range []string{string(OperatorActionRestart), string(OperatorActionCancel)} {
		t.Run(string(action), func(t *testing.T) {
			base := newBenchmarkRepo(t, benchmarkDefinition())
			now := time.Now().UTC()
			request := Request{RequestID: "request", Status: RequestStatusIncidentRestartable, Revision: 2, Incident: &Incident{ExecutionID: "incident", BlockID: "work"}, Blocks: map[string]BlockState{"work": {BlockID: "work", Status: BlockRuntimeStatusWaiting}}, ActiveExecutions: []ExecutionState{{ExecutionID: "incident", BlockID: "work", Status: ExecutionStatusIncident, ActivationSequence: 3, Attempts: 5, WakeUpAt: &now}}}
			base.requests[request.RequestID] = request
			repo := &durabilityCoverageRepo{Repository: base, commitErr: ErrConflict}
			service := NewService(repo)
			if _, err := service.ApplyOperatorAction(context.Background(), request.RequestID, OperatorAction{Action: string(action), ExpectedRevision: 2}); !errors.Is(err, ErrConflict) {
				t.Fatalf("failed operator transaction acknowledged: %v", err)
			}
			if base.requests[request.RequestID].Revision != 2 || base.requests[request.RequestID].Incident == nil || base.requests[request.RequestID].ActiveExecutions[0].Attempts != 5 {
				t.Fatal("rejected operator transaction changed request")
			}
			if action == string(OperatorActionRestart) && (len(repo.commits) != 1 || repo.commits[0].Kind != ServiceJobReset || repo.commits[0].Result.IdempotencyKey != serviceCallID("request", "incident", "work", 3)) {
				t.Fatalf("restart did not stage exact fenced job reset: %+v", repo.commits)
			}
		})
	}
}

func TestCoverageVariablesCommitFailureDoesNotPublishChanges(t *testing.T) {
	base := newBenchmarkRepo(t, benchmarkDefinition())
	ctx := context.Background()
	service := NewService(base)
	request, err := service.CreateWorkflowRequest(ctx, benchmarkDefinition().Name, benchmarkPayload("customer"), "create")
	if err != nil {
		t.Fatal(err)
	}
	beforeEvents := len(base.events)
	failure := errors.New("write rejected")
	service = NewService(&durabilityCoverageRepo{Repository: base, updateErr: failure})
	if _, err := service.UpdateVariables(ctx, request.RequestID, workflow.UpdateVariablesInput{ExpectedRevision: request.Revision, Set: map[string]any{"approved": true}}, "variables"); !errors.Is(err, failure) {
		t.Fatalf("variable write failure lost: %v", err)
	}
	stored := base.requests[request.RequestID]
	if stored.Revision != request.Revision || stored.Context["approved"] != nil || len(base.events) != beforeEvents {
		t.Fatal("failed variable update leaked context or event")
	}
}

func TestCoverageJobLongPollHonorsDeadlineAndCancellation(t *testing.T) {
	service := NewService(newBenchmarkRepo(t, benchmarkDefinition()))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.ActivateJobs(ctx, workflow.ActivateJobsInput{Topics: []string{"absent"}, MaxJobs: 1, RequestTimeout: time.Second}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled long-poll: %v", err)
	}
	jobs, err := service.ActivateJobs(context.Background(), workflow.ActivateJobsInput{Topics: []string{"absent"}, MaxJobs: 1, RequestTimeout: time.Millisecond})
	if err != nil || len(jobs) != 0 {
		t.Fatalf("expired empty poll: %+v %v", jobs, err)
	}
	if _, err := service.FailJob(context.Background(), "missing", workflow.FailJobInput{Error: "  ", ErrorCode: "  "}); err == nil {
		t.Fatal("blank job failure accepted")
	}
}

func TestCoverageVariableUpdatesRejectInvalidPathsAndAuditDeletes(t *testing.T) {
	for _, phase := range []string{"stale revision", "reserved set", "scalar set", "reserved delete", "valid delete", "resume failure", "read failure"} {
		t.Run(phase, func(t *testing.T) {
			ctx := context.Background()
			base := newBenchmarkRepo(t, benchmarkDefinition())
			request, err := NewService(base).CreateWorkflowRequest(ctx, benchmarkDefinition().Name, benchmarkPayload("customer"), "create")
			if err != nil {
				t.Fatal(err)
			}
			request.Context["scalar"] = "value"
			request.Context["old"] = true
			base.requests[request.RequestID] = request
			repo := &durabilityCoverageRepo{Repository: base}
			service := NewService(repo)
			input := workflow.UpdateVariablesInput{ExpectedRevision: request.Revision, Set: map[string]any{"new": true}, Delete: []string{"old", "missing"}}
			switch phase {
			case "stale revision":
				input.ExpectedRevision++
			case "reserved set":
				input.Set = map[string]any{"_private": true}
			case "scalar set":
				input.Set = map[string]any{"scalar.child": true}
			case "reserved delete":
				input.Delete = []string{workflow.SystemContextKey + "." + workflow.SystemPathRequestID}
			case "resume failure":
				repo.versionErr = errors.New("pinned snapshot unavailable")
			case "read failure":
				repo.getErr = errors.New("request unavailable")
			case "valid delete":
				request.Status = RequestStatusCompleted
				base.requests[request.RequestID] = request
			}
			updated, err := service.UpdateVariables(ctx, request.RequestID, input, "operator-update")
			if phase != "valid delete" {
				if err == nil {
					t.Fatal("unsafe update acknowledged")
				}
				if phase != "resume failure" && base.requests[request.RequestID].Revision != request.Revision {
					t.Fatal("rejected variable update persisted revision")
				}
				return
			}
			if err != nil || updated.Context["old"] != nil || updated.Context["new"] != true || updated.Revision != request.Revision+1 {
				t.Fatalf("variable delete/set did not persist: %+v %v", updated, err)
			}
			event := base.events[len(base.events)-1]
			before, ok := event.Payload["before"].(map[string]any)
			after, afterOK := event.Payload["after"].(map[string]any)
			if !ok || !afterOK || before["old"] != true || after["new"] != true || after["old"] != nil {
				t.Fatalf("variable event omitted before/after values: %+v", event)
			}
		})
	}
}

func TestCoverageDurableServiceJobLookupFailurePersistsIncident(t *testing.T) {
	definition := WorkflowDefinition{Name: "JobStorageFailure", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "remote")}}, {ID: "remote", Kind: BlockKindService, Topic: "remote", Outgoing: []FlowEdgeSpec{edge("remote", "done")}}, {ID: "done", Kind: BlockKindFinish}}}
	base := newBenchmarkRepo(t, definition)
	repo := &durabilityCoverageRepo{Repository: base}
	service := NewService(repo)
	ctx := context.Background()
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 1)
	repo.jobErr = errors.New("job store unavailable")
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	stored := base.requests[request.RequestID]
	if stored.Status != RequestStatusIncidentRestartable || stored.Incident == nil || stored.Incident.BlockID != "remote" || stored.Incident.Reason != "job store unavailable" || len(base.serviceCalls) != 0 || !hasEvent(base.events, workflow.EventTypeIncidentCreated) {
		t.Fatalf("persistence failure silently dispatched service job: %+v", stored)
	}
}

func TestCoverageEventPagesBoundLimitsAndPropagateReadFailure(t *testing.T) {
	ctx := context.Background()
	base := newBenchmarkRepo(t, benchmarkDefinition())
	repo := &durabilityCoverageRepo{Repository: base}
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, benchmarkDefinition().Name, benchmarkPayload("customer"), "create")
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{-1, 1000} {
		page, err := service.ListRequestEvents(ctx, request.RequestID, 0, size)
		want := 100
		if size > 500 {
			want = 500
		}
		if err != nil || page.Page != 1 || page.PageSize != want || page.Total != 2 || len(page.Items) != 2 {
			t.Fatalf("invalid event page bounds: %+v %v", page, err)
		}
	}
	failure := errors.New("event storage unavailable")
	repo.eventPageErr = failure
	if _, err := service.ListRequestEvents(ctx, request.RequestID, 1, 10); !errors.Is(err, failure) {
		t.Fatalf("event page failure swallowed: %v", err)
	}
}

func TestCoverageMissingPinnedSnapshotNeverFallsBackToActiveVersion(t *testing.T) {
	ctx := context.Background()
	base := newBenchmarkRepo(t, benchmarkDefinition())
	service := NewService(base)
	request, err := service.CreateWorkflowRequest(ctx, benchmarkDefinition().Name, benchmarkPayload("customer"), "create")
	if err != nil {
		t.Fatal(err)
	}
	request.WorkflowSnapshotID = ""
	request.WorkflowCommitHash = "missing-pinned-version"
	base.requests[request.RequestID] = request
	if err := service.AdvanceRequest(ctx, request.RequestID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("request without pinned version advanced active graph: %v", err)
	}
	if base.requests[request.RequestID].Revision != request.Revision {
		t.Fatal("missing snapshot request was silently migrated")
	}
}

func TestCoverageEmptyPayloadCreatesRequestWithSystemMetadata(t *testing.T) {
	definition := WorkflowDefinition{Name: "EmptyInput", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "done")}}, {ID: "done", Kind: BlockKindFinish}}}
	service := NewService(newBenchmarkRepo(t, definition))
	request, err := service.CreateWorkflowRequest(context.Background(), definition.Name, nil, "create-empty")
	if err != nil {
		t.Fatal(err)
	}
	id, ok := workflow.Get(request.Context, workflow.SystemContextKey+"."+workflow.SystemPathRequestID)
	if !ok || id != request.RequestID {
		t.Fatalf("empty input lost system identity: %+v", request)
	}
}

func TestCoverageRequestCreationPropagatesPersistenceErrorsAndRecoversIdempotentWinner(t *testing.T) {
	for _, phase := range []string{"workflow read", "key read", "request write", "concurrent winner"} {
		t.Run(phase, func(t *testing.T) {
			definition := benchmarkDefinition()
			definition.Entry.IdempotencyKey = "customer_id"
			base := newBenchmarkRepo(t, definition)
			repo := &durabilityCoverageRepo{Repository: base}
			failure := errors.New("storage unavailable")
			switch phase {
			case "workflow read":
				repo.activeErr = failure
			case "key read":
				repo.keyErr = failure
			case "request write":
				repo.createErr = failure
			case "concurrent winner":
				repo.createWinner = true
			}
			service := NewServiceWithClock(repo, nil)
			request, err := service.CreateWorkflowRequest(context.Background(), definition.Name, benchmarkPayload("customer"), "create")
			if phase == "concurrent winner" {
				if err != nil || request.RequestID != "concurrent-winner" || len(base.requests) != 1 {
					t.Fatalf("idempotent race failed to return durable winner: %+v %v", request, err)
				}
				return
			}
			if !errors.Is(err, failure) || len(base.requests) != 0 || len(base.events) != 0 {
				t.Fatalf("request creation fault was acknowledged: %+v %v", request, err)
			}
		})
	}
}

func TestCoverageRequestCreationRejectsInvalidPayloadAndUnavailableWorkflow(t *testing.T) {
	ctx := context.Background()
	base := newBenchmarkRepo(t, benchmarkDefinition())
	repo := &durabilityCoverageRepo{Repository: base}
	service := NewService(repo)
	for _, tt := range []struct {
		name, id string
		payload  map[string]any
	}{{"empty workflow", "", benchmarkPayload("customer")}, {"missing required", benchmarkDefinition().Name, map[string]any{}}, {"reserved top-level", benchmarkDefinition().Name, map[string]any{"customer_id": "customer", "items": []any{}, "_private": true}}} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := service.CreateWorkflowRequest(ctx, tt.id, tt.payload, "invalid"); err == nil {
				t.Fatal("invalid request was created")
			}
			if len(base.requests) != 0 || len(base.events) != 0 {
				t.Fatal("invalid creation persisted request or events")
			}
		})
	}
	repo.activeErr = ErrNoActiveWorkflow
	if _, err := service.CreateWorkflowRequest(ctx, benchmarkDefinition().Name, benchmarkPayload("customer"), "unavailable"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unavailable workflow error normalization: %v", err)
	}
}

func TestCoverageDeploymentReadFailureNeverActivatesAndHistoricalSnapshotCanReactivate(t *testing.T) {
	ctx := context.Background()
	input := CreateDeploymentInput{Source: workflow.DeploymentSource{Type: "local", Path: "workflow.orq", Content: deployWorkflowTestContent()}, Actor: "operator"}
	for _, phase := range []string{"active lookup", "snapshot lookup", "revision lookup", "historical reactivation"} {
		t.Run(phase, func(t *testing.T) {
			base := newRuntimeTestRepo(t, nil)
			repo := &durabilityCoverageRepo{Repository: base}
			failure := errors.New("deployment metadata unavailable")
			switch phase {
			case "active lookup":
				repo.activeErr = failure
			case "snapshot lookup":
				repo.versionErr = failure
			case "revision lookup":
				repo.latestErr = failure
			case "historical reactivation":
				definition, contract, source, err := LoadDefinitionDeploymentSource(ctx, input.Source)
				if err != nil {
					t.Fatal(err)
				}
				snapshot := buildSnapshot(definition, contract, source, 7, WorkflowSnapshotLifecycleActive)
				base.snapshots[snapshot.SnapshotID] = snapshot
				repo.latestErr = failure
			}
			deployment, err := NewService(repo).DeployWorkflow(ctx, input)
			if phase == "historical reactivation" {
				if err != nil || deployment.Snapshot.Revision != 7 || deployment.Status != WorkflowDeploymentStatusActive || len(base.deployments) != 1 {
					t.Fatalf("historical snapshot duplicated revision or failed to activate: %+v %v", deployment, err)
				}
				active, err := base.ActiveWorkflow(ctx, "DeployFlow")
				if err != nil || active.SnapshotID != deployment.SnapshotID {
					t.Fatalf("historical snapshot activation missing: %+v %v", active, err)
				}
				return
			}
			if !errors.Is(err, failure) || len(base.deployments) != 0 || len(base.activeWorkflowSnapshots) != 0 {
				t.Fatalf("failed metadata read still deployed graph: %+v %v", deployment, err)
			}
		})
	}
}

func TestCoverageVariableUpdateHandlesPersistedNullContext(t *testing.T) {
	base := newBenchmarkRepo(t, benchmarkDefinition())
	request := Request{RequestID: "legacy-context", Status: RequestStatusCompleted, Revision: 1, Context: nil, Blocks: map[string]BlockState{}, ActiveExecutions: []ExecutionState{}}
	base.requests[request.RequestID] = request
	updated, err := NewService(&durabilityCoverageRepo{Repository: base}).UpdateVariables(context.Background(), request.RequestID, workflow.UpdateVariablesInput{ExpectedRevision: 1, Set: map[string]any{"approved": true}}, "repair-context")
	if err != nil || updated.Context["approved"] != true || updated.Revision != 2 {
		t.Fatalf("legacy null context variable update: %+v %v", updated, err)
	}
}

func TestCoverageAdvanceInboxFailureDoesNotConsumeOrResumeWaiter(t *testing.T) {
	for _, phase := range []string{"storage lookup", "invalid stored mutation"} {
		t.Run(phase, func(t *testing.T) {
			definition := linearDefinition("InboxFailure", BlockSpec{ID: "wait", Kind: BlockKindReceive, Topic: "reply", Outgoing: []FlowEdgeSpec{edge("wait", "done")}})
			base := newBenchmarkRepo(t, definition)
			repo := &durabilityCoverageRepo{Repository: base}
			service := NewService(repo)
			ctx := context.Background()
			request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
			if err != nil {
				t.Fatal(err)
			}
			advanceRequestTimes(t, service, request.RequestID, 2)
			before := base.requests[request.RequestID]
			beforeEvents := len(base.events)
			if phase == "storage lookup" {
				repo.pendingErr = errors.New("inbox unavailable")
			} else {
				now := time.Now().UTC()
				if _, _, err := base.StoreInboxMessage(ctx, InboxMessage{WorkflowID: definition.Name, MessageID: "corrupt", RequestID: request.RequestID, Topic: "reply", Payload: map[string]any{"_private": true}, ReceivedAt: now, ExpiresAt: now.Add(time.Hour)}); err != nil {
					t.Fatal(err)
				}
			}
			if err := service.AdvanceRequest(ctx, request.RequestID); err == nil {
				t.Fatal("failed inbox lookup/invalid payload acknowledged")
			}
			after := base.requests[request.RequestID]
			if after.Revision != before.Revision || after.ActiveExecutions[0].BlockID != "wait" || after.ActiveExecutions[0].Status != ExecutionStatusWaiting || len(base.events) != beforeEvents {
				t.Fatalf("failed inbox handling resumed waiting execution: %+v", after)
			}
			if phase == "invalid stored mutation" {
				message, err := base.InboxMessage(ctx, "corrupt")
				if err != nil || message.ConsumedAt != nil {
					t.Fatalf("invalid stored mutation was consumed: %+v %v", message, err)
				}
			}
		})
	}
}

func TestCoverageOperatorCommandLookupAndUnknownActionNeverWrite(t *testing.T) {
	for _, phase := range []string{"lookup failure", "unknown command"} {
		t.Run(phase, func(t *testing.T) {
			base := newBenchmarkRepo(t, benchmarkDefinition())
			repo := &durabilityCoverageRepo{Repository: base}
			service := NewService(repo)
			ctx := context.Background()
			request, err := service.CreateWorkflowRequest(ctx, benchmarkDefinition().Name, benchmarkPayload("customer"), "create")
			if err != nil {
				t.Fatal(err)
			}
			eventCount := len(base.events)
			action := OperatorAction{Action: string(OperatorActionCancel), ExpectedRevision: request.Revision}
			want := ErrInvalidOperator
			if phase == "lookup failure" {
				repo.getErr = errors.New("operator storage unavailable")
				want = repo.getErr
			} else {
				action.Action = "unsupported-action"
			}
			if _, err := service.ApplyOperatorAction(ctx, request.RequestID, action); !errors.Is(err, want) {
				t.Fatalf("unsafe operator command acknowledged: %v", err)
			}
			if base.requests[request.RequestID].Revision != request.Revision || base.requests[request.RequestID].Status != RequestStatusActive || len(base.events) != eventCount {
				t.Fatal("rejected operator command wrote durable state")
			}
		})
	}
}
