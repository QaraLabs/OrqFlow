package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/operator"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestCoverageJobManagementAndWorkflowDiscovery(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Name: "CoverageWorker", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "service")}},
		{ID: "service", Kind: BlockKindService, Topic: "coverage-topic", Outgoing: []FlowEdgeSpec{edge("service", "done")}},
		{ID: "done", Kind: BlockKindFinish},
	}}
	repo := newBenchmarkRepo(t, definition)
	service := NewServiceWithClock(repo, func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) })
	service.ConfigureWorker("worker-a", 8, 2, time.Minute)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "coverage")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AdvanceAllWithCount(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AdvanceAllWithCount(ctx); err != nil {
		t.Fatal(err)
	}
	jobs, err := service.ListJobs(ctx, 10)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("ListJobs = %d, %v; want one durable job", len(jobs), err)
	}
	leased := activateJob(t, service, "coverage-topic")
	extended, err := service.ExtendJob(ctx, leased.IdempotencyKey, workflow.LeaseJobInput{LeaseToken: leased.LeaseToken, LeaseDuration: 3 * time.Minute})
	if err != nil || extended.LeaseExpiresAt == nil || !extended.LeaseExpiresAt.After(*leased.LeaseExpiresAt) {
		t.Fatalf("ExtendJob did not extend lease: result=%+v err=%v", extended, err)
	}
	if _, err := service.ReleaseJob(ctx, leased.IdempotencyKey, workflow.LeaseJobInput{LeaseToken: leased.LeaseToken}); err != nil {
		t.Fatal(err)
	}
	active, err := service.ListWorkflows(ctx)
	if err != nil || len(active) != 1 {
		t.Fatalf("ListWorkflows = %d, %v", len(active), err)
	}
	byCommit, err := service.WorkflowByCommitHash(ctx, active[0].CommitHash)
	if err != nil || byCommit.SnapshotID != active[0].SnapshotID {
		t.Fatalf("WorkflowByCommitHash = %+v, %v", byCommit, err)
	}
	if _, err := service.SearchRequests(ctx, operator.SearchInput{}); err != nil {
		t.Fatal(err)
	}
	if request.RequestID == "" || (InboxMessage{ConsumedRequestID: "consumed"}).ConsumedRequestIDOr("fallback") != "consumed" || (InboxMessage{}).ConsumedRequestIDOr("fallback") != "fallback" {
		t.Fatal("request identity fallback behavior is incorrect")
	}
}

func TestCoverageReceiveTimeoutAndTokenHelpers(t *testing.T) {
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	request := Request{Status: RequestStatusActive, Context: map[string]any{}, Blocks: map[string]BlockState{"wait": {BlockID: "wait", Status: BlockRuntimeStatusWaiting}}}
	request.ActiveExecutions = []ExecutionState{{ExecutionID: "token", BlockID: "wait", Status: ExecutionStatusWaiting, WakeUpAt: ptrTime(now.Add(-time.Second))}}
	definition := WorkflowDefinition{Semantics: "bpmn", Blocks: []BlockSpec{{ID: "wait", Kind: BlockKindReceive, Topic: "input", Outgoing: []FlowEdgeSpec{edge("wait", "done")}}, {ID: "done", Kind: BlockKindEnd, EndStatus: "token"}}}
	version := WorkflowSnapshot{Definition: definition}
	events := []RequestEvent{}
	step := advanceStep{version: version, request: &request, events: &events, now: now}
	step.handleReceiveBlock(0, request.ActiveExecutions[0], definition.Blocks[0])
	if request.ActiveExecutions[0].BlockID != "done" || request.Blocks["wait"].Status != BlockRuntimeStatusCompleted {
		t.Fatalf("expired receive did not route to timeout edge: executions=%+v blocks=%+v", request.ActiveExecutions, request.Blocks)
	}
	if !canAcceptMessage(BlockSpec{Kind: BlockKindReceive, Topic: "input"}, ExecutionState{}, "input") || canAcceptMessage(BlockSpec{Kind: BlockKindReceive, Topic: "other"}, ExecutionState{}, "input") {
		t.Fatal("receive topic matching is incorrect")
	}
	if !canAcceptMessage(BlockSpec{Kind: BlockKindRace}, ExecutionState{WaitingTopic: "input", RaceTarget: "winner"}, "input") || canAcceptMessage(BlockSpec{Kind: BlockKindRace}, ExecutionState{WaitingTopic: "input"}, "input") {
		t.Fatal("race-case topic matching is incorrect")
	}
}

func TestCoverageRuntimeInvariantHelpers(t *testing.T) {
	definition := WorkflowDefinition{Blocks: []BlockSpec{
		{ID: "a", Outgoing: []FlowEdgeSpec{edge("a", "b")}},
		{ID: "b", Outgoing: []FlowEdgeSpec{edge("b", "c")}},
		{ID: "c"},
	}}
	step := advanceStep{version: WorkflowSnapshot{Definition: definition}}
	if !step.canReach("a", "c") || step.canReach("c", "a") || step.canReach("missing", "c") {
		t.Fatal("graph reachability does not respect directed flow")
	}
	request := Request{ActiveExecutions: []ExecutionState{
		{ExecutionID: "winner", BlockID: "case", RaceGroupID: "g", Status: ExecutionStatusCompleted},
		{ExecutionID: "sibling", BlockID: "case", RaceGroupID: "g", Status: ExecutionStatusWaiting},
		{ExecutionID: "unrelated", BlockID: "case", RaceGroupID: "other", Status: ExecutionStatusWaiting},
	}}
	cancelRaceSiblings(&request, request.ActiveExecutions[0], time.Now())
	if request.ActiveExecutions[1].Status != ExecutionStatusCancelled || request.ActiveExecutions[2].Status != ExecutionStatusWaiting {
		t.Fatalf("race winner cancelled the wrong executions: %+v", request.ActiveExecutions)
	}
	wrapped := invalidMutationError{err: errors.New("bad update")}
	if !errors.Is(wrapped, wrapped.err) || wrapped.Error() != "bad update" {
		t.Fatal("invalid service mutation does not preserve its cause")
	}
}

func TestCoverageUnsupportedBlockBecomesActionableIncident(t *testing.T) {
	now := time.Now().UTC()
	request := Request{Status: RequestStatusActive, Blocks: map[string]BlockState{"future": {BlockID: "future"}}, ActiveExecutions: []ExecutionState{{ExecutionID: "e", BlockID: "future", Status: ExecutionStatusActive}}}
	events := []RequestEvent{}
	step := advanceStep{request: &request, events: &events, now: now}
	step.handleUnsupportedBlock(0, request.ActiveExecutions[0], BlockSpec{ID: "future", Kind: BlockKind("future-kind")})
	if request.Status != RequestStatusIncidentRestartable || request.Incident == nil || request.Incident.BlockID != "future" || request.Blocks["future"].LastError == "" {
		t.Fatalf("unsupported block did not become a useful incident: %+v", request)
	}
}

func TestCoverageServiceErrorTerminalHelpersAndWorkflowNotFound(t *testing.T) {
	request := Request{Status: RequestStatusActive, ActiveExecutions: []ExecutionState{{ExecutionID: "execution", BlockID: "work", Status: ExecutionStatusActive}}}
	events := []RequestEvent{}
	step := advanceStep{request: &request, events: &events, now: time.Now().UTC()}
	step.markIncidentByID("execution", "work", "bad state", "manual incident", nil)
	if request.Status != RequestStatusIncidentRestartable || request.Incident == nil || request.Incident.ExecutionID != "execution" {
		t.Fatalf("incident helper failed to persist incident details: %+v", request)
	}
	step.failRequest(0, "execution", workflow.EventTypeRequestFailed, "failed", nil)
	if request.Status != RequestStatusFailed || request.ActiveExecutions[0].Status != ExecutionStatusCompleted {
		t.Fatalf("failure helper did not finish request token: %+v", request)
	}

	definition := benchmarkDefinition()
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	if _, err := service.Workflow(context.Background(), ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty workflow ID error = %v", err)
	}
	delete(repo.activeWorkflowSnapshots, definition.Name)
	if _, err := service.ActiveWorkflow(context.Background()); !errors.Is(err, ErrNoActiveWorkflow) {
		t.Fatalf("ActiveWorkflow without deployments = %v", err)
	}
	if _, err := service.Workflow(context.Background(), definition.Name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Workflow without matching deployment = %v", err)
	}
}

func TestCoverageMessageComparisonRejectsMismatchedEnvelope(t *testing.T) {
	base := InboxMessage{WorkflowID: "flow", RequestID: "request", BusinessKey: "business", Topic: "topic", Payload: map[string]any{"ok": true}, ReceivedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}
	copy := base
	copy.Payload = map[string]any{"ok": true}
	if !sameInboxMessage(base, copy) {
		t.Fatal("identical message redelivery was not treated idempotently")
	}
	copy.Topic = "different-topic"
	if sameInboxMessage(base, copy) {
		t.Fatal("message ID reuse with a different topic was accepted")
	}
	if !payloadEqual(nil, map[string]any{}) {
		t.Fatal("nil and empty message payloads should compare equally")
	}
	if payloadEqual(nil, map[string]any{"data": true}) || payloadEqual(map[string]any{"data": true}, nil) {
		t.Fatal("nil and nonempty payloads should compare as different in either order")
	}
	if payloadEqual(map[string]any{"value": make(chan int)}, map[string]any{"value": make(chan int)}) {
		t.Fatal("unserializable payloads should not compare as equal")
	}
}

func TestCoverageGatewayRoutingAndInvalidSetInputs(t *testing.T) {
	now := time.Now().UTC()
	parallel := BlockSpec{ID: "empty", Kind: BlockKindParallelGateway}
	request := Request{Status: RequestStatusActive, ActiveExecutions: []ExecutionState{{ExecutionID: "token", BlockID: "empty", Status: ExecutionStatusActive}}}
	events := []RequestEvent{}
	step := advanceStep{version: WorkflowSnapshot{Definition: WorkflowDefinition{Semantics: "bpmn"}}, request: &request, events: &events, now: now}
	step.advanceBPMNGateway(0, request.ActiveExecutions[0], parallel)
	if request.ActiveExecutions[0].Status != ExecutionStatusCompleted {
		t.Fatalf("empty gateway should complete its token: %+v", request.ActiveExecutions[0])
	}

	request = Request{Status: RequestStatusActive, Context: map[string]any{}, Blocks: map[string]BlockState{"set": {BlockID: "set"}}, ActiveExecutions: []ExecutionState{{ExecutionID: "set-token", BlockID: "set", Status: ExecutionStatusActive}}}
	events = nil
	step = advanceStep{request: &request, events: &events, now: now}
	step.handleSetBlock(0, request.ActiveExecutions[0], BlockSpec{ID: "set", Kind: BlockKindDefault, Set: []workflow.SetValue{{Path: "missing.child", SourcePath: "not-there"}}})
	if request.Status != RequestStatusIncidentRestartable || request.Incident == nil || request.Incident.BlockID != "set" {
		t.Fatalf("missing set source should produce an incident at its block: %+v", request)
	}
}

func TestCoverageReceiveResumptionAndTaskInputValidation(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Name: "CoverageReceive", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "wait")}},
		{ID: "wait", Kind: BlockKindReceive, Topic: "approved", Outgoing: []FlowEdgeSpec{edge("wait", "done")}},
		{ID: "done", Kind: BlockKindFinish},
	}}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.HandleReceive(ctx, request.RequestID, waiting.ActiveExecutions[0].ExecutionID, "wrong-topic", nil, "wrong"); !errors.Is(err, ErrInvalidReceiveState) {
		t.Fatalf("mismatched receive topic = %v", err)
	}
	if _, err := service.HandleReceive(ctx, request.RequestID, waiting.ActiveExecutions[0].ExecutionID, "approved", map[string]any{"_orqflow": map[string]any{}}, "reserved"); err == nil {
		t.Fatal("receive accepted a mutation to reserved workflow metadata")
	}
	resumed, err := service.HandleReceive(ctx, request.RequestID, waiting.ActiveExecutions[0].ExecutionID, "approved", map[string]any{"decision": "yes"}, "approved-message")
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Context["decision"] != "yes" || resumed.ActiveExecutions[0].BlockID != "done" {
		t.Fatalf("receive payload was not applied before continuation: %+v", resumed)
	}
	if _, err := service.CompleteTask(ctx, TaskCompletionInput{}, "missing-fields"); !errors.Is(err, ErrInvalidTaskState) {
		t.Fatalf("empty task completion input = %v", err)
	}
}

func TestCoverageBPMNGatewayConditionsFallBackToDefault(t *testing.T) {
	request := Request{Status: RequestStatusActive, Context: map[string]any{"approved": false}, Blocks: map[string]BlockState{"route": {BlockID: "route"}}, ActiveExecutions: []ExecutionState{{ExecutionID: "route-run", BlockID: "route", Status: ExecutionStatusActive}}}
	block := BlockSpec{ID: "route", Kind: BlockKindInclusiveGateway, Outgoing: []FlowEdgeSpec{
		{ID: "yes", From: "route", To: "yes-end", Condition: "approved == true"},
		{ID: "fallback", From: "route", To: "no-end", IsDefault: true},
	}}
	definition := WorkflowDefinition{Semantics: "bpmn", Blocks: []BlockSpec{block}}
	events := []RequestEvent{}
	step := advanceStep{version: WorkflowSnapshot{Definition: definition}, request: &request, events: &events, now: time.Now().UTC()}
	step.advanceBPMNGateway(0, request.ActiveExecutions[0], block)
	if request.ActiveExecutions[0].BlockID != "no-end" {
		t.Fatalf("inclusive gateway failed to select default when conditions were false: %+v", request.ActiveExecutions)
	}
}

func TestCoverageRequestEventPaginationNormalizesLimits(t *testing.T) {
	ctx := context.Background()
	definition := benchmarkDefinition()
	service := NewService(newBenchmarkRepo(t, definition))
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, benchmarkPayload("event-customer"), "events")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	first, err := service.ListRequestEvents(ctx, request.RequestID, 0, 1)
	if err != nil || first.Page != 1 || first.PageSize != 1 || first.Total < 2 || len(first.Items) != 1 {
		t.Fatalf("first event page was not normalized: page=%+v err=%v", first, err)
	}
	second, err := service.ListRequestEvents(ctx, request.RequestID, 2, 1)
	if err != nil || second.Page != 2 || second.PageSize != 1 || len(second.Items) != 1 || second.Items[0].EventID == first.Items[0].EventID {
		t.Fatalf("second event page overlapped first: page=%+v err=%v", second, err)
	}
	if _, err := service.ListRequestEvents(ctx, "missing-request", 1, 10); !errors.Is(err, ErrNotFound) {
		t.Fatalf("events for missing request = %v", err)
	}
}

func (r *benchmarkRepo) RefreshServiceJobInput(_ context.Context, jobID, leaseToken string, input map[string]any, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.serviceCalls[jobID]
	if !ok || job.Status != workflow.ServiceCallStatusLeased || job.LeaseToken != leaseToken || job.LeaseExpiresAt == nil || !job.LeaseExpiresAt.After(now) {
		return ErrConflict
	}
	job.Input = cloneContext(input)
	job.UpdatedAt = now
	r.serviceCalls[jobID] = job
	return nil
}

func ptrTime(value time.Time) *time.Time { return &value }
