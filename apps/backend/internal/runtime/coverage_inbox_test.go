package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestCoverageReceiveWithMessageIDIsIdempotentAndFencedByEnvelope(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Name: "CoverageMessageReceive", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "wait")}},
		{ID: "wait", Kind: BlockKindReceive, Topic: "approval", Outgoing: []FlowEdgeSpec{edge("wait", "done")}},
		{ID: "done", Kind: BlockKindFinish},
	}}
	service := NewService(newBenchmarkRepo(t, definition))
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if waiting.ActiveExecutions[0].BlockID != "wait" || waiting.ActiveExecutions[0].Status != ExecutionStatusWaiting {
		t.Fatalf("fixture did not reach its correlation wait: %+v", waiting.ActiveExecutions)
	}
	executionID := waiting.ActiveExecutions[0].ExecutionID
	payload := map[string]any{"approved": true}
	if _, err := service.HandleReceiveWithID(ctx, "  ", request.RequestID, executionID, "approval", payload, "missing-id"); err == nil {
		t.Fatal("empty stable message ID was accepted")
	}
	first, err := service.HandleReceiveWithID(ctx, "message-42", request.RequestID, executionID, "approval", payload, "first-delivery")
	if err != nil || first.Context["approved"] != true || first.ActiveExecutions[0].BlockID != "done" {
		t.Fatalf("first message delivery did not resume the exact receive: request=%+v err=%v", first, err)
	}
	if _, err := service.HandleReceive(ctx, request.RequestID, executionID, "approval", map[string]any{"approved": true}, "late-delivery"); !errors.Is(err, ErrInvalidReceiveState) {
		t.Fatalf("late delivery to a resumed execution = %v", err)
	}
	duplicate, err := service.HandleReceiveWithID(ctx, "message-42", request.RequestID, executionID, "approval", payload, "retry")
	if err != nil || duplicate.Revision != first.Revision || duplicate.Context["approved"] != true {
		t.Fatalf("identical retry did not return the existing result: request=%+v err=%v", duplicate, err)
	}
	if _, err := service.HandleReceiveWithID(ctx, "message-42", request.RequestID, executionID, "approval", map[string]any{"approved": false}, "conflict"); !errors.Is(err, ErrConflict) {
		t.Fatalf("message ID reuse with a different payload = %v", err)
	}
}

func TestCoverageCorrelateMessageWithStableIDValidatesTarget(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Name: "CoverageCorrelate", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "wait")}},
		{ID: "wait", Kind: BlockKindReceive, Topic: "callback", Outgoing: []FlowEdgeSpec{edge("wait", "done")}},
		{ID: "done", Kind: BlockKindFinish},
	}}
	service := NewService(newBenchmarkRepo(t, definition))
	if _, err := service.CorrelateMessageWithID(ctx, "id", "missing", "key", "callback", nil, "no-request"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("message with no waiting correlation target = %v", err)
	}
	request, err := service.CreateWorkflowRequestWithBusinessKey(ctx, definition.Name, map[string]any{}, "customer-9", "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, service, request.RequestID, 2)
	waiting, err := service.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if waiting.ActiveExecutions[0].BlockID != "wait" || waiting.ActiveExecutions[0].Status != ExecutionStatusWaiting {
		t.Fatalf("fixture did not reach its correlation wait: %+v", waiting.ActiveExecutions)
	}
	if _, err := service.CorrelateMessageWithID(ctx, "correlation-9", "", "customer-9", "callback", map[string]any{"value": 9}, "callback"); err != nil {
		t.Fatal(err)
	}
	updated, err := service.GetRequest(ctx, request.RequestID)
	if err != nil || updated.Context["value"] != float64(9) && updated.Context["value"] != 9 {
		t.Fatalf("correlated payload was not applied: request=%+v err=%v", updated, err)
	}
	if _, err := service.CorrelateMessageWithID(ctx, "correlation-9", request.RequestID, "customer-9", "callback", map[string]any{"value": 9}, "duplicate"); err != nil {
		t.Fatalf("identical correlation retry should be idempotent: %v", err)
	}
	if _, err := service.CorrelateMessageWithID(ctx, "correlation-9", "another-request", "customer-9", "callback", map[string]any{"value": 9}, "wrong-request"); !errors.Is(err, ErrConflict) {
		t.Fatalf("consumed correlation reused for another request = %v", err)
	}
	if _, err := service.CorrelateMessageWithID(ctx, "correlation-9", request.RequestID, "customer-9", "callback", map[string]any{"value": 10}, "conflict"); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting correlation retry = %v", err)
	}
	if _, err := service.CorrelateMessageWithID(ctx, "correlation-9", request.RequestID, "customer-9", "callback", nil, "nil-payload-conflict"); !errors.Is(err, ErrConflict) {
		t.Fatalf("correlation payload changed from data to nil = %v", err)
	}
}

func TestCoveragePublishMessageRejectsAmbiguousTargetAndUnsafeTTL(t *testing.T) {
	ctx := context.Background()
	definition := benchmarkDefinition()
	service := NewService(newBenchmarkRepo(t, definition))
	valid := PublishMessageInput{WorkflowID: definition.Name, BusinessKey: "business-1", MessageID: "msg", Topic: "callback", Payload: map[string]any{}}
	cases := []struct {
		name string
		edit func(*PublishMessageInput)
		want error
	}{
		{name: "workflow missing", edit: func(input *PublishMessageInput) { input.WorkflowID = " " }, want: ErrInvalidMessage},
		{name: "message id missing", edit: func(input *PublishMessageInput) { input.MessageID = "" }, want: ErrInvalidMessage},
		{name: "topic missing", edit: func(input *PublishMessageInput) { input.Topic = "" }, want: ErrInvalidMessage},
		{name: "target ambiguous", edit: func(input *PublishMessageInput) { input.RequestID = "request-1" }, want: ErrInvalidMessage},
		{name: "target absent", edit: func(input *PublishMessageInput) { input.BusinessKey = "" }, want: ErrInvalidMessage},
		{name: "negative ttl", edit: func(input *PublishMessageInput) { input.TTL = -time.Second }, want: ErrInvalidMessage},
		{name: "excessive ttl", edit: func(input *PublishMessageInput) { input.TTL = 31 * 24 * time.Hour }, want: ErrInvalidMessage},
		{name: "request from another workflow", edit: func(input *PublishMessageInput) {
			input.RequestID, input.BusinessKey, input.WorkflowID = "request-1", "", "another-workflow"
		}, want: ErrNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := valid
			tc.edit(&input)
			_, err := service.PublishMessage(ctx, input)
			if !errors.Is(err, tc.want) {
				t.Fatalf("PublishMessage error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestCoverageMessageAmbiguityRequiresAnExplicitRequest(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Name: "AmbiguousCallbacks", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "wait")}},
		{ID: "wait", Kind: BlockKindReceive, Topic: "callback", Outgoing: []FlowEdgeSpec{edge("wait", "done")}},
		{ID: "done", Kind: BlockKindFinish},
	}}
	repo := newBenchmarkRepo(t, definition)
	service := NewService(repo)
	for range 2 {
		request, err := service.CreateWorkflowRequestWithBusinessKey(ctx, definition.Name, map[string]any{}, "same-business-key", "create")
		if err != nil {
			t.Fatal(err)
		}
		advanceRequestTimes(t, service, request.RequestID, 2)
	}
	if _, err := service.CorrelateMessageWithID(ctx, "ambiguous-correlation", "", "same-business-key", "callback", map[string]any{}, "correlate"); !errors.Is(err, ErrConflict) {
		t.Fatalf("correlation without a unique waiter = %v", err)
	}
	publisher := NewService(delayedInboxStore{Repository: repo})
	if _, err := publisher.PublishMessage(ctx, PublishMessageInput{WorkflowID: definition.Name, BusinessKey: "same-business-key", MessageID: "ambiguous-publish", Topic: "callback", Payload: map[string]any{}}); !errors.Is(err, ErrConflict) {
		t.Fatalf("publish without a unique waiter = %v", err)
	}
}

func TestCoverageCorrelationPropagatesInboxLookupFailure(t *testing.T) {
	lookupErr := errors.New("message index unavailable")
	service := NewService(failingInboxLookup{Repository: newBenchmarkRepo(t, benchmarkDefinition()), err: lookupErr})
	if _, err := service.CorrelateMessageWithID(context.Background(), "stable-id", "request", "business-key", "callback", nil, "correlation"); !errors.Is(err, lookupErr) {
		t.Fatalf("correlation lookup failure = %v", err)
	}
}

func TestCoverageReceiveAndCorrelationPropagateInboxWriteFailure(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Name: "InboxWriteFailure", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "wait")}},
		{ID: "wait", Kind: BlockKindReceive, Topic: "callback", Outgoing: []FlowEdgeSpec{edge("wait", "done")}},
		{ID: "done", Kind: BlockKindFinish},
	}}
	repo := newBenchmarkRepo(t, definition)
	base := NewService(repo)
	request, err := base.CreateWorkflowRequestWithBusinessKey(ctx, definition.Name, map[string]any{}, "business-10", "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, base, request.RequestID, 2)
	waiting, err := base.GetRequest(ctx, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	writeErr := errors.New("inbox write failed")
	service := NewService(failingInboxStore{Repository: repo, err: writeErr})
	if _, err := service.HandleReceiveWithID(ctx, "receive-id", request.RequestID, waiting.ActiveExecutions[0].ExecutionID, "callback", nil, "receive"); !errors.Is(err, writeErr) {
		t.Fatalf("HandleReceiveWithID write failure = %v", err)
	}
	if _, err := service.CorrelateMessageWithID(ctx, "correlation-id", "", "business-10", "callback", nil, "correlate"); !errors.Is(err, writeErr) {
		t.Fatalf("CorrelateMessageWithID write failure = %v", err)
	}
}

func TestCoverageCorrelateRetryConsumesUnconsumedMessageAfterTransitionFailure(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Name: "RetryUnconsumedCorrelation", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "wait")}},
		{ID: "wait", Kind: BlockKindReceive, Topic: "callback", Outgoing: []FlowEdgeSpec{edge("wait", "done")}},
		{ID: "done", Kind: BlockKindFinish},
	}}
	repo := newBenchmarkRepo(t, definition)
	base := NewService(repo)
	request, err := base.CreateWorkflowRequestWithBusinessKey(ctx, definition.Name, map[string]any{}, "business-11", "create")
	if err != nil {
		t.Fatal(err)
	}
	advanceRequestTimes(t, base, request.RequestID, 2)
	failure := errors.New("transition lost a revision race")
	broken := &failOnceCommitTransition{Repository: isolatedRequestReads{Repository: delayedInboxStore{Repository: repo}}, err: failure}
	first, err := NewService(broken).CorrelateMessageWithID(ctx, "retryable-callback", request.RequestID, "business-11", "callback", map[string]any{"approved": true}, "first")
	if !errors.Is(err, failure) {
		t.Fatalf("first correlation delivery = %+v, %v", first, err)
	}
	stored, err := repo.InboxMessage(ctx, "retryable-callback")
	if err != nil || stored.ConsumedAt != nil {
		t.Fatalf("failed delivery should leave an unconsumed durable inbox row: %+v err=%v", stored, err)
	}
	second, err := NewService(delayedInboxStore{Repository: repo}).CorrelateMessageWithID(ctx, "retryable-callback", request.RequestID, "business-11", "callback", map[string]any{"approved": true}, "retry")
	if err != nil || second.Context["approved"] != true || second.ActiveExecutions[0].BlockID != "done" {
		t.Fatalf("retry did not consume the pending message: request=%+v err=%v", second, err)
	}
}

type failOnceCommitTransition struct {
	Repository
	err error
	did bool
}

func (r *failOnceCommitTransition) CommitRequestTransition(ctx context.Context, request Request, events []RequestEvent, expectedRevision int64, writes []ServiceJobWrite) error {
	if !r.did {
		r.did = true
		return r.err
	}
	return r.Repository.CommitRequestTransition(ctx, request, events, expectedRevision, writes)
}

func TestCoverageBPMNReceiveRejectsInvalidOutputMappingAtomically(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Semantics: "bpmn", Name: "InvalidReceiveOutputMapping", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "wait")}},
		{ID: "wait", Kind: BlockKindReceive, Topic: "callback", OutputMappings: []workflow.Mapping{{Name: "approved", Expression: "${broken("}}, Outgoing: []FlowEdgeSpec{edge("wait", "done")}},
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
	if err != nil || len(waiting.ActiveExecutions) != 1 || waiting.ActiveExecutions[0].BlockID != "wait" {
		t.Fatalf("receive fixture did not wait: %+v err=%v", waiting.ActiveExecutions, err)
	}
	if _, err := service.HandleReceive(ctx, request.RequestID, waiting.ActiveExecutions[0].ExecutionID, "callback", map[string]any{"approved": true}, "mapping-error"); err == nil {
		t.Fatal("invalid BPMN receive output mapping was accepted")
	}
	unchanged, err := service.GetRequest(ctx, request.RequestID)
	if err != nil || unchanged.Revision != waiting.Revision || unchanged.ActiveExecutions[0].Status != ExecutionStatusWaiting || unchanged.Context["stable"] != "before" {
		t.Fatalf("failed receive mapping partially resumed request: request=%+v err=%v", unchanged, err)
	}
}

func TestCoverageBPMNReceiveAppliesOutputMapping(t *testing.T) {
	ctx := context.Background()
	definition := WorkflowDefinition{Semantics: "bpmn", Name: "ReceiveOutputMapping", Entry: EntrySpec{Schema: map[string]any{"type": "object"}}, Blocks: []BlockSpec{
		{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "wait")}},
		{ID: "wait", Kind: BlockKindReceive, Topic: "callback", OutputMappings: []workflow.Mapping{{Name: "decision", Expression: "${approved}"}}, Outgoing: []FlowEdgeSpec{edge("wait", "done")}},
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
		t.Fatalf("receive fixture: %+v err=%v", waiting, err)
	}
	resumed, err := service.HandleReceive(ctx, request.RequestID, waiting.ActiveExecutions[0].ExecutionID, "callback", map[string]any{"approved": true}, "mapped-receive")
	if err != nil || resumed.Context["decision"] != true || resumed.ActiveExecutions[0].BlockID != "done" {
		t.Fatalf("BPMN receive mapping result = %+v err=%v", resumed, err)
	}
}

type failingInboxLookup struct {
	Repository
	err error
}

func (r failingInboxLookup) InboxMessage(context.Context, string) (InboxMessage, error) {
	return InboxMessage{}, r.err
}
