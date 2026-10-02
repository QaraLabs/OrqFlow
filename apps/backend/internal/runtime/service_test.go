package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

func TestWorkflowAccessors(t *testing.T) {
	ctx := context.Background()
	service := benchmarkService(t)
	if _, err := service.ActiveWorkflow(ctx); err != nil {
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
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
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
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	job := activateJob(t, service, "flaky")
	if _, err := service.FailJob(ctx, job.IdempotencyKey, workflow.FailJobInput{LeaseToken: job.LeaseToken, Error: "temporary failure"}); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceAll(ctx); err != nil {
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
	job = activateJob(t, service, "flaky")
	if _, err := service.CompleteJob(ctx, job.IdempotencyKey, workflow.CompleteJobInput{LeaseToken: job.LeaseToken}); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceAll(ctx); err != nil {
		t.Fatal(err)
	}
	retried, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if retried.ActiveExecutions[0].BlockID != "done" {
		t.Fatalf("expected retry to succeed on done, request=%+v", retried)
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
			{ID: "review", Kind: workflow.BlockKindTask, Task: "ReviewOrder", Duration: "1h", HumanTask: &orqgraph.HumanTaskSpec{CandidateUsers: "alice,bob", FormKey: "review-form"}, Outgoing: []workflow.FlowEdgeSpec{edge("review", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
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
	execution := waiting.ActiveExecutions[0]
	if execution.Status != workflow.ExecutionStatusWaiting || execution.TaskID == "" || execution.TaskTopic != "review-order" {
		t.Fatalf("expected pending review task, got %+v", execution)
	}
	if !hasEvent(repo.events, workflow.EventTypeTaskCreated) {
		t.Fatalf("expected task_created event, got %+v", repo.events)
	}
	page, err := service.ListTasks(ctx, definition.Name, 1, 10)
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].TaskID != execution.TaskID || page.Items[0].FormKey != "review-form" || len(page.Items[0].CandidateUsers) != 2 {
		t.Fatalf("task discovery omitted active user task: page=%+v err=%v", page, err)
	}
	claimed, err := service.ClaimTask(ctx, workflow.TaskClaimInput{TaskID: execution.TaskID, ExpectedRevision: waiting.Revision, Assignee: "alice"}, "claim")
	if err != nil || claimed.ActiveExecutions[0].Assignee != "alice" {
		t.Fatalf("task claim failed: request=%+v err=%v", claimed, err)
	}
	completed, err := service.CompleteTask(ctx, workflow.TaskCompletionInput{RequestID: request.RequestID, TaskID: execution.TaskID, Topic: "review-order", ExpectedRevision: claimed.Revision, Output: map[string]any{"approved": true}}, "complete")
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
			{ID: "audit", Kind: workflow.BlockKindTask, Outgoing: []workflow.FlowEdgeSpec{{ID: "audit->join", From: "audit", To: "join", ArrivalID: "audit_done"}}},
			{ID: "notify", Kind: workflow.BlockKindTask, Outgoing: []workflow.FlowEdgeSpec{{ID: "notify->join", From: "notify", To: "join", ArrivalID: "notify_done"}}},
			{ID: "join", Kind: workflow.BlockKindJoin, JoinMode: "all", JoinArrivals: []workflow.JoinArrivalSpec{{ID: "audit_done"}, {ID: "notify_done"}}, Outgoing: []workflow.FlowEdgeSpec{edge("join", "done")}},
			{ID: "done", Kind: workflow.BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 6)
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if !hasEvent(repo.events, workflow.EventTypeJoinWaiting) {
		t.Fatalf("expected join waiting after first arrival, got events=%+v request=%+v", repo.events, waiting)
	}
	advanceRequestTimes(t, service, request.RequestID, 3)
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
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	job := activateJob(t, service, "check")
	if _, err := service.CompleteJob(ctx, job.IdempotencyKey, workflow.CompleteJobInput{LeaseToken: job.LeaseToken, Output: map[string]any{"status": "pending"}}); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceAll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	delayed, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if got := delayed.ActiveExecutions[0]; got.Status != workflow.ExecutionStatusWaiting || got.DelayedTarget != "check" || got.WakeUpAt == nil {
		t.Fatalf("expected delayed repeat route, got %+v", got)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	job = activateJob(t, service, "check")
	if _, err := service.CompleteJob(ctx, job.IdempotencyKey, workflow.CompleteJobInput{LeaseToken: job.LeaseToken, Output: map[string]any{"status": "done"}}); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceAll(ctx); err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	done, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != workflow.RequestStatusCompleted {
		t.Fatalf("expected repeat to exit and finish, got %+v", done)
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
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	job := activateJob(t, service, "charge")
	if _, err := service.FailJob(ctx, job.IdempotencyKey, workflow.FailJobInput{LeaseToken: job.LeaseToken, Error: "business failure"}); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceAll(ctx); err != nil {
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
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	job := activateJob(t, service, "validate-order")
	if _, err := service.FailJob(ctx, job.IdempotencyKey, workflow.FailJobInput{LeaseToken: job.LeaseToken, Error: "ValidateOrder.CustomerNotFound"}); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceAll(ctx); err != nil {
		t.Fatal(err)
	}
	routed, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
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
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	job := activateJob(t, service, "charge")
	if _, err := service.FailJob(ctx, job.IdempotencyKey, workflow.FailJobInput{LeaseToken: job.LeaseToken, Error: "business failure"}); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceAll(ctx); err != nil {
		t.Fatal(err)
	}
	failed, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if failed.Status != workflow.RequestStatusIncidentRestartable || failed.Incident == nil {
		t.Fatalf("expected incident without on_fail target, got %+v", failed)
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
	service := NewService(repo)

	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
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
	service := NewService(repo)

	oldRequest, err := service.CreateWorkflowRequest(ctx, oldDefinition.Name, map[string]any{}, "old-create")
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
	newRequest, err := service.CreateWorkflowRequest(ctx, newDefinition.Name, map[string]any{}, "new-create")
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
	service := NewService(repo)
	oldSnapshot, err := service.ActiveWorkflow(ctx)
	if err != nil {
		t.Fatal(err)
	}
	oldRequest, err := service.CreateWorkflowRequest(ctx, oldDefinition.Name, map[string]any{}, "old-create")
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
	newRequest, err := service.CreateWorkflowRequest(ctx, newDefinition.Name, map[string]any{}, "new-create")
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
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, oldDefinition.Name, map[string]any{}, "create")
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
	request, err := service.CreateWorkflowRequest(ctx, "BenchmarkFlow", benchmarkPayload("customer-1"), "create")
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

	definition := linearDefinition("IncidentFlow", BlockSpec{ID: "charge", Kind: BlockKindService, Topic: "charge", Outgoing: []FlowEdgeSpec{edge("charge", "done")}})
	repo := newBenchmarkRepo(t, definition)
	service = NewService(repo)
	request, err = service.CreateWorkflowRequest(ctx, definition.Name, benchmarkPayload("customer-2"), "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	job := activateJob(t, service, "charge")
	if _, err := service.FailJob(ctx, job.IdempotencyKey, workflow.FailJobInput{LeaseToken: job.LeaseToken, Error: "worker failure"}); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceAll(ctx); err != nil {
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
	if restarted.ActiveExecutions[0].Attempts != 0 || restarted.Blocks["charge"].LastError != "" {
		t.Fatalf("restart did not reset service attempt state: %+v", restarted)
	}
	if err := service.AdvanceAll(ctx); err != nil {
		t.Fatal(err)
	}
	restartedJob := activateJob(t, service, "charge")
	if restartedJob.Attempt != 1 {
		t.Fatalf("restart did not create a fresh lease cycle: old=%+v new=%+v", job, restartedJob)
	}
	if _, err := service.CompleteJob(ctx, restartedJob.IdempotencyKey, workflow.CompleteJobInput{LeaseToken: restartedJob.LeaseToken, Output: map[string]any{"ok": true}}); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceAll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceAll(ctx); err != nil {
		t.Fatal(err)
	}
	completed, err := service.GetRequest(ctx, request.RequestID)
	if err != nil || completed.Status != workflow.RequestStatusCompleted {
		t.Fatalf("restarted request did not complete: request=%+v err=%v", completed, err)
	}
}

func TestCreateWorkflowRequestUsesExactWorkflowName(t *testing.T) {
	ctx := context.Background()
	definition := benchmarkDefinition()
	repo := newBenchmarkRepo(t, definition)
	second := repo.snapshots[repo.activeWorkflowSnapshots[definition.Name]]
	second.SnapshotID = "second-workflow"
	second.Definition.Name = "benchmarkflow"
	second.PublishedAt = second.PublishedAt.Add(time.Second)
	repo.snapshots[second.SnapshotID] = second
	repo.activeWorkflowSnapshots[second.Definition.Name] = second.SnapshotID
	service := NewService(repo)

	request, err := service.CreateWorkflowRequestWithBusinessKey(ctx, "BenchmarkFlow", benchmarkPayload("customer-1"), "order-1", "create")
	if err != nil {
		t.Fatal(err)
	}
	if request.WorkflowName != "BenchmarkFlow" || request.BusinessKey != "order-1" {
		t.Fatalf("unexpected workflow request: %+v", request)
	}
	for _, workflowID := range []string{"BENCHMARKFLOW", " BenchmarkFlow "} {
		if _, err := service.CreateWorkflowRequest(ctx, workflowID, benchmarkPayload("customer-2"), "create"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("workflow lookup must be exact and case-sensitive for %q, got %v", workflowID, err)
		}
	}
}
