package runtime

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCoverageBusinessKeyCreationAndWorkflowOverview(t *testing.T) {
	ctx := context.Background()
	definition := benchmarkDefinition()
	definition.Entry.IdempotencyKey = "order_id"
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)

	if _, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "missing-key"); err == nil {
		t.Fatal("missing idempotency value was accepted")
	}
	if _, err := service.CreateWorkflowRequestWithBusinessKey(ctx, definition.Name, map[string]any{"order_id": "order-7"}, "different", "mismatch"); err == nil {
		t.Fatal("explicit business key that disagreed with payload was accepted")
	}
	payload := map[string]any{"order_id": "order-7", "customer_id": "customer-7", "items": []any{}}
	first, err := service.CreateWorkflowRequestWithBusinessKey(ctx, definition.Name, payload, " order-7 ", "first")
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := service.CreateWorkflowRequestWithBusinessKey(ctx, definition.Name, payload, "order-7", "retry")
	if err != nil || duplicate.RequestID != first.RequestID {
		t.Fatalf("idempotent request creation = %s, %v; want %s", duplicate.RequestID, err, first.RequestID)
	}
	numeric, err := service.CreateWorkflowRequestWithBusinessKey(ctx, definition.Name, map[string]any{"order_id": int64(17), "customer_id": "customer-17", "items": []any{}}, "", "numeric-key")
	if err != nil || numeric.BusinessKey != "17" || numeric.IdempotencyKey != "17" {
		t.Fatalf("numeric idempotency key = %+v, %v", numeric, err)
	}
	if _, err := service.CreateWorkflowRequestWithBusinessKey(ctx, definition.Name, map[string]any{"order_id": true, "customer_id": "customer-bool", "items": []any{}}, "", "bad-key"); err == nil {
		t.Fatal("boolean idempotency key was accepted")
	}
	if _, err := service.WorkflowOperatorOverview(ctx, definition.Name, ""); err != nil {
		t.Fatalf("active workflow overview: %v", err)
	}
	if _, err := service.WorkflowOperatorOverview(ctx, "another-flow", first.WorkflowSnapshotID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("overview for a snapshot owned by another workflow = %v", err)
	}
	overview, err := service.WorkflowOperatorOverview(ctx, definition.Name, first.WorkflowSnapshotID)
	if err != nil || overview.Counts.Active != 2 {
		t.Fatalf("snapshot overview = %+v, %v", overview, err)
	}
	if _, err := service.WorkflowOperatorOverview(ctx, "missing-flow", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("overview without an active workflow = %v", err)
	}
}

func TestCoveragePublishMessagePendingDuplicateAndStoreFailure(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)
	definition := benchmarkDefinition()
	repo := newBenchmarkRepo(t, definition)
	service := NewServiceWithClock(repo, func() time.Time { return now })
	input := PublishMessageInput{WorkflowID: definition.Name, BusinessKey: "order-8", MessageID: "queued-8", Topic: "callback", Payload: map[string]any{"result": "ready"}, TTL: time.Hour}
	first, err := service.PublishMessage(ctx, input)
	if err != nil || first.Status != "pending" || !first.ExpiresAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("pending message receipt = %+v, %v", first, err)
	}
	duplicate, err := service.PublishMessage(ctx, input)
	if err != nil || duplicate != first {
		t.Fatalf("identical message publish was not idempotent: first=%+v duplicate=%+v err=%v", first, duplicate, err)
	}
	input.Payload = map[string]any{"result": "different"}
	if _, err := service.PublishMessage(ctx, input); !errors.Is(err, ErrConflict) {
		t.Fatalf("message ID reuse with a different payload = %v", err)
	}
	input.Payload = nil
	if _, err := service.PublishMessage(ctx, input); !errors.Is(err, ErrConflict) {
		t.Fatalf("message ID reuse with a nil payload = %v", err)
	}

	failure := errors.New("inbox storage unavailable")
	failing := NewService(failingInboxStore{Repository: repo, err: failure})
	input.MessageID = "storage-failure"
	input.Payload = nil
	if _, err := failing.PublishMessage(ctx, input); !errors.Is(err, failure) {
		t.Fatalf("storage failure was not propagated: %v", err)
	}
}

func TestCoveragePublishMessageConsumesMatchingWaiter(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)
	definition := WorkflowDefinition{Name: "PublishedCallback", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "wait")}},
		{ID: "wait", Kind: BlockKindReceive, Topic: "callback", Outgoing: []FlowEdgeSpec{edge("wait", "done")}},
		{ID: "done", Kind: BlockKindFinish},
	}}
	repo := newBenchmarkRepo(t, definition)
	service := NewServiceWithClock(delayedInboxStore{Repository: repo}, func() time.Time { return now })
	request, err := service.CreateWorkflowRequestWithBusinessKey(ctx, definition.Name, map[string]any{}, "business-9", "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil || len(waiting.ActiveExecutions) != 1 || waiting.ActiveExecutions[0].BlockID != "wait" {
		t.Fatalf("fixture did not reach callback wait: executions=%+v err=%v", waiting.ActiveExecutions, err)
	}
	waitingRows, err := repo.FindWaitingExecutions(ctx, "", "business-9", "callback")
	if err != nil || len(waitingRows) != 1 {
		t.Fatalf("callback waiter lookup = %+v err=%v request=%+v", waitingRows, err, waiting)
	}
	if waiting.WorkflowName != definition.Name || waiting.BusinessKey != "business-9" {
		t.Fatalf("waiter identity mismatch: workflow=%q businessKey=%q want %q/business-9", waiting.WorkflowName, waiting.BusinessKey, definition.Name)
	}
	receipt, err := service.PublishMessage(ctx, PublishMessageInput{WorkflowID: definition.Name, BusinessKey: "business-9", MessageID: "callback-9", Topic: "callback", Payload: map[string]any{"approved": true}})
	if err != nil || receipt.Status != "consumed" || receipt.ConsumedBy == nil || receipt.ConsumedBy.RequestID != request.RequestID {
		t.Fatalf("matching published message = %+v, %v", receipt, err)
	}
	updated, err := service.GetRequest(ctx, request.RequestID)
	if err != nil || updated.Context["approved"] != true || updated.ActiveExecutions[0].BlockID != "done" {
		t.Fatalf("published message did not resume receive: request=%+v err=%v", updated, err)
	}
}

func TestCoverageServicePropagatesReadAndCommitFailures(t *testing.T) {
	ctx := context.Background()
	eventErr := errors.New("event store unavailable")
	definition := WorkflowDefinition{Name: "ReadAndCommitFailures", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "review")}},
		{ID: "review", Kind: BlockKindTask, Task: "Review", Outgoing: []FlowEdgeSpec{edge("review", "done")}},
		{ID: "done", Kind: BlockKindFinish},
	}}
	repo := newBenchmarkRepo(t, definition)
	baseService := NewService(repo)
	request, err := baseService.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, baseService, request.RequestID, 2)
	waiting, err := baseService.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}

	readFailure := NewService(failingEventHistory{Repository: repo, err: eventErr})
	if _, err := readFailure.GetRequest(ctx, request.RequestID); !errors.Is(err, eventErr) {
		t.Fatalf("GetRequest event-history failure = %v", err)
	}
	if _, err := readFailure.ListRequestEvents(ctx, request.RequestID, 1, 10); !errors.Is(err, eventErr) {
		t.Fatalf("ListRequestEvents storage failure = %v", err)
	}

	commitFailure := NewService(failingRequestUpdate{Repository: isolatedRequestReads{Repository: repo}, err: eventErr})
	if _, err := commitFailure.CompleteTask(ctx, TaskCompletionInput{RequestID: request.RequestID, TaskID: waiting.ActiveExecutions[0].TaskID}, "commit-error"); !errors.Is(err, eventErr) {
		t.Fatalf("CompleteTask commit failure = %v", err)
	}
	unchanged, err := baseService.GetRequest(ctx, request.RequestID)
	if err != nil || unchanged.Revision != waiting.Revision || unchanged.ActiveExecutions[0].Status != ExecutionStatusWaiting {
		t.Fatalf("failed task commit changed durable request: %+v err=%v", unchanged, err)
	}
}

type isolatedRequestReads struct {
	Repository
}

func (r isolatedRequestReads) GetRequest(ctx context.Context, requestID string) (Request, error) {
	request, err := r.Repository.GetRequest(ctx, requestID)
	if err != nil {
		return Request{}, err
	}
	request.Context = cloneContext(request.Context)
	blocks := request.Blocks
	request.Blocks = make(map[string]BlockState, len(blocks))
	for id, block := range blocks {
		request.Blocks[id] = block
	}
	request.ActiveExecutions = append([]ExecutionState(nil), request.ActiveExecutions...)
	for index := range request.ActiveExecutions {
		request.ActiveExecutions[index].LocalVariables = cloneContext(request.ActiveExecutions[index].LocalVariables)
		request.ActiveExecutions[index].ActivityVariables = cloneContext(request.ActiveExecutions[index].ActivityVariables)
	}
	return request, nil
}

type failingEventHistory struct {
	Repository
	err error
}

func (r failingEventHistory) ListEvents(context.Context, string, int) ([]RequestEvent, error) {
	return nil, r.err
}

func (r failingEventHistory) ListEventsPage(context.Context, string, int, int) ([]RequestEvent, int, error) {
	return nil, 0, r.err
}

type failingRequestUpdate struct {
	Repository
	err error
}

func (r failingRequestUpdate) UpdateRequest(context.Context, Request, []RequestEvent, int64) error {
	return r.err
}

type failingInboxStore struct {
	Repository
	err error
}

func (r failingInboxStore) StoreInboxMessage(context.Context, InboxMessage) (InboxMessage, bool, error) {
	return InboxMessage{}, false, r.err
}

type delayedInboxStore struct {
	Repository
}

func (r delayedInboxStore) StoreInboxMessage(_ context.Context, message InboxMessage) (InboxMessage, bool, error) {
	store, ok := r.Repository.(*benchmarkRepo)
	if !ok {
		return InboxMessage{}, false, errors.New("delayed inbox store requires benchmark repository")
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if existing, exists := store.inbox[message.MessageID]; exists {
		return existing, false, nil
	}
	store.inbox[message.MessageID] = message
	return message, true, nil
}
