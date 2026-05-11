package runtime

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

const (
	benchmarkItemQuantity = 1
	soakRequestCount      = 1000
	soakWorkerCount       = 16
)

func BenchmarkCreateAndCompleteRequest(b *testing.B) {
	ctx := context.Background()
	service := benchmarkService(b)
	payload := benchmarkPayload("customer-1")

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		request, err := service.CreateRequest(ctx, payload, fmt.Sprintf("bench-%d", i))
		if err != nil {
			b.Fatal(err)
		}
		for request.Status == RequestStatusActive {
			if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
				b.Fatal(err)
			}
			request, err = service.GetRequest(ctx, request.RequestID)
			if err != nil {
				b.Fatal(err)
			}
		}
		if request.Status != RequestStatusCompleted {
			b.Fatalf("request ended as %s", request.Status)
		}
	}
}

func TestWorkflowSoakCompletesRequestsWithoutIncidents(t *testing.T) {
	if testing.Short() {
		t.Skip("soak test is skipped in short mode")
	}
	ctx := context.Background()
	service := benchmarkService(t)
	jobs := make(chan int)
	errs := make(chan error, soakWorkerCount)
	var wg sync.WaitGroup

	for worker := 0; worker < soakWorkerCount; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				payload := benchmarkPayload(fmt.Sprintf("customer-%d", index))
				request, err := service.CreateRequest(ctx, payload, fmt.Sprintf("soak-%d", index))
				if err != nil {
					errs <- err
					return
				}
				for request.Status == RequestStatusActive {
					if err := service.AdvanceRequest(ctx, request.RequestID); err != nil {
						errs <- err
						return
					}
					request, err = service.GetRequest(ctx, request.RequestID)
					if err != nil {
						errs <- err
						return
					}
				}
				if request.Status != RequestStatusCompleted || request.Incident != nil {
					errs <- fmt.Errorf("request %s ended as %s with incident %+v", request.RequestID, request.Status, request.Incident)
					return
				}
			}
		}()
	}

	started := time.Now()
	for index := 0; index < soakRequestCount; index++ {
		jobs <- index
	}
	close(jobs)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	summary, err := service.RuntimeSummary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if summary.ActiveRequests != 0 || summary.IncidentRequests != 0 || summary.CompletedRequests != soakRequestCount {
		t.Fatalf("unexpected summary: active=%d completed=%d incidents=%d", summary.ActiveRequests, summary.CompletedRequests, summary.IncidentRequests)
	}
	t.Logf("completed %d requests with %d workers in %s", soakRequestCount, soakWorkerCount, time.Since(started))
}

func benchmarkPayload(customerID string) map[string]any {
	return map[string]any{"customer_id": customerID, "items": []any{map[string]any{"product_id": "product-1", "quantity": benchmarkItemQuantity}}}
}

func edge(from, to string) FlowEdgeSpec {
	return FlowEdgeSpec{ID: from + "->" + to, From: from, To: to}
}

func benchmarkService(tb testing.TB) *Service {
	tb.Helper()
	repo := newBenchmarkRepo(tb, benchmarkDefinition())
	return NewService(repo, noopExecutor{})
}

func benchmarkDefinition() WorkflowDefinition {
	definition := WorkflowDefinition{
		Name: "BenchmarkFlow",
		Entry: EntrySpec{Schema: map[string]any{
			workflow.SchemaKeyType:     string(workflow.SchemaTypeObject),
			workflow.SchemaKeyRequired: []any{"customer_id", "items"},
			workflow.SchemaKeyProperties: map[string]any{
				"customer_id": map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeString)},
				"items":       map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeArray)},
			},
		}},
		Blocks: []BlockSpec{
			{ID: "start", Title: "Start", Kind: BlockKindStart, Color: workflow.BlockColorWhite, Outgoing: []FlowEdgeSpec{edge("start", "validate")}},
			{ID: "validate", Title: "Validate", Kind: BlockKindService, Topic: "validate", Color: workflow.BlockColorBlue, Outgoing: []FlowEdgeSpec{edge("validate", "route")}},
			{ID: "route", Title: "Route", Kind: BlockKindExclusiveGateway, Color: workflow.BlockColorPurple, Gateway: &GatewaySpec{Mode: workflow.GatewayModeExclusive}, Outgoing: []FlowEdgeSpec{
				{ID: "route->review-1", From: "route", To: "review", Condition: `customer_id != ""`},
				{ID: "route->skip-2", From: "route", To: "skip", IsDefault: true},
			}},
			{ID: "review", Title: "Review", Kind: BlockKindTask, Color: workflow.BlockColorAmber, Outgoing: []FlowEdgeSpec{edge("review", "done")}},
			{ID: "skip", Title: "Skip", Kind: BlockKindKill, Color: workflow.BlockColorBlack},
			{ID: "done", Title: "Done", Kind: BlockKindFinish, Color: workflow.BlockColorGreen},
		},
	}
	return definition
}

type noopExecutor struct{}

var errExecutorFailure = errString("executor failure")

type errString string

func (e errString) Error() string {
	return string(e)
}

func (noopExecutor) Execute(context.Context, WorkflowSnapshot, Request, ExecutionState, BlockSpec) (map[string]any, error) {
	return nil, nil
}

func (noopExecutor) Topics(definition WorkflowDefinition) []string {
	topics := make([]string, 0)
	for _, block := range definition.Blocks {
		if block.Topic != "" {
			topics = append(topics, block.Topic)
		}
	}
	return topics
}

type benchmarkRepo struct {
	mu               sync.Mutex
	activeSnapshotID string
	snapshots        map[string]WorkflowSnapshot
	status           RuntimeStatus
	requests         map[string]Request
	events           []RequestEvent
}

func newBenchmarkRepo(tb testing.TB, definition WorkflowDefinition) *benchmarkRepo {
	tb.Helper()
	source := SourceMetadataForContent([]byte("benchmark"))
	snapshot, err := buildSnapshot(definition, "benchmark", source, 1, WorkflowSnapshotLifecycleActive)
	if err != nil {
		tb.Fatal(err)
	}
	return &benchmarkRepo{
		activeSnapshotID: snapshot.SnapshotID,
		snapshots:        map[string]WorkflowSnapshot{snapshot.SnapshotID: snapshot},
		status:           RuntimeStatus{ObservedAt: time.Now().UTC(), Healthy: true, SnapshotID: snapshot.SnapshotID, CommitHash: snapshot.CommitHash, ShortCommitHash: snapshot.ShortCommitHash, SourceRef: snapshot.SourceRef, SourceGraphHash: snapshot.SourceGraphHash},
		requests:         map[string]Request{},
	}
}

func (r *benchmarkRepo) BootstrapEmpty(context.Context, RuntimeStatus) error { return nil }

func (r *benchmarkRepo) ListRequests(_ context.Context, includeCompleted bool) ([]Request, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	requests := make([]Request, 0, len(r.requests))
	for _, request := range r.requests {
		if includeCompleted || request.Status != RequestStatusCompleted {
			requests = append(requests, request)
		}
	}
	return requests, nil
}

func (r *benchmarkRepo) GetRequest(_ context.Context, requestID string) (Request, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	request, ok := r.requests[requestID]
	if !ok {
		return Request{}, ErrNotFound
	}
	return request, nil
}

func (r *benchmarkRepo) CreateRequest(_ context.Context, request Request, events []RequestEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requests[request.RequestID] = request
	r.events = append(r.events, events...)
	return nil
}

func (r *benchmarkRepo) UpdateRequest(_ context.Context, request Request, events []RequestEvent, expectedRevision int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	current, ok := r.requests[request.RequestID]
	if !ok {
		return ErrNotFound
	}
	if current.Revision != expectedRevision {
		return ErrConflict
	}
	r.requests[request.RequestID] = request
	r.events = append(r.events, events...)
	return nil
}

func (r *benchmarkRepo) ListEvents(_ context.Context, requestID string, limit int) ([]RequestEvent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	items := make([]RequestEvent, 0)
	for index := len(r.events) - 1; index >= 0 && (limit <= 0 || len(items) < limit); index-- {
		if r.events[index].RequestID == requestID {
			items = append(items, r.events[index])
		}
	}
	return items, nil
}

func (r *benchmarkRepo) ListRecentEvents(_ context.Context, limit int) ([]RequestEvent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit <= 0 || limit > len(r.events) {
		limit = len(r.events)
	}
	items := make([]RequestEvent, 0, limit)
	for index := len(r.events) - 1; index >= 0 && len(items) < limit; index-- {
		items = append(items, r.events[index])
	}
	return items, nil
}

func (r *benchmarkRepo) PublishSnapshot(_ context.Context, snapshot WorkflowSnapshot, status RuntimeStatus) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.snapshots[snapshot.SnapshotID] = snapshot
	r.activeSnapshotID = snapshot.SnapshotID
	r.status = status
	return nil
}

func (r *benchmarkRepo) PublishDeployment(_ context.Context, snapshot WorkflowSnapshot, status RuntimeStatus, _ WorkflowDeployment) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.snapshots[snapshot.SnapshotID] = snapshot
	r.activeSnapshotID = snapshot.SnapshotID
	r.status = status
	return nil
}

func (r *benchmarkRepo) ActiveSnapshot(context.Context) (WorkflowSnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	snapshot, ok := r.snapshots[r.activeSnapshotID]
	if !ok {
		return WorkflowSnapshot{}, ErrNotFound
	}
	return snapshot, nil
}

func (r *benchmarkRepo) WorkflowSnapshot(_ context.Context, snapshotID string) (WorkflowSnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	snapshot, ok := r.snapshots[snapshotID]
	if !ok {
		return WorkflowSnapshot{}, ErrNotFound
	}
	return snapshot, nil
}

func (r *benchmarkRepo) WorkflowSnapshotByCommitHash(_ context.Context, commitHash string) (WorkflowSnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var latest WorkflowSnapshot
	for _, snapshot := range r.snapshots {
		if snapshot.CommitHash != commitHash {
			continue
		}
		if latest.SnapshotID == "" || snapshot.PublishedAt.After(latest.PublishedAt) {
			latest = snapshot
		}
	}
	if latest.SnapshotID == "" {
		return WorkflowSnapshot{}, ErrNotFound
	}
	return latest, nil
}

func (r *benchmarkRepo) LatestSnapshotRevision(_ context.Context, sourceGraphHash string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	latest := 0
	for _, snapshot := range r.snapshots {
		if snapshot.SourceGraphHash == sourceGraphHash && snapshot.Revision > latest {
			latest = snapshot.Revision
		}
	}
	return latest, nil
}

func (r *benchmarkRepo) UpdateRuntimeStatus(_ context.Context, status RuntimeStatus) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status = status
	return nil
}

func (r *benchmarkRepo) RuntimeStatus(context.Context) (RuntimeStatus, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.status, nil
}

var _ Repository = (*benchmarkRepo)(nil)
