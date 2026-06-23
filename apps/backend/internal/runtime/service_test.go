package runtime

import (
	"context"
	"strings"
	"testing"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestRuntimeProvidersAndWorkflowAccessors(t *testing.T) {
	ctx := context.Background()
	service := benchmarkService(t)
	service.SetRuntimeProviders(
		func() []LogEntry { return []LogEntry{{Level: "INFO", Message: "ready"}} },
	)

	if logs := service.RecentLogs(); len(logs) != 1 || logs[0].Message != "ready" {
		t.Fatalf("unexpected logs: %+v", logs)
	}
	if _, err := service.ActiveWorkflow(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RuntimeStatus(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := service.publishWorkflowForTest(ctx, benchmarkDefinition(), "benchmark-updated", SourceMetadataForContent([]byte("benchmark-updated"))); err != nil {
		t.Fatal(err)
	}
}

func TestTimerBlockWaitsThenAdvances(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{
		Name:  "TimerFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "cooldown")}},
			{ID: "cooldown", Kind: workflow.BlockKindTimer, Duration: "0s", Outgoing: []workflow.FlowEdgeSpec{edge("cooldown", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo, noopExecutor{})
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if got := waiting.ActiveExecutions[0]; got.Status != workflow.ExecutionStatusWaiting || got.WakeUpAt == nil {
		t.Fatalf("expected timer waiting execution, got %+v", got)
	}
	if !hasEvent(repo.events, workflow.EventTypeTimerScheduled) {
		t.Fatalf("expected timer scheduled event, got %+v", repo.events)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	advanced, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if got := advanced.ActiveExecutions[0]; got.BlockID != "done" || got.Status != workflow.ExecutionStatusActive {
		t.Fatalf("expected timer to activate done, got %+v", got)
	}
	if !hasEvent(repo.events, workflow.EventTypeTimerFired) {
		t.Fatalf("expected timer fired event, got %+v", repo.events)
	}
}

func TestServiceRetrySchedulesAndRetries(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{
		Name:  "RetryFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "flaky")}},
			{ID: "flaky", Kind: workflow.BlockKindService, Topic: "flaky", Retry: &workflow.RetryPolicy{MaxAttempts: 2, Backoff: "0s"}, Outgoing: []workflow.FlowEdgeSpec{edge("flaky", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	executor := &failOnceExecutor{}
	service := NewService(repo, executor)
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if got := waiting.ActiveExecutions[0]; got.Status != workflow.ExecutionStatusWaiting || got.Attempts != 1 || got.WakeUpAt == nil {
		t.Fatalf("expected retry waiting execution, got %+v", got)
	}
	if !hasEvent(repo.events, workflow.EventTypeServiceTopicRetryScheduled) {
		t.Fatalf("expected retry scheduled event, got %+v", repo.events)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	retried, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if executor.calls != 2 || retried.ActiveExecutions[0].BlockID != "done" {
		t.Fatalf("expected retry to succeed on done, calls=%d request=%+v", executor.calls, retried)
	}
	if !hasEvent(repo.events, workflow.EventTypeServiceTopicResult) {
		t.Fatalf("expected service result event, got %+v", repo.events)
	}
}

func TestManualTaskCompletionResumesWorkflow(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{
		Name:  "ManualTaskFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "review")}},
			{ID: "review", Kind: workflow.BlockKindTask, Task: "ReviewOrder", Duration: "1h", Outgoing: []workflow.FlowEdgeSpec{edge("review", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo, noopExecutor{})
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	execution := waiting.ActiveExecutions[0]
	if execution.Status != workflow.ExecutionStatusWaiting || execution.TaskID == "" || execution.TaskTopic != "review-order" {
		t.Fatalf("expected pending review task, got %+v", execution)
	}
	if !hasEvent(repo.events, workflow.EventTypeTaskCreated) {
		t.Fatalf("expected task_created event, got %+v", repo.events)
	}
	completed, err := service.CompleteTask(ctx, workflow.TaskCompletionInput{RequestID: request.RequestID, TaskID: execution.TaskID, Topic: "review-order", Output: map[string]any{"approved": true}}, "complete")
	if err != nil {
		t.Fatal(err)
	}
	if completed.Context["approved"] != true || completed.ActiveExecutions[0].BlockID != "done" {
		t.Fatalf("expected task output and done activation, got %+v", completed)
	}
	if !hasEvent(repo.events, workflow.EventTypeTaskCompleted) {
		t.Fatalf("expected task_completed event, got %+v", repo.events)
	}
	advanceRequestTimes(t, service, request.RequestID, 1)
	done, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != workflow.RequestStatusCompleted {
		t.Fatalf("expected completed request, got %+v", done)
	}
}

func TestRaceTimerWinsAndCancelsMessageWait(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{
		Name:  "RaceFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "approval")}},
			{ID: "approval", Kind: workflow.BlockKindRace, Outgoing: []workflow.FlowEdgeSpec{
				{ID: "approval->approved", From: "approval", To: "approved", WaitTopic: "approve-order"},
				{ID: "approval->expired", From: "approval", To: "expired", Duration: "0s"},
			}},
			{ID: "approved", Kind: workflow.BlockKindEnd, EndStatus: "ok"},
			{ID: "expired", Kind: workflow.BlockKindEnd, EndStatus: "cancel"},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo, noopExecutor{})
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if waiting.ActiveExecutions[0].Status != workflow.ExecutionStatusWaiting || waiting.ActiveExecutions[1].Status != workflow.ExecutionStatusWaiting {
		t.Fatalf("expected race cases waiting, got %+v", waiting.ActiveExecutions)
	}
	advanceRequestTimes(t, service, request.RequestID, 1)
	won, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if got := won.ActiveExecutions[0].BlockID; got != "expired" {
		t.Fatalf("expected timer winner to activate expired, got %+v", won.ActiveExecutions)
	}
	if !hasEvent(repo.events, workflow.EventTypeRaceWon) || !hasEvent(repo.events, workflow.EventTypeRaceCancelled) {
		t.Fatalf("expected race win and cancellation events, got %+v", repo.events)
	}
	advanceRequestTimes(t, service, request.RequestID, 1)
	cancelled, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != workflow.RequestStatusCancelled {
		t.Fatalf("expected cancel end status, got %+v", cancelled)
	}
}

func TestJoinWaitsForAllArrivals(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{
		Name:  "JoinFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "fork")}},
			{ID: "fork", Kind: workflow.BlockKindFork, Outgoing: []workflow.FlowEdgeSpec{
				{ID: "fork->audit", From: "fork", To: "audit"},
				{ID: "fork->notify", From: "fork", To: "notify"},
			}},
			{ID: "audit", Kind: workflow.BlockKindService, Topic: "audit", Outgoing: []workflow.FlowEdgeSpec{{ID: "audit->join", From: "audit", To: "join", ArrivalID: "audit_done"}}},
			{ID: "notify", Kind: workflow.BlockKindService, Topic: "notify", Outgoing: []workflow.FlowEdgeSpec{{ID: "notify->join", From: "notify", To: "join", ArrivalID: "notify_done"}}},
			{ID: "join", Kind: workflow.BlockKindJoin, JoinMode: "all", JoinArrivals: []workflow.JoinArrivalSpec{{ID: "audit_done"}, {ID: "notify_done"}}, Outgoing: []workflow.FlowEdgeSpec{edge("join", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo, noopExecutor{})
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 4)
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if !hasEvent(repo.events, workflow.EventTypeJoinWaiting) {
		t.Fatalf("expected join waiting after first arrival, got events=%+v request=%+v", repo.events, waiting)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	joined, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if !hasEvent(repo.events, workflow.EventTypeJoinCompleted) || joined.Status != workflow.RequestStatusCompleted {
		t.Fatalf("expected join to complete and activate done, events=%+v request=%+v", repo.events, joined)
	}
}

func TestRepeatRouteSchedulesDelayBeforeReentering(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{
		Name:  "RepeatFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "check")}},
			{ID: "check", Kind: workflow.BlockKindService, Topic: "check", Outgoing: []workflow.FlowEdgeSpec{edge("check", "repeat")}},
			{ID: "repeat", Kind: workflow.BlockKindLoopGateway, Gateway: &workflow.GatewaySpec{Mode: workflow.GatewayModeLoop}, Outgoing: []workflow.FlowEdgeSpec{
				{ID: "repeat->again", From: "repeat", To: "check", Condition: `status == "pending"`, LoopRole: workflow.LoopRoleRepeat, Duration: "0s"},
				{ID: "repeat->done", From: "repeat", To: "done", IsDefault: true, LoopRole: workflow.LoopRoleExit},
			}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo, &sequenceExecutor{outputs: []map[string]any{{"status": "pending"}, {"status": "done"}}})
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 3)
	delayed, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if got := delayed.ActiveExecutions[0]; got.Status != workflow.ExecutionStatusWaiting || got.DelayedTarget != "check" || got.WakeUpAt == nil {
		t.Fatalf("expected delayed repeat route, got %+v", got)
	}
	advanceRequestTimes(t, service, request.RequestID, 4)
	done, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != workflow.RequestStatusCompleted {
		t.Fatalf("expected repeat to exit and finish, got %+v", done)
	}
}

func TestRollbackRunsUndoCubesInReverseOrder(t *testing.T) {
	ctx := context.Background()
	definition := rollbackDefinition(false)
	repo := newBenchmarkRepo(t, definition)
	executor := &recordingExecutor{}
	service := NewService(repo, executor)
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 4)
	failed, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"reserve-funds", "reserve-inventory", "release-inventory", "release-funds"}
	if !sameStrings(executor.topics, want) {
		t.Fatalf("expected rollback order %v, got %v", want, executor.topics)
	}
	if failed.Status != workflow.RequestStatusFailed || !hasEvent(repo.events, workflow.EventTypeRollbackStarted) || !hasEvent(repo.events, workflow.EventTypeRollbackStepCompleted) {
		t.Fatalf("expected failed request with rollback events, request=%+v events=%+v", failed, repo.events)
	}
}

func TestRollbackUndoFailureCreatesIncident(t *testing.T) {
	ctx := context.Background()
	definition := rollbackDefinition(true)
	repo := newBenchmarkRepo(t, definition)
	executor := &recordingExecutor{failTopic: "release-inventory"}
	service := NewService(repo, executor)
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 4)
	incident, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if incident.Status != workflow.RequestStatusIncidentRestartable || incident.Incident == nil || !strings.Contains(incident.Incident.Reason, "undo failed") {
		t.Fatalf("expected rollback incident, got %+v", incident)
	}
}

func TestBackendConfigurationFailureCreatesIncidentWithoutRetry(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{
		Name:  "BackendConfigFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "price")}},
			{ID: "price", Kind: workflow.BlockKindService, Topic: "price-order", Backend: "pricing", Retry: &workflow.RetryPolicy{MaxAttempts: 3, Backoff: "0s"}, Outgoing: []workflow.FlowEdgeSpec{edge("price", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo, backendMissingExecutor{})
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	incident, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if incident.Status != workflow.RequestStatusIncidentRestartable || incident.Incident == nil {
		t.Fatalf("expected restartable incident, got %+v", incident)
	}
	if got := incident.ActiveExecutions[0]; got.Status != workflow.ExecutionStatusIncident || got.WakeUpAt != nil {
		t.Fatalf("expected incident without retry wait, got %+v", got)
	}
}

func TestServiceFailRoutesToOnFailTarget(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{
		Name:  "FailFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "charge")}},
			{ID: "charge", Kind: workflow.BlockKindService, Topic: "charge", FailTarget: "manual-review", Outgoing: []workflow.FlowEdgeSpec{edge("charge", "done")}},
			{ID: "manual-review", Kind: workflow.BlockKindTask, Outgoing: []workflow.FlowEdgeSpec{edge("manual-review", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo, failExecutor{})
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	failed, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if failed.Status != workflow.RequestStatusActive || failed.Incident != nil || failed.ActiveExecutions[0].BlockID != "manual-review" {
		t.Fatalf("expected fail route to manual-review without incident, got %+v", failed)
	}
	if !hasEvent(repo.events, workflow.EventTypeServiceTopicFailed) {
		t.Fatalf("expected service failed event, got %+v", repo.events)
	}
}

func TestServiceDeclaredErrorRoutesToOnErrorTarget(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{
		Name:  "DeclaredErrorFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "validate")}},
			{
				ID:          "validate",
				Title:       "ValidateOrder",
				Kind:        workflow.BlockKindService,
				Topic:       "validate-order",
				Retry:       &workflow.RetryPolicy{MaxAttempts: 3, Backoff: "1s"},
				Errors:      []workflow.CubeErrorSpec{{Name: "CustomerNotFound"}},
				ErrorRoutes: []workflow.ErrorRouteSpec{{Error: "CustomerNotFound", Target: "reject"}},
				Outgoing:    []workflow.FlowEdgeSpec{edge("validate", "done")},
			},
			{ID: "reject", Kind: workflow.BlockKindKill},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	executor := &declaredErrorExecutor{}
	service := NewService(repo, executor)
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	routed, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if executor.calls != 1 {
		t.Fatalf("declared business error should not retry, calls=%d", executor.calls)
	}
	if routed.Status != workflow.RequestStatusActive || routed.ActiveExecutions[0].BlockID != "reject" {
		t.Fatalf("expected declared error route to reject, got %+v", routed)
	}
	if !hasEvent(repo.events, workflow.EventTypeServiceTopicErrorRouted) {
		t.Fatalf("expected service error routed event, got %+v", repo.events)
	}
	if got := routed.Blocks["validate"].LastError; got != "ValidateOrder.CustomerNotFound" {
		t.Fatalf("unexpected last error %q", got)
	}
}

func TestServiceFailWithoutOnFailMarksRequestFailed(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{
		Name:  "FailFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "charge")}},
			{ID: "charge", Kind: workflow.BlockKindService, Topic: "charge", Outgoing: []workflow.FlowEdgeSpec{edge("charge", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo, failExecutor{})
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	failed, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if failed.Status != workflow.RequestStatusFailed || failed.Incident != nil {
		t.Fatalf("expected failed request without incident, got %+v", failed)
	}
}

func TestHandleReceiveCompletesWaitingExecution(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{
		Name: "ReceiveFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{
			workflow.SchemaKeyType: string(workflow.SchemaTypeObject),
		}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "approval")}},
			{ID: "approval", Kind: workflow.BlockKindReceive, Topic: "approval-received", Outgoing: []workflow.FlowEdgeSpec{edge("approval", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo, noopExecutor{})

	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if len(waiting.ActiveExecutions) != 1 || waiting.ActiveExecutions[0].Status != workflow.ExecutionStatusWaiting {
		t.Fatalf("expected waiting execution, got %+v", waiting.ActiveExecutions)
	}
	if !hasEvent(repo.events, workflow.EventTypeStepWaiting) {
		t.Fatalf("expected receive waiting event, got %+v", repo.events)
	}
	waitingRevision := waiting.Revision
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	stillWaiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if stillWaiting.Revision != waitingRevision {
		t.Fatalf("idle receive wait tick should not change revision: before=%d after=%d", waitingRevision, stillWaiting.Revision)
	}

	received, err := service.HandleReceive(ctx, request.RequestID, stillWaiting.ActiveExecutions[0].ExecutionID, "approval-received", map[string]any{"approved": true}, "receive")
	if err != nil {
		t.Fatal(err)
	}
	if value, ok := workflow.Get(received.Context, "approved"); !ok || value != true {
		t.Fatalf("receive payload was not merged into context: %+v", received.Context)
	}
	if received.ActiveExecutions[0].BlockID != "done" || received.ActiveExecutions[0].Status != workflow.ExecutionStatusActive {
		t.Fatalf("expected execution activated on done block, got %+v", received.ActiveExecutions[0])
	}
	if !hasEvent(repo.events, workflow.EventTypeReceiveMessageAccepted) {
		t.Fatalf("expected receive accepted event, got %+v", repo.events)
	}
}

func TestRequestAdvancesOnPinnedWorkflowSnapshotAfterPublish(t *testing.T) {
	ctx := context.Background()
	oldDefinition := workflow.WorkflowDefinition{
		Name: "PinnedFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{
			workflow.SchemaKeyType: string(workflow.SchemaTypeObject),
		}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "old-service")}},
			{ID: "old-service", Kind: workflow.BlockKindService, Topic: "old-service", Outgoing: []workflow.FlowEdgeSpec{edge("old-service", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	newDefinition := workflow.WorkflowDefinition{
		Name: "PinnedFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{
			workflow.SchemaKeyType: string(workflow.SchemaTypeObject),
		}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "inserted-service")}},
			{ID: "inserted-service", Kind: workflow.BlockKindService, Topic: "inserted-service", Outgoing: []workflow.FlowEdgeSpec{edge("inserted-service", "old-service")}},
			{ID: "old-service", Kind: workflow.BlockKindService, Topic: "old-service", Outgoing: []workflow.FlowEdgeSpec{edge("old-service", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, oldDefinition)
	service := NewService(repo, noopExecutor{})

	oldRequest, err := service.CreateRequest(ctx, map[string]any{}, "old-create")
	if err != nil {
		t.Fatal(err)
	}
	published, err := service.publishWorkflowForTest(ctx, newDefinition, "benchmark-with-inserted-service", SourceMetadataForContent([]byte("benchmark-with-inserted-service")))
	if err != nil {
		t.Fatal(err)
	}
	if published.CommitHash == oldRequest.WorkflowCommitHash {
		t.Fatalf("expected new workflow commit hash, got %q", published.CommitHash)
	}
	newRequest, err := service.CreateRequest(ctx, map[string]any{}, "new-create")
	if err != nil {
		t.Fatal(err)
	}

	if err := service.AdvanceRequest(ctx, oldRequest.RequestID); err != nil {
		t.Fatal(err)
	}
	oldAfterAdvance, err := service.GetRequest(ctx, oldRequest.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if oldAfterAdvance.ActiveExecutions[0].BlockID != "old-service" {
		t.Fatalf("old request should stay on original graph, got %+v", oldAfterAdvance.ActiveExecutions[0])
	}

	if err := service.AdvanceRequest(ctx, newRequest.RequestID); err != nil {
		t.Fatal(err)
	}
	newAfterAdvance, err := service.GetRequest(ctx, newRequest.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if newAfterAdvance.ActiveExecutions[0].BlockID != "inserted-service" {
		t.Fatalf("new request should use active graph, got %+v", newAfterAdvance.ActiveExecutions[0])
	}
}

func TestRequestsPinSnapshotIDWhenGitCommitIsShared(t *testing.T) {
	ctx := context.Background()
	oldDefinition := workflow.WorkflowDefinition{
		Name:  "SameCommitFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "old-service")}},
			{ID: "old-service", Kind: workflow.BlockKindService, Topic: "old-service", Outgoing: []workflow.FlowEdgeSpec{edge("old-service", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	newDefinition := workflow.WorkflowDefinition{
		Name:  "SameCommitFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "new-service")}},
			{ID: "new-service", Kind: workflow.BlockKindService, Topic: "new-service", Outgoing: []workflow.FlowEdgeSpec{edge("new-service", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, oldDefinition)
	service := NewService(repo, noopExecutor{})
	oldSnapshot, err := service.ActiveWorkflow(ctx)
	if err != nil {
		t.Fatal(err)
	}
	oldRequest, err := service.CreateRequest(ctx, map[string]any{}, "old-create")
	if err != nil {
		t.Fatal(err)
	}
	source := SourceMetadata{
		CommitHash:      oldSnapshot.CommitHash,
		ShortCommitHash: oldSnapshot.ShortCommitHash,
		SourceRef:       "same-commit-v2.orq",
		SourceGraphHash: "same-commit-v2-graph",
		SourceGraph:     []workflow.SourceGraphFile{{Ref: "same-commit-v2.orq", Hash: "same-commit-v2-source"}},
	}
	newSnapshot, err := service.publishWorkflowForTest(ctx, newDefinition, "same commit v2", source)
	if err != nil {
		t.Fatal(err)
	}
	if newSnapshot.CommitHash != oldSnapshot.CommitHash || newSnapshot.SnapshotID == oldSnapshot.SnapshotID {
		t.Fatalf("expected shared commit with distinct snapshots: old=%+v new=%+v", oldSnapshot, newSnapshot)
	}
	newRequest, err := service.CreateRequest(ctx, map[string]any{}, "new-create")
	if err != nil {
		t.Fatal(err)
	}

	if err := service.AdvanceRequest(ctx, oldRequest.RequestID); err != nil {
		t.Fatal(err)
	}
	oldAfterAdvance, err := service.GetRequest(ctx, oldRequest.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if oldAfterAdvance.WorkflowSnapshotID != oldSnapshot.SnapshotID || oldAfterAdvance.ActiveExecutions[0].BlockID != "old-service" {
		t.Fatalf("old request should stay pinned to original snapshot, got %+v", oldAfterAdvance)
	}
	if err := service.AdvanceRequest(ctx, newRequest.RequestID); err != nil {
		t.Fatal(err)
	}
	newAfterAdvance, err := service.GetRequest(ctx, newRequest.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if newAfterAdvance.WorkflowSnapshotID != newSnapshot.SnapshotID || newAfterAdvance.ActiveExecutions[0].BlockID != "new-service" {
		t.Fatalf("new request should pin active snapshot, got %+v", newAfterAdvance)
	}
}

func TestHandleReceiveUsesPinnedWorkflowSnapshotAfterPublish(t *testing.T) {
	ctx := context.Background()
	oldDefinition := workflow.WorkflowDefinition{
		Name: "PinnedReceiveFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{
			workflow.SchemaKeyType: string(workflow.SchemaTypeObject),
		}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "approval")}},
			{ID: "approval", Kind: workflow.BlockKindReceive, Topic: "approval-v1", Outgoing: []workflow.FlowEdgeSpec{edge("approval", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	newDefinition := workflow.WorkflowDefinition{
		Name: "PinnedReceiveFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{
			workflow.SchemaKeyType: string(workflow.SchemaTypeObject),
		}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "approval")}},
			{ID: "approval", Kind: workflow.BlockKindReceive, Topic: "approval-v2", Outgoing: []workflow.FlowEdgeSpec{edge("approval", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, oldDefinition)
	service := NewService(repo, noopExecutor{})
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if waiting.ActiveExecutions[0].WaitingTopic != "approval-v1" {
		t.Fatalf("expected old waiting topic, got %+v", waiting.ActiveExecutions[0])
	}
	if _, err := service.publishWorkflowForTest(ctx, newDefinition, "benchmark-with-new-receive-topic", SourceMetadataForContent([]byte("benchmark-with-new-receive-topic"))); err != nil {
		t.Fatal(err)
	}

	received, err := service.HandleReceive(ctx, request.RequestID, waiting.ActiveExecutions[0].ExecutionID, "approval-v1", map[string]any{"approved": true}, "receive")
	if err != nil {
		t.Fatal(err)
	}
	if received.ActiveExecutions[0].BlockID != "done" {
		t.Fatalf("expected old graph next block, got %+v", received.ActiveExecutions[0])
	}
}

func TestApplyOperatorActionCancelAndRestart(t *testing.T) {
	ctx := context.Background()
	service := benchmarkService(t)
	request, err := service.CreateRequest(ctx, benchmarkPayload("customer-1"), "create")
	if err != nil {
		t.Fatal(err)
	}

	cancelled, err := service.ApplyOperatorAction(ctx, request.RequestID, OperatorAction{Action: string(OperatorActionCancel), ExpectedRevision: request.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != workflow.RequestStatusCancelled {
		t.Fatalf("expected cancelled request, got %s", cancelled.Status)
	}
	if cancelled.ActiveExecutions[0].Status != workflow.ExecutionStatusCancelled || cancelled.Blocks["start"].Status != workflow.BlockRuntimeStatusCancelled {
		t.Fatalf("expected cancelled execution and block state, got request=%+v block=%+v", cancelled.ActiveExecutions[0], cancelled.Blocks["start"])
	}

	repo := newBenchmarkRepo(t, benchmarkDefinition())
	service = NewService(repo, failingExecutor{})
	request, err = service.CreateRequest(ctx, benchmarkPayload("customer-2"), "create")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	incident, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if incident.Status != workflow.RequestStatusIncidentRestartable {
		t.Fatalf("expected incident, got %+v", incident)
	}

	restarted, err := service.ApplyOperatorAction(ctx, request.RequestID, OperatorAction{Action: string(OperatorActionRestart), ExecutionID: incident.Incident.ExecutionID})
	if err != nil {
		t.Fatal(err)
	}
	if restarted.Status != workflow.RequestStatusActive || restarted.Incident != nil {
		t.Fatalf("expected restarted active request, got %+v", restarted)
	}
}

func TestTopicUsagesReportsDeprecatedAndPinnedActiveRequests(t *testing.T) {
	ctx := context.Background()
	definition := workflow.WorkflowDefinition{
		Name: "TopicFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{
			workflow.SchemaKeyType: string(workflow.SchemaTypeObject),
		}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "approval")}},
			{ID: "approval", Title: "ApproveOrderReceiver", Kind: workflow.BlockKindReceive, Topic: "approve-order-receiver", Backend: "orders", Deprecated: "Use ApproveOrderReceiverV2", Outgoing: []workflow.FlowEdgeSpec{edge("approval", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	repo.snapshots[repo.activeSnapshotID] = mustSnapshotWithSource(t, repo.snapshots[repo.activeSnapshotID], `syntax = "orq/v1";
package demo.orders.v1;

backends {
  orders @default;
  risk;
}

command ApproveOrder {
  id: string = 1;
}

receiver ApproveOrderReceiver {
  @deprecated(reason="Use ApproveOrderReceiverV2")
  accepts ApproveOrder;
}

cube ValidateOrder {
  @deprecated(reason="Use ValidateOrderV2")
  backend = risk
  input ApproveOrder;
  output ApproveOrder;
}
`)
	service := NewService(repo, noopExecutor{})
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}

	usages, err := service.TopicUsages(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byTopic := map[string]TopicUsage{}
	for _, usage := range usages {
		byTopic[usage.Topic] = usage
	}
	if got := byTopic["approve-order-receiver"]; got.SafeToRemove || got.WaitingRequests != 1 || got.Deprecated != "Use ApproveOrderReceiverV2" || got.Backend != "orders" {
		t.Fatalf("unexpected receiver usage: %+v", got)
	}
	if got := byTopic["validate-order"]; !got.SafeToRemove || got.Deprecated != "Use ValidateOrderV2" || got.Backend != "risk" {
		t.Fatalf("unexpected unused deprecated cube usage: %+v", got)
	}
}

func TestTeleportRequestCanSwitchWorkflowSnapshot(t *testing.T) {
	ctx := context.Background()
	oldDefinition := workflow.WorkflowDefinition{
		Name:  "TeleportFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "old-review")}},
			{ID: "old-review", Kind: workflow.BlockKindTask, Outgoing: []workflow.FlowEdgeSpec{edge("old-review", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	newDefinition := workflow.WorkflowDefinition{
		Name:  "TeleportFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "manual-review")}},
			{ID: "manual-review", Kind: workflow.BlockKindTask, Outgoing: []workflow.FlowEdgeSpec{edge("manual-review", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, oldDefinition)
	service := NewService(repo, noopExecutor{})
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	published, err := service.publishWorkflowForTest(ctx, newDefinition, "teleport-v2", SourceMetadataForContent([]byte("teleport-v2")))
	if err != nil {
		t.Fatal(err)
	}
	teleported, err := service.TeleportRequest(ctx, request.RequestID, TeleportInput{TargetWorkflowCommitHash: published.CommitHash, TargetBlockID: "manual-review"}, "teleport")
	if err != nil {
		t.Fatal(err)
	}
	if teleported.WorkflowCommitHash != published.CommitHash || len(teleported.ActiveExecutions) != 1 {
		t.Fatalf("unexpected teleported request: %+v", teleported)
	}
	latest := teleported.ActiveExecutions[0]
	if latest.BlockID != "manual-review" || latest.Status != workflow.ExecutionStatusActive {
		t.Fatalf("unexpected teleported execution: %+v", latest)
	}
	if got, _ := workflow.Get(teleported.Context, "_orqflow.workflow.commitHash"); got != published.CommitHash {
		t.Fatalf("workflow.commitHash not updated: %+v", teleported.Context)
	}
}

func mustSnapshotWithSource(t *testing.T, version WorkflowSnapshot, source string) WorkflowSnapshot {
	t.Helper()
	version.SourceContract = source
	return version
}

type failingExecutor struct{}

func (failingExecutor) Execute(context.Context, WorkflowSnapshot, Request, ExecutionState, BlockSpec) (map[string]any, error) {
	return nil, errExecutorFailure
}

func (failingExecutor) Topics(definition WorkflowDefinition) []string {
	return nil
}

type failExecutor struct{}

func (failExecutor) Execute(context.Context, WorkflowSnapshot, Request, ExecutionState, BlockSpec) (map[string]any, error) {
	return nil, NewFail("business failure")
}

func (failExecutor) Topics(definition WorkflowDefinition) []string {
	return nil
}

type declaredErrorExecutor struct {
	calls int
}

func (e *declaredErrorExecutor) Execute(context.Context, WorkflowSnapshot, Request, ExecutionState, BlockSpec) (map[string]any, error) {
	e.calls++
	return nil, errString("ValidateOrder.CustomerNotFound")
}

func (e *declaredErrorExecutor) Topics(definition WorkflowDefinition) []string {
	return nil
}

type failOnceExecutor struct {
	calls int
}

func (e *failOnceExecutor) Execute(context.Context, WorkflowSnapshot, Request, ExecutionState, BlockSpec) (map[string]any, error) {
	e.calls++
	if e.calls == 1 {
		return nil, errExecutorFailure
	}
	return nil, nil
}

func (*failOnceExecutor) Topics(WorkflowDefinition) []string {
	return nil
}

type backendMissingExecutor struct{}

func (backendMissingExecutor) Execute(context.Context, WorkflowSnapshot, Request, ExecutionState, BlockSpec) (map[string]any, error) {
	return nil, workflow.ErrBackendNotConfigured
}

func (backendMissingExecutor) Topics(WorkflowDefinition) []string {
	return nil
}

type sequenceExecutor struct {
	outputs []map[string]any
	calls   int
}

func (e *sequenceExecutor) Execute(context.Context, WorkflowSnapshot, Request, ExecutionState, BlockSpec) (map[string]any, error) {
	if e.calls >= len(e.outputs) {
		e.calls++
		return nil, nil
	}
	out := e.outputs[e.calls]
	e.calls++
	return out, nil
}

func (*sequenceExecutor) Topics(WorkflowDefinition) []string {
	return nil
}

type recordingExecutor struct {
	topics    []string
	failTopic string
}

func (e *recordingExecutor) Execute(_ context.Context, _ WorkflowSnapshot, _ Request, _ ExecutionState, block BlockSpec) (map[string]any, error) {
	e.topics = append(e.topics, block.Topic)
	if block.Topic == e.failTopic {
		return nil, errString("undo failed")
	}
	return map[string]any{strings.ReplaceAll(block.Topic, "-", "_") + "_ok": true}, nil
}

func (*recordingExecutor) Topics(WorkflowDefinition) []string {
	return nil
}

func rollbackDefinition(_ bool) workflow.WorkflowDefinition {
	return workflow.WorkflowDefinition{
		Name:  "RollbackFlow",
		Entry: workflow.EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []workflow.BlockSpec{
			{ID: "start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{edge("start", "reserve-funds")}},
			{ID: "reserve-funds", Kind: workflow.BlockKindService, Topic: "reserve-funds", UndoTopic: "release-funds", Outgoing: []workflow.FlowEdgeSpec{edge("reserve-funds", "reserve-inventory")}},
			{ID: "reserve-inventory", Kind: workflow.BlockKindService, Topic: "reserve-inventory", UndoTopic: "release-inventory", Outgoing: []workflow.FlowEdgeSpec{edge("reserve-inventory", "booking-failed")}},
			{ID: "booking-failed", Kind: workflow.BlockKindEnd, EndStatus: "failure", Rollback: true},
		},
	}
}

func sameStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for index := range got {
		if got[index] != want[index] {
			return false
		}
	}
	return true
}
