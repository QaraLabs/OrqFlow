package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestCoverageBPMNJobFetchRefreshesProcessViewButKeepsEntryMappings(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{
		Semantics: "bpmn",
		Name:      "FetchTimeVariables",
		Entry:     EntrySpec{Schema: map[string]any{"type": "object"}},
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "subprocess")}},
			{ID: "subprocess", Kind: BlockKindSubprocess, ChildStart: "sub-start", InputMappings: []workflow.Mapping{{Name: "scopeValue", Value: "scope-entry"}}, Outgoing: []FlowEdgeSpec{edge("subprocess", "done")}},
			{ID: "sub-start", ParentID: "subprocess", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("sub-start", "split")}},
			{ID: "split", ParentID: "subprocess", Kind: BlockKindParallelGateway, Outgoing: []FlowEdgeSpec{{ID: "to-service", From: "split", To: "service"}, {ID: "to-update", From: "split", To: "update"}}},
			{ID: "service", ParentID: "subprocess", Kind: BlockKindService, Topic: "late-input", InputMappings: []workflow.Mapping{{Name: "entryValue", Expression: "${shared}"}}, Outgoing: []FlowEdgeSpec{edge("service", "service-end")}},
			{ID: "update", ParentID: "subprocess", Kind: BlockKindDefault, Set: []workflow.SetValue{{Path: "shared", Value: "after-entry"}}, Outgoing: []FlowEdgeSpec{edge("update", "update-end")}},
			{ID: "service-end", ParentID: "subprocess", Kind: BlockKindEnd, EndStatus: "token"},
			{ID: "update-end", ParentID: "subprocess", Kind: BlockKindEnd, EndStatus: "token"},
			{ID: "done", Kind: BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{"shared": "at-entry"}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 5)
	queued, err := service.ListJobs(ctx, 10)
	if err != nil || len(queued) != 1 {
		t.Fatalf("expected one reserved service task, jobs=%+v err=%v", queued, err)
	}
	if queued[0].Input["shared"] != "at-entry" || queued[0].Input["entryValue"] != "at-entry" || queued[0].Input["scopeValue"] != "scope-entry" {
		t.Fatalf("service input did not capture its entry-local values: %+v", queued[0].Input)
	}
	request, err = service.GetRequest(ctx, request.RequestID)
	if err != nil || request.Context["shared"] != "after-entry" {
		t.Fatalf("parallel token did not update process variables: context=%v err=%v", request.Context, err)
	}
	leased, err := service.ActivateJobs(ctx, workflow.ActivateJobsInput{WorkerID: "worker", Topics: []string{"late-input"}, MaxJobs: 1, LeaseDuration: time.Minute})
	if err != nil || len(leased) != 1 {
		t.Fatalf("ActivateJobs = %+v, %v", leased, err)
	}
	input := leased[0].Input
	if input["shared"] != "after-entry" || input["entryValue"] != "at-entry" || input["scopeValue"] != "scope-entry" {
		t.Fatalf("fetch view did not refresh process variables while preserving activity locals: %+v", input)
	}
	persisted, err := service.ListJobs(ctx, 10)
	if err != nil || len(persisted) != 1 || persisted[0].Input["shared"] != "after-entry" {
		t.Fatalf("refreshed leased input was not durable: jobs=%+v err=%v", persisted, err)
	}
	if err := repo.RefreshServiceJobInput(ctx, leased[0].IdempotencyKey, "stale-lease", map[string]any{"shared": "wrong"}, time.Now()); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale lease token refreshed job input: %v", err)
	}
	if _, err := service.CompleteJob(ctx, leased[0].IdempotencyKey, workflow.CompleteJobInput{LeaseToken: leased[0].LeaseToken}); err != nil {
		t.Fatal(err)
	}
}

func TestCoverageBPMNJobRefreshFailureReleasesLeaseAfterCallerCancellation(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Semantics: "bpmn", Name: "RefreshCleanup", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "work")}},
		{ID: "work", Kind: BlockKindService, Topic: "cleanup-topic", Outgoing: []FlowEdgeSpec{edge("work", "done")}},
		{ID: "done", Kind: BlockKindEnd, EndStatus: "token"},
	}}
	repo := newBenchmarkRepo(t, definition)
	baseService := NewService(repo)
	request, err := baseService.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, baseService, request.RequestID, 2)
	jobs, err := baseService.ListJobs(ctx, 10)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("queued jobs = %+v err=%v", jobs, err)
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	service := NewService(canceledRequestLookup{Repository: repo})
	if _, err := service.ActivateJobs(canceled, workflow.ActivateJobsInput{WorkerID: "worker", Topics: []string{"cleanup-topic"}, MaxJobs: 1, LeaseDuration: time.Minute}); !errors.Is(err, context.Canceled) {
		t.Fatalf("refresh with canceled lookup = %v", err)
	}
	stored, err := baseService.ListJobs(ctx, 10)
	if err != nil || len(stored) != 1 || stored[0].Status != workflow.ServiceCallStatusAvailable || stored[0].LeaseToken != "" {
		t.Fatalf("failed refresh kept a worker lease: jobs=%+v err=%v", stored, err)
	}
}

func TestCoverageBPMNJobForTerminalRequestIsReleased(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Semantics: "bpmn", Name: "TerminalJobRefresh", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "work")}},
		{ID: "work", Kind: BlockKindService, Topic: "terminal-refresh", Outgoing: []FlowEdgeSpec{edge("work", "done")}},
		{ID: "done", Kind: BlockKindEnd, EndStatus: "token"},
	}}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	repo.mu.Lock()
	terminal := repo.requests[request.RequestID]
	terminal.Status = RequestStatusCompleted
	repo.requests[request.RequestID] = terminal
	repo.mu.Unlock()
	jobs, err := service.ActivateJobs(ctx, workflow.ActivateJobsInput{WorkerID: "worker", Topics: []string{"terminal-refresh"}, MaxJobs: 1, LeaseDuration: time.Minute})
	if err != nil || len(jobs) != 0 {
		t.Fatalf("terminal request job activation = %+v, %v", jobs, err)
	}
	stored, err := service.ListJobs(ctx, 10)
	if err != nil || len(stored) != 1 || stored[0].Status != workflow.ServiceCallStatusAvailable || stored[0].LeaseToken != "" {
		t.Fatalf("terminal request retained a worker lease: jobs=%+v err=%v", stored, err)
	}
}

func TestCoverageBPMNJobFromPreviousActivationIsReleased(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Semantics: "bpmn", Name: "StaleJobActivation", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "work")}},
		{ID: "work", Kind: BlockKindService, Topic: "stale-activation", Outgoing: []FlowEdgeSpec{edge("work", "done")}},
		{ID: "done", Kind: BlockKindEnd, EndStatus: "token"},
	}}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	repo.mu.Lock()
	stale := repo.requests[request.RequestID]
	stale.ActiveExecutions[0].ActivationSequence++
	repo.requests[request.RequestID] = stale
	repo.mu.Unlock()
	jobs, err := service.ActivateJobs(ctx, workflow.ActivateJobsInput{WorkerID: "worker", Topics: []string{"stale-activation"}, MaxJobs: 1, LeaseDuration: time.Minute})
	if err != nil || len(jobs) != 0 {
		t.Fatalf("stale activation job = %+v, %v", jobs, err)
	}
	stored, err := service.ListJobs(ctx, 10)
	if err != nil || len(stored) != 1 || stored[0].Status != workflow.ServiceCallStatusAvailable || stored[0].LeaseToken != "" {
		t.Fatalf("stale activation retained a worker lease: jobs=%+v err=%v", stored, err)
	}
}

type canceledRequestLookup struct {
	Repository
}

func (r canceledRequestLookup) GetRequest(ctx context.Context, requestID string) (Request, error) {
	if err := ctx.Err(); err != nil {
		return Request{}, err
	}
	return r.Repository.GetRequest(ctx, requestID)
}
