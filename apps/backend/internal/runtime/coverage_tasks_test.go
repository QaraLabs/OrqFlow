package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

func TestCoverageHumanTaskClaimListingAndCompletion(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Name: "CoverageHumanTask", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "review")}},
		{ID: "review", Kind: BlockKindTask, Title: "Review case", Task: "Review Case", HumanTask: &orqgraph.HumanTaskSpec{Assignee: "default-user", CandidateUsers: "alice, bob; carol", CandidateGroups: "ops, finance", FormKey: "review-form", DueDate: "2026-12-01T10:00:00Z", FollowUpDate: "2026-11-30T10:00:00Z"}, Outgoing: []FlowEdgeSpec{edge("review", "done")}},
		{ID: "done", Kind: BlockKindFinish},
	}}
	service := NewService(newBenchmarkRepo(t, definition))
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	page, err := service.ListTasks(ctx, definition.Name, 0, 1000)
	if err != nil || page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("ListTasks = %+v, %v", page, err)
	}
	if empty, err := service.ListTasks(ctx, "unknown-flow", 1, 10); err != nil || empty.Total != 0 {
		t.Fatalf("empty task list = %+v, %v", empty, err)
	}
	if beyond, err := service.ListTasks(ctx, definition.Name, 2, 10); err != nil || beyond.Total != 1 || len(beyond.Items) != 0 {
		t.Fatalf("task list beyond final page = %+v, %v", beyond, err)
	}
	task := page.Items[0]
	if task.Title != "Review case" || task.Topic != "review-case" || task.Assignee != "default-user" || task.FormKey != "review-form" || len(task.CandidateUsers) != 3 || len(task.CandidateGroups) != 2 || task.DueAt == nil || task.FollowUpAt == nil {
		t.Fatalf("task metadata was not projected: %+v", task)
	}
	claimed, err := service.ClaimTask(ctx, workflow.TaskClaimInput{TaskID: task.TaskID, Assignee: "alice", ExpectedRevision: task.Revision - 1}, "stale-claim")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("stale claim revision = %v", err)
	}
	claimed, err = service.ClaimTask(ctx, workflow.TaskClaimInput{TaskID: task.TaskID, Assignee: "default-user", ExpectedRevision: task.Revision}, "claim")
	if err != nil || claimed.ActiveExecutions[0].Assignee != "default-user" {
		t.Fatalf("claim task: request=%+v err=%v", claimed, err)
	}
	claimed, err = service.ClaimTask(ctx, workflow.TaskClaimInput{TaskID: task.TaskID, Assignee: "bob", ExpectedRevision: claimed.Revision}, "reassign")
	if err != nil || claimed.ActiveExecutions[0].Assignee != "bob" {
		t.Fatalf("reassigning task = %+v, %v", claimed.ActiveExecutions, err)
	}
	if _, err := service.ClaimTask(ctx, workflow.TaskClaimInput{TaskID: "missing", Assignee: "alice"}, "missing-task"); !errors.Is(err, ErrInvalidTaskState) {
		t.Fatalf("claiming a missing task = %v", err)
	}
	if _, err := service.CompleteTask(ctx, TaskCompletionInput{RequestID: request.RequestID, TaskID: task.TaskID, Topic: "wrong-topic"}, "wrong-topic"); !errors.Is(err, ErrInvalidTaskState) {
		t.Fatalf("completing task with wrong topic = %v", err)
	}
	if _, err := service.CompleteTask(ctx, TaskCompletionInput{RequestID: request.RequestID, TaskID: task.TaskID, Topic: task.Topic, ExpectedRevision: claimed.Revision - 1}, "stale-completion"); !errors.Is(err, ErrConflict) {
		t.Fatalf("completing task with stale revision = %v", err)
	}
	if _, err := service.CompleteTask(ctx, TaskCompletionInput{RequestID: request.RequestID, TaskID: task.TaskID, Output: map[string]any{"_orqflow": map[string]any{"request": map[string]any{"requestId": "spoof"}}}}, "reserved-output"); err == nil {
		t.Fatal("DSL task completion accepted a reserved system output")
	}
	if _, err := service.CompleteTask(ctx, TaskCompletionInput{TaskID: "missing-task"}, "missing-task"); !errors.Is(err, ErrInvalidTaskState) {
		t.Fatalf("completing an unknown task without request ID = %v", err)
	}
	completed, err := service.CompleteTask(ctx, TaskCompletionInput{TaskID: task.TaskID, Topic: task.Topic, ExpectedRevision: claimed.Revision}, "complete")
	if err != nil || completed.Status != RequestStatusActive || completed.ActiveExecutions[0].BlockID != "done" {
		t.Fatalf("complete claimed task did not resume the next activity: request=%+v err=%v", completed, err)
	}
	if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	completed, err = service.GetRequest(ctx, request.RequestID)
	if err != nil || completed.Status != RequestStatusCompleted {
		t.Fatalf("resumed task workflow did not reach its finish: request=%+v err=%v", completed, err)
	}
}

func TestCoverageHumanTaskDateAndCandidateParsersRejectBadMetadata(t *testing.T) {
	if _, err := humanTaskDate("tomorrow", time.Now()); err == nil {
		t.Fatal("invalid task date was silently omitted")
	}
	parsed, err := humanTaskDate("2026-12-01T10:00:00Z", time.Now())
	if err != nil || parsed == nil || !parsed.Equal(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("valid task date = %v, %v", parsed, err)
	}
	candidates := splitTaskCandidates(" alice, ,bob;carol ")
	if len(candidates) != 3 || candidates[0] != "alice" || candidates[2] != "carol" {
		t.Fatalf("candidate parsing retained blanks or whitespace: %v", candidates)
	}
}

func TestCoverageBPMNTaskCompletionRejectsInvalidOutputMappingAtomically(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Semantics: "bpmn", Name: "InvalidTaskOutputMapping", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "review")}},
		{ID: "review", Kind: BlockKindTask, Task: "Review", OutputMappings: []workflow.Mapping{{Name: "approved", Expression: "${broken("}}, Outgoing: []FlowEdgeSpec{edge("review", "done")}},
		{ID: "done", Kind: BlockKindEnd, EndStatus: "token"},
	}}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{"stable": "before"}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil || len(waiting.ActiveExecutions) != 1 || waiting.ActiveExecutions[0].TaskID == "" {
		t.Fatalf("task did not wait for completion: request=%+v err=%v", waiting, err)
	}
	if _, err := service.CompleteTask(ctx, TaskCompletionInput{RequestID: request.RequestID, TaskID: waiting.ActiveExecutions[0].TaskID}, "bad-mapping"); err == nil {
		t.Fatal("invalid BPMN output mapping was accepted")
	}
	unchanged, err := service.GetRequest(ctx, request.RequestID)
	if err != nil || unchanged.Revision != waiting.Revision || unchanged.ActiveExecutions[0].Status != ExecutionStatusWaiting || unchanged.Context["stable"] != "before" {
		t.Fatalf("failed mapping partially completed task: request=%+v err=%v", unchanged, err)
	}
}

func TestCoverageBPMNTaskCompletionAppliesOutputMapping(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Semantics: "bpmn", Name: "TaskOutputMapping", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "review")}},
		{ID: "review", Kind: BlockKindTask, Task: "Review", OutputMappings: []workflow.Mapping{{Name: "decision", Expression: "${response}"}}, Outgoing: []FlowEdgeSpec{edge("review", "done")}},
		{ID: "done", Kind: BlockKindEnd, EndStatus: "token"},
	}}
	service := NewService(newBenchmarkRepo(t, definition))
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil || len(waiting.ActiveExecutions) != 1 {
		t.Fatalf("task fixture: %+v err=%v", waiting, err)
	}
	completed, err := service.CompleteTask(ctx, TaskCompletionInput{RequestID: request.RequestID, TaskID: waiting.ActiveExecutions[0].TaskID, Output: map[string]any{"response": "approved"}}, "complete")
	if err != nil || completed.Context["decision"] != "approved" || completed.ActiveExecutions[0].BlockID != "done" {
		t.Fatalf("BPMN task mapping result = %+v err=%v", completed, err)
	}
}

func TestCoverageTaskWithoutContinuationCannotBeCompleted(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Name: "TaskWithoutContinuation", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "review")}},
		{ID: "review", Kind: BlockKindTask, Task: "Review"},
	}}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil || len(waiting.ActiveExecutions) != 1 {
		t.Fatalf("task fixture: %+v err=%v", waiting, err)
	}
	if _, err := service.CompleteTask(ctx, TaskCompletionInput{RequestID: request.RequestID, TaskID: waiting.ActiveExecutions[0].TaskID}, "no-continuation"); !errors.Is(err, ErrInvalidTaskState) {
		t.Fatalf("completing task with no outgoing edge = %v", err)
	}
}

func TestCoverageTaskClaimPropagatesPersistenceFailureWithoutChangingAssignment(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Name: "TaskClaimWriteFailure", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "review")}},
		{ID: "review", Kind: BlockKindTask, Task: "Review", Outgoing: []FlowEdgeSpec{edge("review", "done")}},
		{ID: "done", Kind: BlockKindFinish},
	}}
	repo := newBenchmarkRepo(t, definition)
	base := NewService(repo)
	request, err := base.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, base, request.RequestID, 2)
	waiting, err := base.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	writeErr := errors.New("request write failed")
	service := NewService(failingRequestUpdate{Repository: isolatedRequestReads{Repository: repo}, err: writeErr})
	if _, err := service.ClaimTask(ctx, workflow.TaskClaimInput{TaskID: waiting.ActiveExecutions[0].TaskID, Assignee: "alice", ExpectedRevision: waiting.Revision}, "claim"); !errors.Is(err, writeErr) {
		t.Fatalf("ClaimTask persistence failure = %v", err)
	}
	unchanged, err := base.GetRequest(ctx, request.RequestID)
	if err != nil || unchanged.ActiveExecutions[0].Assignee != "" || unchanged.Revision != waiting.Revision {
		t.Fatalf("failed claim changed durable assignment: %+v err=%v", unchanged.ActiveExecutions, err)
	}
}

func TestCoverageTaskQueriesPropagateRepositoryFailures(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Name: "TaskListReadFailure", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "review")}},
		{ID: "review", Kind: BlockKindTask, Task: "Review", Outgoing: []FlowEdgeSpec{edge("review", "done")}},
		{ID: "done", Kind: BlockKindFinish},
	}}
	repo := newBenchmarkRepo(t, definition)
	base := NewService(repo)
	request, err := base.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, base, request.RequestID, 2)
	readErr := errors.New("task index unavailable")
	indexFailure := NewService(failingTaskRequestIDs{Repository: repo, err: readErr})
	if _, err := indexFailure.ListTasks(ctx, definition.Name, 1, 10); !errors.Is(err, readErr) {
		t.Fatalf("ListTasks index failure = %v", err)
	}
	if _, err := indexFailure.ClaimTask(ctx, workflow.TaskClaimInput{TaskID: "task"}, "claim"); !errors.Is(err, readErr) {
		t.Fatalf("ClaimTask index failure = %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	requestFailure := NewService(canceledRequestLookup{Repository: repo})
	if _, err := requestFailure.ListTasks(canceled, definition.Name, 1, 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("ListTasks request lookup failure = %v", err)
	}
}

func TestCoverageCompleteTaskRejectsExecutionOnNonTaskBlock(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Name: "CorruptTaskExecution", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "done")}},
		{ID: "done", Kind: BlockKindFinish},
	}}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	repo.mu.Lock()
	corrupt := repo.requests[request.RequestID]
	corrupt.ActiveExecutions[0].BlockID = "start"
	corrupt.ActiveExecutions[0].Status = ExecutionStatusWaiting
	corrupt.ActiveExecutions[0].TaskID = "task-on-start"
	repo.requests[request.RequestID] = corrupt
	repo.mu.Unlock()
	if _, err := service.CompleteTask(ctx, TaskCompletionInput{RequestID: request.RequestID, TaskID: "task-on-start"}, "corrupt-task"); !errors.Is(err, ErrInvalidTaskState) {
		t.Fatalf("completing task ID attached to a start block = %v", err)
	}
}

type failingTaskRequestIDs struct {
	Repository
	err error
}

func (r failingTaskRequestIDs) TaskRequestIDs(context.Context, string, int, int) ([]string, int, error) {
	return nil, 0, r.err
}
