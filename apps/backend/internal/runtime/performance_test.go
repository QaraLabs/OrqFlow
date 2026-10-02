package runtime

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/operator"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

const (
	benchmarkItemQuantity = 1
)

func BenchmarkCreateAndCompleteRequest(b *testing.B) {
	ctx := context.Background()
	service := benchmarkService(b)
	payload := benchmarkPayload("customer-1")

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		request, err := service.CreateWorkflowRequest(ctx, "BenchmarkFlow", payload, fmt.Sprintf("bench-%d", i))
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

func benchmarkPayload(customerID string) map[string]any {
	return map[string]any{"customer_id": customerID, "items": []any{map[string]any{"product_id": "product-1", "quantity": benchmarkItemQuantity}}}
}

func edge(from, to string) FlowEdgeSpec {
	return FlowEdgeSpec{ID: from + "->" + to, From: from, To: to}
}

func benchmarkService(tb testing.TB) *Service {
	tb.Helper()
	repo := newBenchmarkRepo(tb, benchmarkDefinition())
	return NewService(repo)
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
			{ID: "start", Title: "Start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", "done")}},
			{ID: "done", Title: "Done", Kind: BlockKindFinish},
		},
	}
	return definition
}

type errString string

func (e errString) Error() string {
	return string(e)
}

type benchmarkRepo struct {
	mu                      sync.Mutex
	activeWorkflowSnapshots map[string]string
	snapshots               map[string]WorkflowSnapshot
	requests                map[string]Request
	executions              map[string]WorkflowExecution
	serviceCalls            map[string]ServiceCallResult
	inbox                   map[string]InboxMessage
	events                  []RequestEvent
	deployments             []WorkflowDeploymentSummary
}

func newBenchmarkRepo(tb testing.TB, definition WorkflowDefinition) *benchmarkRepo {
	tb.Helper()
	source := SourceMetadataForContent([]byte("benchmark"))
	snapshot := buildSnapshot(definition, "benchmark", source, 1, WorkflowSnapshotLifecycleActive)
	return &benchmarkRepo{
		activeWorkflowSnapshots: map[string]string{definition.Name: snapshot.SnapshotID},
		snapshots:               map[string]WorkflowSnapshot{snapshot.SnapshotID: snapshot},
		requests:                map[string]Request{},
		executions:              map[string]WorkflowExecution{},
		serviceCalls:            map[string]ServiceCallResult{},
		inbox:                   map[string]InboxMessage{},
	}
}

func (r *benchmarkRepo) ListRequests(_ context.Context, includeCompleted bool, limit int) ([]Request, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit < 0 {
		limit = len(r.requests)
	} else if limit == 0 || limit > operator.MaxPageSize {
		limit = operator.MaxPageSize
	}
	requests := make([]Request, 0, len(r.requests))
	for _, request := range r.requests {
		if includeCompleted || (request.Status != RequestStatusCompleted && request.Status != RequestStatusFailed && request.Status != RequestStatusCancelled) {
			requests = append(requests, request)
		}
		if len(requests) == limit {
			break
		}
	}
	return requests, nil
}

func (r *benchmarkRepo) SearchRequests(_ context.Context, input operator.SearchInput) (operator.RequestsPage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	requests := make([]Request, 0, len(r.requests))
	for _, request := range r.requests {
		requests = append(requests, request)
	}
	return operator.SearchRequests(requests, input), nil
}

func (r *benchmarkRepo) RequestStatusCounts(context.Context) (RequestStatusCounts, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	counts := RequestStatusCounts{}
	for _, request := range r.requests {
		switch request.Status {
		case RequestStatusActive:
			counts.Active++
		case RequestStatusCompleted, RequestStatusFailed, RequestStatusCancelled:
			counts.Completed++
		case RequestStatusIncidentRestartable:
			counts.Incident++
		}
	}
	return counts, nil
}

func (r *benchmarkRepo) TaskRequestIDs(_ context.Context, workflowID string, offset, limit int) ([]string, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := make([]string, 0)
	for id, request := range r.requests {
		if workflowID != "" && request.WorkflowName != workflowID {
			continue
		}
		for _, execution := range request.ActiveExecutions {
			if execution.Status == ExecutionStatusWaiting && execution.TaskID != "" {
				ids = append(ids, id)
				break
			}
		}
	}
	if offset > len(ids) {
		return []string{}, len(ids), nil
	}
	end := offset + limit
	if end > len(ids) {
		end = len(ids)
	}
	return append([]string(nil), ids[offset:end]...), len(ids), nil
}

func (r *benchmarkRepo) RequestWorkflowCommitSummaries(context.Context) ([]WorkflowCommitSummary, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	byCommit := map[string]WorkflowCommitSummary{}
	for _, request := range r.requests {
		summary := byCommit[request.WorkflowCommitHash]
		summary.CommitHash = request.WorkflowCommitHash
		summary.ShortCommitHash = request.WorkflowShortCommitHash
		summary.SourceRef = request.WorkflowSourceRef
		if request.UpdatedAt.After(summary.LatestRequestAt) {
			summary.LatestRequestAt = request.UpdatedAt
		}
		summary.TotalRequests++
		if request.Status == RequestStatusCompleted || request.Status == RequestStatusFailed || request.Status == RequestStatusCancelled {
			summary.CompletedRequests++
		} else {
			summary.ActiveRequests++
		}
		if request.Incident != nil || strings.HasPrefix(string(request.Status), "incident") {
			summary.IncidentRequests++
		}
		byCommit[request.WorkflowCommitHash] = summary
	}
	summaries := make([]WorkflowCommitSummary, 0, len(byCommit))
	for _, summary := range byCommit {
		summaries = append(summaries, summary)
	}
	sort.SliceStable(summaries, func(i, j int) bool {
		return summaries[i].LatestRequestAt.After(summaries[j].LatestRequestAt)
	})
	return summaries, nil
}

func (r *benchmarkRepo) ListDeployments(_ context.Context, limit int) ([]WorkflowDeploymentSummary, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit <= 0 || limit > len(r.deployments) {
		limit = len(r.deployments)
	}
	items := make([]WorkflowDeploymentSummary, limit)
	copy(items, r.deployments[:limit])
	return items, nil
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

func (r *benchmarkRepo) RequestByIdempotencyKey(_ context.Context, workflowID, idempotencyKey string) (Request, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, request := range r.requests {
		if request.WorkflowID == workflowID && request.IdempotencyKey == idempotencyKey {
			return request, nil
		}
	}
	return Request{}, ErrNotFound
}

func (r *benchmarkRepo) CreateRequest(_ context.Context, request Request, events []RequestEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requests[request.RequestID] = request
	r.syncExecutions(request)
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
	r.syncExecutions(request)
	r.events = append(r.events, events...)
	return nil
}

func (r *benchmarkRepo) CommitRequestTransition(_ context.Context, request Request, events []RequestEvent, expectedRevision int64, writes []ServiceJobWrite) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	current, ok := r.requests[request.RequestID]
	if !ok {
		return ErrNotFound
	}
	if current.Revision != expectedRevision {
		return ErrConflict
	}
	// The in-memory test repository follows the same all-or-nothing ordering as
	// PostgreSQL: validate and apply staged writes only after the request CAS.
	r.requests[request.RequestID] = request
	r.syncExecutions(request)
	for _, write := range writes {
		switch write.Kind {
		case ServiceJobReserve:
			if _, exists := r.serviceCalls[write.Result.IdempotencyKey]; !exists {
				r.serviceCalls[write.Result.IdempotencyKey] = write.Result
			}
		case ServiceJobRetry:
			job, exists := r.serviceCalls[write.Result.IdempotencyKey]
			if exists {
				job.Status, job.AvailableAt, job.UpdatedAt = ServiceCallStatusAvailable, write.AvailableAt, write.Now
				r.serviceCalls[write.Result.IdempotencyKey] = job
			}
		case ServiceJobReset:
			job, exists := r.serviceCalls[write.Result.IdempotencyKey]
			if exists {
				job.Status, job.Response, job.Error, job.ErrorCode = ServiceCallStatusAvailable, map[string]any{}, "", ""
				job.WorkerID, job.LeaseToken, job.LeaseExpiresAt, job.Attempt = "", "", nil, 0
				job.AvailableAt, job.UpdatedAt = write.Now, write.Now
				r.serviceCalls[write.Result.IdempotencyKey] = job
			}
		case ServiceJobConsumeInbox:
			message, exists := r.inbox[write.MessageID]
			if exists && !message.ExpiresAt.Before(write.Now) {
				message.ConsumedAt = &write.Now
				message.ConsumedRequestID = request.RequestID
				message.ConsumedExecutionID = write.ExecutionID
				r.inbox[write.MessageID] = message
			}
		}
	}
	for id, execution := range r.executions {
		if execution.RequestID != request.RequestID || execution.Status != WorkflowExecutionStatusWaiting || execution.WaitingTopic == "" {
			continue
		}
		for _, message := range r.inbox {
			if message.ConsumedAt == nil && message.ExpiresAt.After(request.UpdatedAt) && message.WorkflowID == request.WorkflowName && message.Topic == execution.WaitingTopic && ((message.RequestID != "" && message.RequestID == request.RequestID) || (message.BusinessKey != "" && message.BusinessKey == request.BusinessKey)) {
				execution.Status, execution.RunAt, execution.UpdatedAt = WorkflowExecutionStatusReady, request.UpdatedAt, request.UpdatedAt
				r.executions[id] = execution
				break
			}
		}
	}
	r.events = append(r.events, events...)
	return nil
}

func (r *benchmarkRepo) StoreInboxMessage(_ context.Context, message InboxMessage) (InboxMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, existing := range r.inbox {
		if !existing.ExpiresAt.After(message.ReceivedAt) {
			delete(r.inbox, id)
		}
	}
	if _, exists := r.inbox[message.MessageID]; exists {
		return r.inbox[message.MessageID], false, nil
	}
	r.inbox[message.MessageID] = message
	for id, execution := range r.executions {
		request := r.requests[execution.RequestID]
		if execution.Status == WorkflowExecutionStatusWaiting && execution.WaitingTopic == message.Topic && request.WorkflowName == message.WorkflowID && ((message.RequestID != "" && message.RequestID == request.RequestID) || (message.BusinessKey != "" && message.BusinessKey == request.BusinessKey)) {
			execution.Status, execution.RunAt, execution.UpdatedAt = WorkflowExecutionStatusReady, message.ReceivedAt, message.ReceivedAt
			r.executions[id] = execution
		}
	}
	return message, true, nil
}

func (r *benchmarkRepo) InboxMessage(_ context.Context, messageID string) (InboxMessage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, message := range r.inbox {
		if message.MessageID == messageID {
			return message, nil
		}
	}
	return InboxMessage{}, ErrNotFound
}

func (r *benchmarkRepo) PendingInboxMessage(_ context.Context, workflowID, requestID, businessKey, topic string, now time.Time) (InboxMessage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, message := range r.inbox {
		if message.WorkflowID == workflowID && message.Topic == topic && message.ExpiresAt.After(now) && message.ConsumedAt == nil && ((requestID != "" && message.RequestID == requestID) || (businessKey != "" && message.BusinessKey == businessKey)) {
			return message, nil
		}
	}
	return InboxMessage{}, ErrNotFound
}

func (r *benchmarkRepo) ClaimReadyExecutions(_ context.Context, owner string, limit int, leaseExpiresAt time.Time, now time.Time) ([]WorkflowExecution, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit <= 0 {
		limit = 1
	}
	claimed := make([]WorkflowExecution, 0, limit)
	for id, execution := range r.executions {
		ready := execution.Status == WorkflowExecutionStatusReady && !execution.RunAt.After(now)
		expired := execution.Status == WorkflowExecutionStatusLeased && execution.LeaseExpiresAt != nil && execution.LeaseExpiresAt.Before(now)
		if !ready && !expired {
			continue
		}
		execution.Status = WorkflowExecutionStatusLeased
		execution.LeaseOwner = owner
		execution.LeaseExpiresAt = &leaseExpiresAt
		execution.Attempt++
		execution.UpdatedAt = now
		r.executions[id] = execution
		claimed = append(claimed, execution)
		if len(claimed) == limit {
			break
		}
	}
	return claimed, nil
}

func (r *benchmarkRepo) FindWaitingExecutions(_ context.Context, requestID, businessKey, topic string) ([]WorkflowExecution, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	found := make([]WorkflowExecution, 0, 2)
	for _, execution := range r.executions {
		request := r.requests[execution.RequestID]
		if execution.Status == WorkflowExecutionStatusWaiting && execution.WaitingTopic == topic && (requestID == "" || execution.RequestID == requestID) && (businessKey == "" || request.BusinessKey == businessKey) {
			found = append(found, execution)
			if len(found) == 2 {
				break
			}
		}
	}
	return found, nil
}

func (r *benchmarkRepo) ReserveServiceCall(_ context.Context, result ServiceCallResult) (ServiceCallResult, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing, ok := r.serviceCalls[result.IdempotencyKey]; ok {
		return existing, false, nil
	}
	r.serviceCalls[result.IdempotencyKey] = result
	return result, true, nil
}

func (r *benchmarkRepo) ServiceCall(_ context.Context, jobID string) (ServiceCallResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.serviceCalls[jobID]
	if !ok {
		return ServiceCallResult{}, ErrNotFound
	}
	return job, nil
}

func (r *benchmarkRepo) CompleteServiceCall(_ context.Context, result ServiceCallResult) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	existing := r.serviceCalls[result.IdempotencyKey]
	if result.CreatedAt.IsZero() {
		result.CreatedAt = existing.CreatedAt
	}
	r.serviceCalls[result.IdempotencyKey] = result
	return nil
}

func (r *benchmarkRepo) ActivateServiceJobs(_ context.Context, workerID string, topics []string, limit int, leaseExpiresAt, now time.Time) ([]ServiceCallResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	wanted := map[string]bool{}
	for _, topic := range topics {
		wanted[topic] = true
	}
	jobs := make([]ServiceCallResult, 0, limit)
	for id, job := range r.serviceCalls {
		claimable := job.Status == ServiceCallStatusAvailable || (job.Status == workflow.ServiceCallStatusLeased && job.LeaseExpiresAt != nil && job.LeaseExpiresAt.Before(now))
		if len(jobs) == limit || !wanted[job.Topic] || !claimable {
			continue
		}
		job.Status = workflow.ServiceCallStatusLeased
		job.WorkerID = workerID
		job.LeaseToken = id + ":lease"
		job.LeaseExpiresAt = &leaseExpiresAt
		job.Attempt++
		r.serviceCalls[id] = job
		jobs = append(jobs, job)
	}
	return jobs, nil
}

func (r *benchmarkRepo) CompleteServiceJob(_ context.Context, jobID, leaseToken string, output map[string]any, now time.Time) (ServiceCallResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.serviceCalls[jobID]
	if !ok || job.Status != workflow.ServiceCallStatusLeased || job.LeaseToken != leaseToken {
		return ServiceCallResult{}, ErrConflict
	}
	job.Status, job.Response, job.UpdatedAt = ServiceCallStatusCompleted, output, now
	r.serviceCalls[jobID] = job
	r.wakeJobExecution(job.ExecutionID, now)
	return job, nil
}

func (r *benchmarkRepo) FailServiceJob(_ context.Context, jobID, leaseToken, failure, errorCode string, now time.Time) (ServiceCallResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.serviceCalls[jobID]
	if !ok || job.Status != workflow.ServiceCallStatusLeased || job.LeaseToken != leaseToken {
		return ServiceCallResult{}, ErrConflict
	}
	job.Status, job.Error, job.ErrorCode, job.UpdatedAt = ServiceCallStatusFailed, failure, errorCode, now
	r.serviceCalls[jobID] = job
	r.wakeJobExecution(job.ExecutionID, now)
	return job, nil
}

func (r *benchmarkRepo) ExtendServiceJob(_ context.Context, jobID, leaseToken string, leaseExpiresAt, now time.Time) (ServiceCallResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.serviceCalls[jobID]
	if !ok || job.Status != workflow.ServiceCallStatusLeased || job.LeaseToken != leaseToken {
		return ServiceCallResult{}, ErrConflict
	}
	job.LeaseExpiresAt, job.UpdatedAt = &leaseExpiresAt, now
	r.serviceCalls[jobID] = job
	return job, nil
}

func (r *benchmarkRepo) ReleaseServiceJob(_ context.Context, jobID, leaseToken string, now time.Time) (ServiceCallResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.serviceCalls[jobID]
	if !ok || job.Status != workflow.ServiceCallStatusLeased || job.LeaseToken != leaseToken {
		return ServiceCallResult{}, ErrConflict
	}
	job.Status, job.WorkerID, job.LeaseToken, job.LeaseExpiresAt, job.UpdatedAt = ServiceCallStatusAvailable, "", "", nil, now
	r.serviceCalls[jobID] = job
	return job, nil
}

func (r *benchmarkRepo) RetryServiceJob(_ context.Context, jobID string, availableAt, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	job := r.serviceCalls[jobID]
	job.Status, job.AvailableAt, job.UpdatedAt = ServiceCallStatusAvailable, availableAt, now
	r.serviceCalls[jobID] = job
	return nil
}

func (r *benchmarkRepo) ResetServiceJob(_ context.Context, jobID string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.serviceCalls[jobID]
	if !ok {
		return nil
	}
	job.Status, job.Response, job.Error = ServiceCallStatusAvailable, map[string]any{}, ""
	job.WorkerID, job.LeaseToken, job.LeaseExpiresAt, job.Attempt = "", "", nil, 0
	job.AvailableAt, job.UpdatedAt = now, now
	r.serviceCalls[jobID] = job
	return nil
}

func (r *benchmarkRepo) ListServiceJobs(context.Context, int) ([]ServiceCallResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	jobs := make([]ServiceCallResult, 0, len(r.serviceCalls))
	for _, job := range r.serviceCalls {
		jobs = append(jobs, job)
	}
	return jobs, nil
}

func (r *benchmarkRepo) wakeJobExecution(executionID string, now time.Time) {
	execution, ok := r.executions[executionID]
	if !ok || execution.Status != WorkflowExecutionStatusWaiting {
		return
	}
	execution.Status, execution.RunAt, execution.LeaseOwner, execution.LeaseExpiresAt, execution.UpdatedAt = WorkflowExecutionStatusReady, now, "", nil, now
	r.executions[executionID] = execution
}

func (r *benchmarkRepo) syncExecutions(request Request) {
	now := request.UpdatedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if status, ok := terminalWorkflowExecutionStatus(request.Status); ok {
		for id, execution := range r.executions {
			if execution.RequestID != request.RequestID {
				continue
			}
			switch execution.Status {
			case WorkflowExecutionStatusReady, WorkflowExecutionStatusLeased, WorkflowExecutionStatusWaiting:
				execution.Status = status
				execution.LeaseOwner = ""
				execution.LeaseExpiresAt = nil
				execution.UpdatedAt = now
				r.executions[id] = execution
			}
		}
	}
	activeExecutionIDs := make(map[string]bool, len(request.ActiveExecutions))
	for _, execution := range request.ActiveExecutions {
		activeExecutionIDs[execution.ExecutionID] = true
		status := WorkflowExecutionStatusReady
		runAt := now
		waitingTopic := execution.WaitingTopic
		switch execution.Status {
		case ExecutionStatusWaiting:
			if execution.WakeUpAt != nil {
				runAt = *execution.WakeUpAt
			} else {
				status = WorkflowExecutionStatusWaiting
			}
		case ExecutionStatusCompleted, ExecutionStatusKilled:
			status = WorkflowExecutionStatusCompleted
		case ExecutionStatusCancelled:
			status = WorkflowExecutionStatusCancelled
		case ExecutionStatusIncident:
			status = WorkflowExecutionStatusIncident
		}
		createdAt := execution.StartedAt
		if createdAt.IsZero() {
			createdAt = request.CreatedAt
		}
		r.executions[execution.ExecutionID] = WorkflowExecution{
			ExecutionID:        execution.ExecutionID,
			RequestID:          request.RequestID,
			WorkflowSnapshotID: request.WorkflowSnapshotID,
			BlockID:            execution.BlockID,
			Status:             status,
			RunAt:              runAt,
			WaitingTopic:       waitingTopic,
			Attempt:            execution.Attempts,
			IdempotencyKey:     serviceCallID(request.RequestID, execution.ExecutionID, execution.BlockID),
			CreatedAt:          createdAt,
			UpdatedAt:          now,
		}
	}
	for id, execution := range r.executions {
		if execution.RequestID != request.RequestID || activeExecutionIDs[id] {
			continue
		}
		switch execution.Status {
		case WorkflowExecutionStatusReady, WorkflowExecutionStatusLeased, WorkflowExecutionStatusWaiting:
			execution.Status = WorkflowExecutionStatusCancelled
			execution.LeaseOwner = ""
			execution.LeaseExpiresAt = nil
			execution.UpdatedAt = now
			r.executions[id] = execution
		}
	}
	for id, job := range r.serviceCalls {
		execution := r.executions[job.ExecutionID]
		if execution.RequestID != request.RequestID || execution.Status != WorkflowExecutionStatusCancelled {
			continue
		}
		if job.Status == ServiceCallStatusAvailable || job.Status == workflow.ServiceCallStatusLeased {
			job.Status = workflow.ServiceCallStatusCancelled
			job.WorkerID = ""
			job.LeaseToken = ""
			job.LeaseExpiresAt = nil
			job.UpdatedAt = now
			r.serviceCalls[id] = job
		}
	}
}

func terminalWorkflowExecutionStatus(status RequestStatus) (WorkflowExecutionStatus, bool) {
	switch status {
	case RequestStatusCompleted:
		return WorkflowExecutionStatusCompleted, true
	case RequestStatusCancelled:
		return WorkflowExecutionStatusCancelled, true
	case RequestStatusFailed:
		return WorkflowExecutionStatusIncident, true
	default:
		return "", false
	}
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

func (r *benchmarkRepo) ListEventsPage(_ context.Context, requestID string, offset, limit int) ([]RequestEvent, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	items := make([]RequestEvent, 0)
	for _, event := range r.events {
		if event.RequestID == requestID {
			items = append(items, event)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].OccurredAt.After(items[j].OccurredAt) })
	total := len(items)
	if offset >= total {
		return []RequestEvent{}, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return items[offset:end], total, nil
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

func (r *benchmarkRepo) PublishSnapshot(_ context.Context, snapshot WorkflowSnapshot) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.snapshots[snapshot.SnapshotID] = snapshot
	r.activeWorkflowSnapshots[snapshot.Definition.Name] = snapshot.SnapshotID
	return nil
}

func (r *benchmarkRepo) PublishDeployment(_ context.Context, snapshot WorkflowSnapshot, deployment WorkflowDeployment) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.snapshots[snapshot.SnapshotID] = snapshot
	r.activeWorkflowSnapshots[snapshot.Definition.Name] = snapshot.SnapshotID
	r.deployments = append([]WorkflowDeploymentSummary{{
		DeploymentID:       deployment.DeploymentID,
		Status:             deployment.Status,
		SnapshotID:         snapshot.SnapshotID,
		CommitHash:         snapshot.CommitHash,
		ShortCommitHash:    snapshot.ShortCommitHash,
		SourceRef:          snapshot.SourceRef,
		WorkflowPath:       deployment.Source.Path,
		SnapshotCommitHash: snapshot.CommitHash,
		CreatedAt:          deployment.CreatedAt,
	}}, r.deployments...)
	return nil
}

func (r *benchmarkRepo) ListActiveWorkflows(context.Context) ([]WorkflowSnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	items := make([]WorkflowSnapshot, 0, len(r.activeWorkflowSnapshots))
	for _, snapshotID := range r.activeWorkflowSnapshots {
		if snapshot, ok := r.snapshots[snapshotID]; ok {
			items = append(items, snapshot)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Definition.Name < items[j].Definition.Name })
	return items, nil
}

func (r *benchmarkRepo) ActiveWorkflow(_ context.Context, workflowID string) (WorkflowSnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	snapshotID, ok := r.activeWorkflowSnapshots[workflowID]
	if !ok {
		return WorkflowSnapshot{}, ErrNotFound
	}
	snapshot, ok := r.snapshots[snapshotID]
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

func (r *benchmarkRepo) ListWorkflowSnapshots(_ context.Context, workflowID string) ([]WorkflowSnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	items := make([]WorkflowSnapshot, 0)
	for _, item := range r.snapshots {
		if workflowID == "" || item.Definition.Name == workflowID {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Revision > items[j].Revision })
	return items, nil
}

func (r *benchmarkRepo) WorkflowOverview(_ context.Context, workflowID, snapshotID string) (workflow.WorkflowOverview, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := workflow.WorkflowOverview{Activity: []workflow.WorkflowActivityCount{}, Snapshots: []workflow.WorkflowSnapshotCount{}}
	activity := map[string]*workflow.WorkflowActivityCount{}
	for _, request := range r.requests {
		if request.WorkflowName != workflowID {
			continue
		}
		if request.WorkflowSnapshotID == snapshotID {
			switch request.Status {
			case RequestStatusActive:
				result.Counts.Active++
			case RequestStatusIncidentRestartable:
				result.Counts.Incidents++
			case RequestStatusCompleted, RequestStatusCancelled, RequestStatusFailed:
				result.Counts.History++
			}
		}
	}
	counts := map[string]int{}
	for _, request := range r.requests {
		if request.WorkflowName == workflowID {
			counts[request.WorkflowSnapshotID]++
		}
	}
	for id, count := range counts {
		result.Snapshots = append(result.Snapshots, workflow.WorkflowSnapshotCount{SnapshotID: id, Count: count})
	}
	for _, execution := range r.executions {
		if execution.WorkflowSnapshotID != snapshotID {
			continue
		}
		item := activity[execution.BlockID]
		if item == nil {
			item = &workflow.WorkflowActivityCount{BlockID: execution.BlockID}
			activity[execution.BlockID] = item
		}
		switch execution.Status {
		case WorkflowExecutionStatusReady, WorkflowExecutionStatusLeased:
			item.Active++
		case WorkflowExecutionStatusWaiting:
			item.Waiting++
		case WorkflowExecutionStatusIncident:
			item.Incidents++
		}
	}
	for _, item := range activity {
		result.Activity = append(result.Activity, *item)
	}
	return result, nil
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

func (r *benchmarkRepo) LatestWorkflowSnapshotRevision(_ context.Context, workflowID string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	latest := 0
	for _, snapshot := range r.snapshots {
		if snapshot.Definition.Name == workflowID && snapshot.Revision > latest {
			latest = snapshot.Revision
		}
	}
	return latest, nil
}

var _ Repository = (*benchmarkRepo)(nil)
