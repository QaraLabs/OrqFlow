package runtime

import (
	"context"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestBPMNRepeatedServiceActivationHasStableRetryIDAndFreshLoopID(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{
		Semantics: "bpmn", Name: "RepeatedServiceActivation",
		Entry: EntrySpec{Schema: map[string]any{"type": "object"}},
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "worker")}},
			{ID: "worker", Kind: BlockKindService, Topic: "repeatable", Retry: &workflow.RetryPolicy{MaxAttempts: 2}, Outgoing: []FlowEdgeSpec{edge("worker", "route")}},
			{ID: "route", Kind: BlockKindExclusiveGateway, Outgoing: []FlowEdgeSpec{{ID: "again", From: "route", To: "worker", Condition: "again == true"}, {ID: "exit", From: "route", To: "done", IsDefault: true}}},
			{ID: "done", Kind: BlockKindFinish},
		},
	}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)

	first := activateJob(t, service, "repeatable")
	if _, err := service.FailJob(ctx, first.IdempotencyKey, workflow.FailJobInput{LeaseToken: first.LeaseToken, Error: "temporary failure"}); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceAll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceAll(ctx); err != nil {
		t.Fatal(err)
	}
	retried := activateJob(t, service, "repeatable")
	if retried.IdempotencyKey != first.IdempotencyKey {
		t.Fatalf("retry changed the service idempotency key: first=%q retry=%q", first.IdempotencyKey, retried.IdempotencyKey)
	}
	if retried.Attempt != 2 {
		t.Fatalf("retry attempt = %d, want 2", retried.Attempt)
	}
	if _, err := service.CompleteJob(ctx, retried.IdempotencyKey, workflow.CompleteJobInput{LeaseToken: retried.LeaseToken, Output: map[string]any{"again": true}}); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceAll(ctx); err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)

	secondActivation := activateJob(t, service, "repeatable")
	if secondActivation.IdempotencyKey == first.IdempotencyKey {
		t.Fatalf("loop activation reused prior job idempotency key %q", first.IdempotencyKey)
	}
	if secondActivation.Attempt != 1 {
		t.Fatalf("new activation attempt = %d, want 1", secondActivation.Attempt)
	}
	if _, err := service.CompleteJob(ctx, secondActivation.IdempotencyKey, workflow.CompleteJobInput{LeaseToken: secondActivation.LeaseToken, Output: map[string]any{"again": false}}); err != nil {
		t.Fatal(err)
	}
	if err := service.AdvanceAll(ctx); err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	completed, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if completed.Status != RequestStatusCompleted {
		t.Fatalf("request did not complete after second activation: %+v", completed)
	}
}

func TestBPMNNestedSubprocessNormalEndWaitsButTerminateEndsOnlyInnerScope(t *testing.T) {
	for _, tc := range []struct {
		name          string
		innerEnd      BlockKind
		endStatus     string
		expectSlowJob bool
	}{
		{name: "normal token waits for sibling", innerEnd: BlockKindEnd, endStatus: "token", expectSlowJob: true},
		{name: "terminate cancels inner sibling", innerEnd: BlockKindKill, endStatus: "terminate", expectSlowJob: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			definition := WorkflowDefinition{
				Semantics: "bpmn", Name: "NestedEndSemantics",
				Entry: EntrySpec{Schema: map[string]any{"type": "object"}},
				Blocks: []BlockSpec{
					{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "outer")}},
					{ID: "outer", Kind: BlockKindSubprocess, ChildStart: "outer-start", Outgoing: []FlowEdgeSpec{edge("outer", "done")}},
					{ID: "outer-start", ParentID: "outer", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("outer-start", "inner")}},
					{ID: "inner", ParentID: "outer", Kind: BlockKindSubprocess, ChildStart: "inner-start", Outgoing: []FlowEdgeSpec{edge("inner", "outer-end")}},
					{ID: "inner-start", ParentID: "inner", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("inner-start", "split")}},
					{ID: "split", ParentID: "inner", Kind: BlockKindParallelGateway, Outgoing: []FlowEdgeSpec{{ID: "early", From: "split", To: "early-end"}, {ID: "slow", From: "split", To: "slow-service"}}},
					{ID: "early-end", ParentID: "inner", Kind: tc.innerEnd, EndStatus: tc.endStatus},
					{ID: "slow-service", ParentID: "inner", Kind: BlockKindService, Topic: "slow-sibling", Outgoing: []FlowEdgeSpec{edge("slow-service", "slow-end")}},
					{ID: "slow-end", ParentID: "inner", Kind: BlockKindEnd, EndStatus: "token"},
					{ID: "outer-end", ParentID: "outer", Kind: BlockKindEnd, EndStatus: "token"},
					{ID: "done", Kind: BlockKindFinish},
				},
			}
			repo := newBenchmarkRepo(t, definition)
			service := NewService(repo)
			request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
			if err != nil {
				t.Fatal(err)
			}
			advanceRequestTimes(t, service, request.RequestID, 7)

			jobs, err := service.ActivateJobs(ctx, workflow.ActivateJobsInput{WorkerID: "test-worker", Topics: []string{"slow-sibling"}, MaxJobs: 1, LeaseDuration: time.Minute})
			if err != nil {
				t.Fatal(err)
			}
			if tc.expectSlowJob && len(jobs) != 1 {
				t.Fatalf("normal token end should leave sibling service active, got %d jobs", len(jobs))
			}
			if !tc.expectSlowJob && len(jobs) != 0 {
				t.Fatalf("terminate should cancel sibling before dispatch, got %d jobs", len(jobs))
			}
			if tc.expectSlowJob {
				if _, err := service.CompleteJob(ctx, jobs[0].IdempotencyKey, workflow.CompleteJobInput{LeaseToken: jobs[0].LeaseToken}); err != nil {
					t.Fatal(err)
				}
				if err := service.AdvanceAll(ctx); err != nil {
					t.Fatal(err)
				}
			}
			advanceRequestTimes(t, service, request.RequestID, 12)
			completed, err := service.GetRequest(ctx, request.RequestID)
			if err != nil {
				t.Fatal(err)
			}
			if completed.Status != RequestStatusCompleted || completed.Blocks["done"].Status != BlockRuntimeStatusCompleted {
				t.Fatalf("inner end status %q did not complete outer flow: status=%s done=%+v active=%+v", tc.endStatus, completed.Status, completed.Blocks["done"], completed.ActiveExecutions)
			}
		})
	}
}

func TestBPMNErrorBoundaryCatchesBusinessCodeButNotTechnicalFailure(t *testing.T) {
	for _, tc := range []struct {
		name         string
		errorCode    string
		wantBoundary bool
	}{
		{name: "matching business error", errorCode: "DECLINED", wantBoundary: true},
		{name: "technical failure", errorCode: "", wantBoundary: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			definition := WorkflowDefinition{
				Semantics: "bpmn", Name: "ErrorBoundarySemantics",
				Entry: EntrySpec{Schema: map[string]any{"type": "object"}},
				Blocks: []BlockSpec{
					{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "outer")}},
					{ID: "outer", Kind: BlockKindSubprocess, ChildStart: "outer-start", Outgoing: []FlowEdgeSpec{edge("outer", "success")}},
					{ID: "outer-start", ParentID: "outer", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("outer-start", "worker")}},
					{ID: "worker", ParentID: "outer", Kind: BlockKindService, Topic: "business-check", Outgoing: []FlowEdgeSpec{edge("worker", "worker-end")}},
					{ID: "worker-end", ParentID: "outer", Kind: BlockKindEnd, EndStatus: "token"},
					{ID: "business-boundary", SourceKind: "boundaryEvent", Kind: BlockKindTask, Outgoing: []FlowEdgeSpec{edge("business-boundary", "handled")}},
					{ID: "handled", Kind: BlockKindFinish},
					{ID: "success", Kind: BlockKindFinish},
				},
				Scopes: []workflow.ScopeSpec{{ID: "outer::boundary", ActivityID: "outer", Blocks: []string{"outer", "outer-start", "worker", "worker-end"}, Interrupts: []workflow.ScopeInterruptSpec{{ID: "business-boundary", Target: "business-boundary", ErrorCode: "DECLINED"}}}},
			}
			repo := newBenchmarkRepo(t, definition)
			service := NewService(repo)
			request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
			if err != nil {
				t.Fatal(err)
			}
			advanceRequestTimes(t, service, request.RequestID, 4)
			job := activateJob(t, service, "business-check")
			if _, err := service.FailJob(ctx, job.IdempotencyKey, workflow.FailJobInput{LeaseToken: job.LeaseToken, Error: "worker reported failure", ErrorCode: tc.errorCode}); err != nil {
				t.Fatal(err)
			}
			for range 3 {
				if err := service.AdvanceAll(ctx); err != nil {
					t.Fatal(err)
				}
			}
			got, err := service.GetRequest(ctx, request.RequestID)
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantBoundary {
				if got.Status == RequestStatusIncidentRestartable || !hasEvent(repo.events, workflow.EventTypeScopeInterrupted) || got.Blocks["business-boundary"].Status != BlockRuntimeStatusCompleted || got.Blocks["handled"].Status != BlockRuntimeStatusCompleted {
					t.Fatalf("matching business code did not route through boundary: status=%s incident=%+v events=%+v blocks=%+v", got.Status, got.Incident, repo.events, got.Blocks)
				}
			} else {
				if got.Status != RequestStatusIncidentRestartable || got.Incident == nil || got.Incident.BlockID != "worker" || hasEvent(repo.events, workflow.EventTypeScopeInterrupted) {
					t.Fatalf("technical failure must create an incident without entering business boundary: status=%s incident=%+v events=%+v", got.Status, got.Incident, repo.events)
				}
			}
		})
	}
}
