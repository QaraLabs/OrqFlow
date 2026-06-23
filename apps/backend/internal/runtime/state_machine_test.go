package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestServiceEmptyBootstrapSummaryAndRepositoryErrors(t *testing.T) {
	ctx := context.Background()
	repo := newRuntimeTestRepo(t, nil)
	repo.activeErr = ErrNoActiveWorkflow
	service := NewService(repo, noopExecutor{})

	if err := service.BootstrapEmpty(ctx); err != nil {
		t.Fatal(err)
	}
	if repo.bootstrapStatus == nil || repo.bootstrapStatus.Healthy != true || repo.bootstrapStatus.LastError != ErrNoActiveWorkflow.Error() {
		t.Fatalf("unexpected bootstrap status: %+v", repo.bootstrapStatus)
	}
	if requests, err := service.ListRequests(ctx, true, 100); err != nil || len(requests) != 0 {
		t.Fatalf("unexpected requests=%+v err=%v", requests, err)
	}
	summary, err := service.RuntimeSummary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if summary.WorkflowDefinition.Blocks == nil || len(summary.WorkflowDefinition.Blocks) != 0 || len(summary.ServiceTopics) != 0 {
		t.Fatalf("expected empty workflow summary, got %+v", summary)
	}

	repo.activeErr = errString("active failed")
	if _, err := service.RuntimeSummary(ctx); !errors.Is(err, repo.activeErr) {
		t.Fatalf("expected active snapshot error, got %v", err)
	}
	repo.activeErr = ErrNoActiveWorkflow
	repo.listErr = errString("list failed")
	if _, err := service.RuntimeSummary(ctx); !errors.Is(err, repo.listErr) {
		t.Fatalf("expected list error, got %v", err)
	}

	repo.listErr = nil
	if err := service.MarkWorkflowDeploymentError(ctx, errString("deploy failed")); err != nil {
		t.Fatal(err)
	}
	if repo.status.Healthy || repo.status.LastError != "deploy failed" {
		t.Fatalf("deployment error did not update runtime status: %+v", repo.status)
	}
}

func TestAdvanceAllHandlesNoActiveWorkflowAndListErrors(t *testing.T) {
	ctx := context.Background()
	repo := newRuntimeTestRepo(t, nil)
	repo.activeErr = ErrNoActiveWorkflow
	service := NewService(repo, noopExecutor{})
	if err := service.AdvanceAll(ctx); err != nil {
		t.Fatalf("no active workflow should be ignored, got %v", err)
	}

	repo = newRuntimeTestRepo(t, ptrValue(benchmarkDefinition()))
	service = NewService(repo, noopExecutor{})
	repo.claimErr = errString("claim failed")
	if err := service.AdvanceAll(ctx); !errors.Is(err, repo.claimErr) {
		t.Fatalf("expected claim error, got %v", err)
	}
}

func TestClaimReadyExecutionsLeasesEachExecutionOnce(t *testing.T) {
	ctx := context.Background()
	repo := newBenchmarkRepo(t, benchmarkDefinition())
	service := NewService(repo, noopExecutor{})
	request, err := service.CreateRequest(ctx, benchmarkPayload("customer-1"), "create")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	first, err := repo.ClaimReadyExecutions(ctx, "worker-a", 1, now.Add(time.Minute), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || first[0].RequestID != request.RequestID || first[0].Status != WorkflowExecutionStatusLeased {
		t.Fatalf("unexpected first claim: %+v", first)
	}
	second, err := repo.ClaimReadyExecutions(ctx, "worker-b", 1, now.Add(time.Minute), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 0 {
		t.Fatalf("active lease should block second claim, got %+v", second)
	}
	expired, err := repo.ClaimReadyExecutions(ctx, "worker-b", 1, now.Add(2*time.Minute), now.Add(time.Minute+time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if len(expired) != 1 || expired[0].LeaseOwner != "worker-b" {
		t.Fatalf("expired lease should be reclaimable, got %+v", expired)
	}
}

func TestCompletedServiceCallResultSuppressesExternalCall(t *testing.T) {
	ctx := context.Background()
	definition := linearDefinition("IdempotencyFlow", BlockSpec{ID: "mutate", Kind: BlockKindService, Topic: "mutate", Outgoing: []FlowEdgeSpec{edge("mutate", "done")}})
	repo := newBenchmarkRepo(t, definition)
	executor := &countingExecutor{mutations: map[string]any{"status": "cached"}}
	service := NewService(repo, executor)
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 1)
	request, err = service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	execution := request.ActiveExecutions[0]
	now := time.Now().UTC()
	_, _, err = repo.ReserveServiceCall(ctx, ServiceCallResult{
		IdempotencyKey: serviceCallID(request.RequestID, execution.ExecutionID, execution.BlockID),
		RequestID:      request.RequestID,
		ExecutionID:    execution.ExecutionID,
		BlockID:        execution.BlockID,
		Status:         ServiceCallStatusCompleted,
		Response:       map[string]any{"status": "cached"},
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 1)
	if executor.calls != 0 {
		t.Fatalf("expected cached service result to suppress external call, got %d calls", executor.calls)
	}
	loaded, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Context["status"] != "cached" {
		t.Fatalf("expected cached mutation, got %+v", loaded.Context)
	}
	advanceRequestTimes(t, service, request.RequestID, 1)
	claimed, err := repo.ClaimReadyExecutions(ctx, "worker-a", 10, time.Now().Add(time.Minute), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(claimed) != 0 {
		t.Fatalf("completed request should not leave claimable executions: %+v", claimed)
	}
}

func TestDeployWorkflowLocalSourceSuccessAndError(t *testing.T) {
	ctx := context.Background()
	repo := newRuntimeTestRepo(t, nil)
	repo.activeErr = ErrNoActiveWorkflow
	service := NewService(repo, noopExecutor{})
	workflowPath := filepath.ToSlash(filepath.Join(t.TempDir(), "deploy.orq"))
	content := deployWorkflowTestContent()
	if err := os.WriteFile(workflowPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	deployment, err := service.DeployWorkflow(ctx, CreateDeploymentInput{
		Source: workflow.DeploymentSource{Type: "local", Path: workflowPath, Content: content},
		Actor:  "tester",
	})
	if err != nil {
		t.Fatal(err)
	}
	if deployment.Status != WorkflowDeploymentStatusActive || deployment.Snapshot.Definition.Name != "DeployFlow" {
		t.Fatalf("unexpected deployment: %+v", deployment)
	}
	if deployment.Source.Content != "" || !strings.HasPrefix(deployment.Source.CommitHash, "local:") || deployment.Source.ShortCommitHash == "" {
		t.Fatalf("source metadata was not normalized: %+v", deployment.Source)
	}
	if len(repo.deployments) != 1 || repo.deployments[0].Actor != "tester" {
		t.Fatalf("deployment was not recorded: %+v", repo.deployments)
	}
	repo.activeErr = nil
	activeAfterFirstDeploy, err := service.ActiveWorkflow(ctx)
	if err != nil {
		t.Fatal(err)
	}
	unchanged, err := service.DeployWorkflow(ctx, CreateDeploymentInput{
		Source: workflow.DeploymentSource{Type: "local", Path: workflowPath, Content: content},
		Actor:  "tester",
	})
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Status != WorkflowDeploymentStatusUnchanged || unchanged.Snapshot.Revision != activeAfterFirstDeploy.Revision {
		t.Fatalf("unchanged deploy should reuse active snapshot, deployment=%+v active=%+v", unchanged, activeAfterFirstDeploy)
	}

	_, err = service.DeployWorkflow(ctx, CreateDeploymentInput{
		Source: workflow.DeploymentSource{Type: "local", Path: "broken.txt", Content: content},
	})
	if err == nil {
		t.Fatal("expected invalid local source to fail")
	}
	if repo.status.Healthy || !strings.Contains(repo.status.LastError, ".orq") {
		t.Fatalf("expected runtime status to store deployment error, got %+v", repo.status)
	}
}

func TestDeployWorkflowReturnsCreateDeploymentError(t *testing.T) {
	ctx := context.Background()
	repo := newRuntimeTestRepo(t, nil)
	repo.activeErr = ErrNoActiveWorkflow
	repo.publishDeploymentErr = errString("deployment insert failed")
	service := NewService(repo, noopExecutor{})
	content := deployWorkflowTestContent()

	_, err := service.DeployWorkflow(ctx, CreateDeploymentInput{
		Source: workflow.DeploymentSource{Type: "local", Path: "workflow.orq", Content: content},
	})
	if !errors.Is(err, repo.publishDeploymentErr) {
		t.Fatalf("expected create deployment error, got %v", err)
	}
	if _, activeErr := repo.ActiveSnapshot(ctx); !errors.Is(activeErr, ErrNoActiveWorkflow) {
		t.Fatalf("failed deployment should not switch active workflow, got %v", activeErr)
	}
}

func TestServiceMutationFailureCreatesIncident(t *testing.T) {
	ctx := context.Background()
	definition := linearDefinition("MutationFlow", BlockSpec{ID: "mutate", Kind: BlockKindService, Topic: "mutate", Outgoing: []FlowEdgeSpec{edge("mutate", "done")}})
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo, mutationExecutor{mutations: map[string]any{"_orqflow.workflow.commitHash": "bad"}})
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)

	incident, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if incident.Status != RequestStatusIncidentRestartable || incident.Incident == nil || incident.Incident.BlockID != "mutate" {
		t.Fatalf("expected mutation incident, got %+v", incident)
	}
	if got, _ := workflow.Get(incident.Context, "_orqflow.workflow.commitHash"); got != incident.WorkflowCommitHash {
		t.Fatalf("system metadata should keep original commit hash, got %v want %s", got, incident.WorkflowCommitHash)
	}
	for _, call := range repo.serviceCalls {
		if call.Status != ServiceCallStatusFailed {
			t.Fatalf("invalid mutations must not be cached as completed response: %+v", call)
		}
		if len(call.Response) != 0 {
			t.Fatalf("invalid mutation response leaked into service call cache: %+v", call.Response)
		}
	}
}

func TestCachedServiceMutationRejectsReservedSystemPath(t *testing.T) {
	ctx := context.Background()
	definition := linearDefinition("CachedMutationFlow", BlockSpec{ID: "mutate", Kind: BlockKindService, Topic: "mutate", Outgoing: []FlowEdgeSpec{edge("mutate", "done")}})
	repo := newBenchmarkRepo(t, definition)
	executor := &countingExecutor{mutations: map[string]any{"status": "executed"}}
	service := NewService(repo, executor)
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 1)
	request, err = service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	execution := request.ActiveExecutions[0]
	now := time.Now().UTC()
	_, _, err = repo.ReserveServiceCall(ctx, ServiceCallResult{
		IdempotencyKey: serviceCallID(request.RequestID, execution.ExecutionID, execution.BlockID),
		RequestID:      request.RequestID,
		ExecutionID:    execution.ExecutionID,
		BlockID:        execution.BlockID,
		Status:         ServiceCallStatusCompleted,
		Response:       map[string]any{"_orqflow.workflow.commitHash": "bad"},
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 1)

	incident, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if executor.calls != 0 {
		t.Fatalf("cached service result should suppress external call, got %d calls", executor.calls)
	}
	if incident.Status != RequestStatusIncidentRestartable || incident.Incident == nil || incident.Incident.BlockID != "mutate" {
		t.Fatalf("expected cached mutation incident, got %+v", incident)
	}
	if got, _ := workflow.Get(incident.Context, "_orqflow.workflow.commitHash"); got != incident.WorkflowCommitHash {
		t.Fatalf("cached system mutation should not overwrite metadata, got %v want %s", got, incident.WorkflowCommitHash)
	}
	if _, ok := incident.Context["status"]; ok {
		t.Fatalf("cached reserved mutation should not apply user mutations either: %+v", incident.Context)
	}
}

func TestExclusiveGatewayDefaultNoMatchAndConditionError(t *testing.T) {
	ctx := context.Background()
	t.Run("default", func(t *testing.T) {
		definition := gatewayDefinition([]FlowEdgeSpec{
			{ID: "route->matched", From: "route", To: "matched", Condition: `customer_id == "vip"`},
			{ID: "route->fallback", From: "route", To: "fallback", IsDefault: true},
		})
		request := runUntilGatewayRoutes(t, ctx, definition, map[string]any{"customer_id": "regular"})
		if got := request.ActiveExecutions[0].BlockID; got != "fallback" {
			t.Fatalf("expected default route, got %s", got)
		}
		if !hasEvent(request.Events, workflow.EventTypeGatewayRouted) {
			t.Fatalf("expected gateway routed event, got %+v", request.Events)
		}
	})
	t.Run("no_match", func(t *testing.T) {
		definition := gatewayDefinition([]FlowEdgeSpec{{ID: "route->matched", From: "route", To: "matched", Condition: `customer_id == "vip"`}})
		request := runUntilGatewayRoutes(t, ctx, definition, map[string]any{"customer_id": "regular"})
		if request.Status != RequestStatusIncidentRestartable || request.Incident == nil || !strings.Contains(request.Incident.Reason, "no default route") {
			t.Fatalf("expected no default route incident, got %+v", request)
		}
	})
	t.Run("condition_error", func(t *testing.T) {
		definition := gatewayDefinition([]FlowEdgeSpec{{ID: "route->broken", From: "route", To: "matched", Condition: `missing_path > 1`}})
		request := runUntilGatewayRoutes(t, ctx, definition, map[string]any{"customer_id": "regular"})
		if request.Status != RequestStatusIncidentRestartable || request.Incident == nil || !strings.Contains(request.Incident.Reason, "route->broken") {
			t.Fatalf("expected condition error incident, got %+v", request)
		}
	})
}

func TestLoopGatewayRoutesRepeatAndExit(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{
		Name:  "LoopFlow",
		Entry: EntrySpec{Schema: map[string]any{"type": "object"}},
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "route")}},
			{ID: "route", Kind: BlockKindLoopGateway, Gateway: &GatewaySpec{Mode: workflow.GatewayModeLoop}, Outgoing: []FlowEdgeSpec{
				{ID: "route->repeat", From: "route", To: "work", Condition: `status == "retry"`, LoopRole: workflow.LoopRoleRepeat},
				{ID: "route->exit", From: "route", To: "done", IsDefault: true, LoopRole: workflow.LoopRoleExit},
			}},
			{ID: "work", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{edge("work", "route")}},
			{ID: "done", Kind: BlockKindFinish},
		},
	}

	repeat := runUntilGatewayRoutes(t, ctx, definition, map[string]any{"status": "retry"})
	if got := repeat.ActiveExecutions[0].BlockID; got != "work" {
		t.Fatalf("expected repeat route to work, got %s", got)
	}
	if !hasEvent(repeat.Events, workflow.EventTypeLoopRouted) {
		t.Fatalf("expected loop_routed event, got %+v", repeat.Events)
	}

	exit := runUntilGatewayRoutes(t, ctx, definition, map[string]any{"status": "done"})
	if got := exit.ActiveExecutions[0].BlockID; got != "done" {
		t.Fatalf("expected exit route to done, got %s", got)
	}
}

func TestParallelGatewayFansOutExecutionTokens(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{
		Name:  "ParallelFlow",
		Entry: EntrySpec{Schema: map[string]any{"type": "object"}},
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "fan-out")}},
			{ID: "fan-out", Kind: BlockKindParallelGateway, Gateway: &GatewaySpec{Mode: workflow.GatewayModeParallel}, Outgoing: []FlowEdgeSpec{
				{ID: "fan-out->audit-1", From: "fan-out", To: "audit"},
				{ID: "fan-out->email-2", From: "fan-out", To: "email"},
			}},
			{ID: "audit", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{edge("audit", "done")}},
			{ID: "email", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{edge("email", "done")}},
			{ID: "done", Kind: BlockKindFinish},
		},
	}
	request := runUntilGatewayRoutes(t, ctx, definition, map[string]any{})
	if len(request.ActiveExecutions) != 2 {
		t.Fatalf("expected two branch executions, got %+v", request.ActiveExecutions)
	}
	parentID := request.ActiveExecutions[0].ParentExecutionID
	if parentID == "" || request.ActiveExecutions[1].ParentExecutionID != parentID {
		t.Fatalf("expected sibling executions with same parent, got %+v", request.ActiveExecutions)
	}
	gotBlocks := map[string]bool{}
	for _, execution := range request.ActiveExecutions {
		gotBlocks[execution.BlockID] = true
	}
	if !gotBlocks["audit"] || !gotBlocks["email"] {
		t.Fatalf("expected audit and email branches, got %+v", request.ActiveExecutions)
	}
	if !hasEvent(request.Events, workflow.EventTypeParallelRouted) {
		t.Fatalf("expected parallel_routed event, got %+v", request.Events)
	}
}

func TestInclusiveGatewayFansOutMatchesAndUsesDefault(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{
		Name:  "InclusiveFlow",
		Entry: EntrySpec{Schema: map[string]any{"type": "object"}},
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "optional")}},
			{ID: "optional", Kind: BlockKindInclusiveGateway, Gateway: &GatewaySpec{Mode: workflow.GatewayModeInclusive}, Outgoing: []FlowEdgeSpec{
				{ID: "optional->email-1", From: "optional", To: "email", Condition: `needs_email == true`},
				{ID: "optional->audit-2", From: "optional", To: "audit", Condition: `needs_audit == true`},
				{ID: "optional->skip-3", From: "optional", To: "skip", IsDefault: true},
			}},
			{ID: "email", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{edge("email", "done")}},
			{ID: "audit", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{edge("audit", "done")}},
			{ID: "skip", Kind: BlockKindKill},
			{ID: "done", Kind: BlockKindFinish},
		},
	}

	matched := runUntilGatewayRoutes(t, ctx, definition, map[string]any{"needs_email": true, "needs_audit": true})
	if len(matched.ActiveExecutions) != 2 {
		t.Fatalf("expected two matched executions, got %+v", matched.ActiveExecutions)
	}
	gotBlocks := map[string]bool{}
	for _, execution := range matched.ActiveExecutions {
		gotBlocks[execution.BlockID] = true
		if execution.ParentExecutionID == "" {
			t.Fatalf("expected child execution parent id, got %+v", execution)
		}
	}
	if !gotBlocks["email"] || !gotBlocks["audit"] || gotBlocks["skip"] {
		t.Fatalf("expected email and audit branches only, got %+v", matched.ActiveExecutions)
	}
	if !hasEvent(matched.Events, workflow.EventTypeInclusiveRouted) {
		t.Fatalf("expected inclusive_routed event, got %+v", matched.Events)
	}

	fallback := runUntilGatewayRoutes(t, ctx, definition, map[string]any{"needs_email": false, "needs_audit": false})
	if len(fallback.ActiveExecutions) != 1 || fallback.ActiveExecutions[0].BlockID != "skip" {
		t.Fatalf("expected default skip branch, got %+v", fallback.ActiveExecutions)
	}
}

func TestInclusiveGatewayConditionErrorIncidentsBeforeFanOut(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{
		Name:  "InclusiveFlow",
		Entry: EntrySpec{Schema: map[string]any{"type": "object"}},
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "optional")}},
			{ID: "optional", Kind: BlockKindInclusiveGateway, Gateway: &GatewaySpec{Mode: workflow.GatewayModeInclusive}, Outgoing: []FlowEdgeSpec{
				{ID: "optional->broken-1", From: "optional", To: "email", Condition: `missing_path > 1`},
				{ID: "optional->skip-2", From: "optional", To: "skip", IsDefault: true},
			}},
			{ID: "email", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{edge("email", "done")}},
			{ID: "skip", Kind: BlockKindKill},
			{ID: "done", Kind: BlockKindFinish},
		},
	}
	request := runUntilGatewayRoutes(t, ctx, definition, map[string]any{})
	if request.Status != RequestStatusIncidentRestartable || request.Incident == nil || !strings.Contains(request.Incident.Reason, "optional->broken-1") {
		t.Fatalf("expected inclusive condition incident, got %+v", request)
	}
	if len(request.ActiveExecutions) != 1 || request.ActiveExecutions[0].BlockID != "optional" {
		t.Fatalf("expected original execution to stay incident at gateway, got %+v", request.ActiveExecutions)
	}
}

func TestUnsupportedDocumentedKindCreatesIncident(t *testing.T) {
	ctx := context.Background()
	definition := linearDefinition("SubprocessFlow", BlockSpec{ID: "subprocess", Kind: workflow.BlockKindSubprocess, Outgoing: []FlowEdgeSpec{edge("subprocess", "done")}})
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo, noopExecutor{})
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)

	incident, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if incident.Status != RequestStatusIncidentRestartable || incident.Incident == nil || incident.Incident.BlockID != "subprocess" {
		t.Fatalf("expected unsupported kind incident, got %+v", incident)
	}
	if !hasEvent(repo.events, workflow.EventTypeIncidentCreated) {
		t.Fatalf("expected incident event, got %+v", repo.events)
	}
}

func TestInvalidTimerDurationCreatesIncident(t *testing.T) {
	ctx := context.Background()
	definition := linearDefinition("TimerIncidentFlow", BlockSpec{ID: "timer", Kind: BlockKindTimer, Duration: "not-a-duration", Outgoing: []FlowEdgeSpec{edge("timer", "done")}})
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo, noopExecutor{})
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)

	incident, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if incident.Status != RequestStatusIncidentRestartable || incident.Incident == nil || incident.Incident.BlockID != "timer" {
		t.Fatalf("expected timer incident, got %+v", incident)
	}
}

func TestFinishCancelsSiblingExecutionAndKillCompletesRequest(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	definition := WorkflowDefinition{
		Name:  "SiblingFlow",
		Entry: EntrySpec{Schema: map[string]any{"type": "object"}},
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "done")}},
			{ID: "done", Kind: BlockKindFinish},
			{ID: "wait", Kind: BlockKindReceive, Topic: "wait", Outgoing: []FlowEdgeSpec{edge("wait", "done")}},
			{ID: "kill", Kind: BlockKindKill},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	snapshot := repo.snapshots[repo.activeSnapshotID]
	request := Request{
		RequestID:          "req-siblings",
		WorkflowName:       snapshot.Definition.Name,
		WorkflowSnapshotID: snapshot.SnapshotID,
		WorkflowCommitHash: snapshot.CommitHash,
		Status:             RequestStatusActive,
		Context:            map[string]any{},
		Blocks: map[string]BlockState{
			"done": {BlockID: "done", Status: BlockRuntimeStatusActive, ExecutionID: "finish-exec", ActivatedAt: &now},
			"wait": {BlockID: "wait", Status: BlockRuntimeStatusWaiting, ExecutionID: "wait-exec", ActivatedAt: &now},
		},
		ActiveExecutions: []ExecutionState{
			{ExecutionID: "finish-exec", BlockID: "done", Status: ExecutionStatusActive, StartedAt: now, UpdatedAt: now},
			{ExecutionID: "wait-exec", BlockID: "wait", Status: ExecutionStatusWaiting, StartedAt: now, UpdatedAt: now},
		},
		Revision:  initialRequestRevision,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := repo.CreateRequest(ctx, request, nil); err != nil {
		t.Fatal(err)
	}
	service := NewService(repo, noopExecutor{})
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	completed, err := repo.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if completed.Status != RequestStatusCompleted || len(completed.ActiveExecutions) != 0 {
		t.Fatalf("finish should complete request and filter sibling executions, got %+v", completed)
	}
	if !hasEvent(repo.events, workflow.EventTypeExecutionCancelledByFinish) {
		t.Fatalf("expected sibling cancellation event, got %+v", repo.events)
	}

	killRequest := request
	killRequest.RequestID = "req-kill"
	killRequest.Blocks = map[string]BlockState{"kill": {BlockID: "kill", Status: BlockRuntimeStatusActive, ExecutionID: "kill-exec", ActivatedAt: &now}}
	killRequest.ActiveExecutions = []ExecutionState{{ExecutionID: "kill-exec", BlockID: "kill", Status: ExecutionStatusActive, StartedAt: now, UpdatedAt: now}}
	if err := repo.CreateRequest(ctx, killRequest, nil); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceRequest(ctx, killRequest.RequestID); err != nil {
		t.Fatal(err)
	}
	killed, err := repo.GetRequest(ctx, killRequest.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if killed.Status != RequestStatusCompleted || len(killed.ActiveExecutions) != 0 {
		t.Fatalf("kill terminal should complete request after filtering killed token, got %+v", killed)
	}
	if !hasEvent(repo.events, workflow.EventTypeTokenKilled) {
		t.Fatalf("expected kill event, got %+v", repo.events)
	}
}

func TestAdvanceRequestUsesSingleTimestampForTransitionEvents(t *testing.T) {
	ctx := context.Background()
	definition := linearDefinition("TimestampFlow", BlockSpec{ID: "work", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{edge("work", "done")}})
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo, noopExecutor{})
	request, err := service.CreateRequest(ctx, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}

	firstTransitionEvent := len(repo.events)
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	events := repo.events[firstTransitionEvent:]
	if len(events) != 2 || events[0].Type != string(workflow.EventTypeStepCompleted) || events[1].Type != string(workflow.EventTypeStepActivated) {
		t.Fatalf("unexpected transition events: %+v", events)
	}
	if !events[0].OccurredAt.Equal(events[1].OccurredAt) {
		t.Fatalf("transition events should share timestamp: %+v", events)
	}

	advanced, err := repo.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	completedAt := advanced.Blocks["start"].CompletedAt
	activatedAt := advanced.Blocks["work"].ActivatedAt
	if completedAt == nil || activatedAt == nil {
		t.Fatalf("expected transition block timestamps: %+v", advanced.Blocks)
	}
	if !events[0].OccurredAt.Equal(*completedAt) || !events[0].OccurredAt.Equal(*activatedAt) {
		t.Fatalf("event timestamp should match transition state: events=%+v blocks=%+v", events, advanced.Blocks)
	}
}

func TestFailErrorHelpers(t *testing.T) {
	cause := errString("card declined")
	failed := Fail(cause)
	if failed.Error() != "card declined" || !errors.Is(failed, cause) {
		t.Fatalf("unexpected Fail wrapper: %v unwrap=%v", failed, errors.Unwrap(failed))
	}
	if reason, ok := failReason(failed); !ok || reason != "card declined" {
		t.Fatalf("unexpected fail reason: %q %v", reason, ok)
	}
	if !errors.Is(failed, FailError{}) {
		t.Fatalf("FailError.Is should match FailError target")
	}
	empty := FailError{}
	if empty.Error() != "failed" {
		t.Fatalf("unexpected empty error string: %q", empty.Error())
	}
	if got := NewFail("manual review").Error(); got != "manual review" {
		t.Fatalf("unexpected NewFail error: %q", got)
	}
	if got := Fail(nil).Error(); got != "failed" {
		t.Fatalf("unexpected nil Fail error: %q", got)
	}
}

type runtimeTestRepo struct {
	*benchmarkRepo
	activeErr            error
	claimErr             error
	listErr              error
	publishDeploymentErr error
	bootstrapStatus      *RuntimeStatus
	deployments          []WorkflowDeployment
}

func newRuntimeTestRepo(tb testing.TB, definition *WorkflowDefinition) *runtimeTestRepo {
	tb.Helper()
	if definition == nil {
		return &runtimeTestRepo{benchmarkRepo: &benchmarkRepo{
			snapshots:    map[string]WorkflowSnapshot{},
			requests:     map[string]Request{},
			executions:   map[string]WorkflowExecution{},
			serviceCalls: map[string]ServiceCallResult{},
		}}
	}
	return &runtimeTestRepo{benchmarkRepo: newBenchmarkRepo(tb, *definition)}
}

func (r *runtimeTestRepo) BootstrapEmpty(_ context.Context, status RuntimeStatus) error {
	r.bootstrapStatus = &status
	r.status = status
	return nil
}

func (r *runtimeTestRepo) ActiveSnapshot(ctx context.Context) (WorkflowSnapshot, error) {
	if r.activeErr != nil {
		return WorkflowSnapshot{}, r.activeErr
	}
	return r.benchmarkRepo.ActiveSnapshot(ctx)
}

func (r *runtimeTestRepo) ListRequests(ctx context.Context, includeCompleted bool, limit int) ([]Request, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	return r.benchmarkRepo.ListRequests(ctx, includeCompleted, limit)
}

func (r *runtimeTestRepo) RequestStatusCounts(ctx context.Context) (RequestStatusCounts, error) {
	if r.listErr != nil {
		return RequestStatusCounts{}, r.listErr
	}
	return r.benchmarkRepo.RequestStatusCounts(ctx)
}

func (r *runtimeTestRepo) ClaimReadyExecutions(ctx context.Context, owner string, limit int, leaseExpiresAt time.Time, now time.Time) ([]WorkflowExecution, error) {
	if r.claimErr != nil {
		return nil, r.claimErr
	}
	return r.benchmarkRepo.ClaimReadyExecutions(ctx, owner, limit, leaseExpiresAt, now)
}

func (r *runtimeTestRepo) PublishDeployment(ctx context.Context, snapshot WorkflowSnapshot, status RuntimeStatus, deployment WorkflowDeployment) error {
	if r.publishDeploymentErr != nil {
		return r.publishDeploymentErr
	}
	r.deployments = append(r.deployments, deployment)
	return r.benchmarkRepo.PublishDeployment(ctx, snapshot, status, deployment)
}

func linearDefinition(name string, middle BlockSpec) WorkflowDefinition {
	return WorkflowDefinition{
		Name:  name,
		Entry: EntrySpec{Schema: map[string]any{"type": "object"}},
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", middle.ID)}},
			middle,
			{ID: "done", Kind: BlockKindFinish},
		},
	}
}

func gatewayDefinition(outgoing []FlowEdgeSpec) WorkflowDefinition {
	return WorkflowDefinition{
		Name:  "GatewayFlow",
		Entry: EntrySpec{Schema: map[string]any{"type": "object"}},
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "route")}},
			{ID: "route", Kind: BlockKindExclusiveGateway, Gateway: &GatewaySpec{Mode: workflow.GatewayModeExclusive}, Outgoing: outgoing},
			{ID: "matched", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{edge("matched", "done")}},
			{ID: "fallback", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{edge("fallback", "done")}},
			{ID: "done", Kind: BlockKindFinish},
		},
	}
}

func runUntilGatewayRoutes(t *testing.T, ctx context.Context, definition WorkflowDefinition, payload map[string]any) Request {
	t.Helper()
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo, noopExecutor{})
	request, err := service.CreateRequest(ctx, payload, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	request, err = service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

func advanceRequestTimes(t *testing.T, service *Service, requestID string, times int) {
	t.Helper()
	for i := 0; i < times; i++ {
		if err := service.AdvanceRequest(context.Background(), requestID); err != nil {
			t.Fatal(err)
		}
	}
}

func hasEvent(events []RequestEvent, eventType workflow.EventType) bool {
	for _, event := range events {
		if event.Type == string(eventType) {
			return true
		}
	}
	return false
}

func deployWorkflowTestContent() string {
	return `syntax = "orq/v1";
package deploy.runtime.test.v1;
option go_package = "github.com/acme/deploy/runtime/testv1;testv1";

command DeployCommand {
  id: string = 1;
}

receiver DeployReceiver {
  accepts DeployCommand;
  returns DeployCommand;
}

flow DeployFlow {
  start DeployReceiver -> done;
  end ok done;
  returns start.output;
}
`
}

func ptrValue[T any](value T) *T {
	return &value
}

type mutationExecutor struct {
	mutations map[string]any
}

func (e mutationExecutor) Execute(context.Context, WorkflowSnapshot, Request, ExecutionState, BlockSpec) (map[string]any, error) {
	return e.mutations, nil
}

func (mutationExecutor) Topics(WorkflowDefinition) []string {
	return nil
}

type countingExecutor struct {
	calls     int
	mutations map[string]any
}

func (e *countingExecutor) Execute(context.Context, WorkflowSnapshot, Request, ExecutionState, BlockSpec) (map[string]any, error) {
	e.calls++
	return e.mutations, nil
}

func (*countingExecutor) Topics(WorkflowDefinition) []string {
	return nil
}
