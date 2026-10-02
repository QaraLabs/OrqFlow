package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/operator"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/google/uuid"
)

type Service struct {
	repo              Repository
	mu                sync.Mutex
	locks             map[string]*sync.Mutex
	workerID          string
	workerBatch       int
	workerConcurrency int
	leaseTTL          time.Duration
	clock             func() time.Time
}

const (
	initialRequestRevision   = 1
	requestEventHistoryLimit = 100
	runtimeRecentEventLimit  = 50
	runtimeDeploymentLimit   = 50
	defaultWorkerBatchSize   = 32
	defaultWorkerConcurrency = 4
	defaultWorkerLeaseTTL    = 30 * time.Second
	defaultInboxMessageTTL   = 7 * 24 * time.Hour
)

type OperatorActionType string

const (
	OperatorActionCancel  OperatorActionType = "cancel"
	OperatorActionRestart OperatorActionType = "restart"
)

func NewService(repo Repository) *Service {
	return NewServiceWithClock(repo, time.Now)
}

func NewServiceWithClock(repo Repository, clock func() time.Time) *Service {
	if clock == nil {
		clock = time.Now
	}
	return &Service{repo: repo, locks: map[string]*sync.Mutex{}, workerID: uuid.NewString(), workerBatch: defaultWorkerBatchSize, workerConcurrency: defaultWorkerConcurrency, leaseTTL: defaultWorkerLeaseTTL, clock: clock}
}

func (s *Service) now() time.Time {
	return s.clock().UTC()
}

func (s *Service) ConfigureWorker(workerID string, batchSize int, concurrency int, leaseTTL time.Duration) {
	if workerID != "" {
		s.workerID = workerID
	}
	if batchSize > 0 {
		s.workerBatch = batchSize
	}
	if concurrency > 0 {
		s.workerConcurrency = concurrency
	}
	if leaseTTL > 0 {
		s.leaseTTL = leaseTTL
	}
}

func (s *Service) CreateWorkflowRequest(ctx context.Context, workflowID string, payload map[string]any, correlationID string) (Request, error) {
	return s.CreateWorkflowRequestWithBusinessKey(ctx, workflowID, payload, "", correlationID)
}

func (s *Service) CreateWorkflowRequestWithBusinessKey(ctx context.Context, workflowID string, payload map[string]any, businessKey, correlationID string) (Request, error) {
	if workflowID == "" {
		return Request{}, ErrNotFound
	}
	snapshot, err := s.repo.ActiveWorkflow(ctx, workflowID)
	if errors.Is(err, ErrNoActiveWorkflow) {
		return Request{}, ErrNotFound
	}
	if err != nil {
		return Request{}, err
	}
	resolvedBusinessKey, err := resolveBusinessKey(snapshot.Definition.Entry, payload, businessKey)
	if err != nil {
		return Request{}, err
	}
	if snapshot.Definition.Entry.IdempotencyKey != "" {
		existing, err := s.repo.RequestByIdempotencyKey(ctx, workflowID, resolvedBusinessKey)
		if err == nil {
			return existing, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return Request{}, err
		}
	}
	request, err := s.createRequest(ctx, snapshot, payload, resolvedBusinessKey, correlationID)
	if err != nil && snapshot.Definition.Entry.IdempotencyKey != "" {
		if existing, lookupErr := s.repo.RequestByIdempotencyKey(ctx, workflowID, resolvedBusinessKey); lookupErr == nil {
			return existing, nil
		}
	}
	return request, err
}

func resolveBusinessKey(entry EntrySpec, payload map[string]any, explicit string) (string, error) {
	explicit = strings.TrimSpace(explicit)
	if entry.IdempotencyKey == "" {
		return explicit, nil
	}
	value := payload[entry.IdempotencyKey]
	var derived string
	switch typed := value.(type) {
	case string:
		derived = strings.TrimSpace(typed)
	case float64, float32, int, int32, int64, uint, uint32, uint64:
		derived = fmt.Sprint(typed)
	}
	if derived == "" {
		return "", ValidationErrors{Issues: []ValidationIssue{issue("invalid_idempotency_key", "payload", entry.IdempotencyKey, "idempotency key must be a non-empty string or number", "set "+entry.IdempotencyKey)}}
	}
	if explicit != "" && explicit != derived {
		return "", ValidationErrors{Issues: []ValidationIssue{issue("idempotency_key_mismatch", "X-OrqFlow-Business-Key", explicit, "business key does not match payload idempotency key", "use "+derived)}}
	}
	return derived, nil
}

func (s *Service) createRequest(ctx context.Context, snapshot WorkflowSnapshot, payload map[string]any, businessKey, correlationID string) (Request, error) {
	if issues := ValidatePayload(snapshot.Definition.Entry.Schema, payload); len(issues) > 0 {
		return Request{}, ValidationErrors{Issues: issues}
	}
	for key := range payload {
		if IsReservedTopLevelKey(key) {
			return Request{}, ValidationErrors{Issues: []ValidationIssue{issue("reserved_key", "payload", key, fmt.Sprintf("payload key %q is reserved", key), "remove top-level keys starting with underscore")}}
		}
	}
	now := s.now()
	requestID := uuid.NewString()
	executionID := uuid.NewString()
	start := snapshot.Definition.StartBlock()
	blocks := map[string]BlockState{
		start.ID: {
			BlockID:     start.ID,
			Status:      BlockRuntimeStatusActive,
			ExecutionID: executionID,
			ActivatedAt: new(now),
		},
	}
	contextState := maps.Clone(payload)
	if contextState == nil {
		contextState = map[string]any{}
	}
	SetRequestSystemMetadata(contextState, requestID)
	SetWorkflowSystemMetadata(contextState, snapshot)
	request := Request{
		RequestID:               requestID,
		BusinessKey:             strings.TrimSpace(businessKey),
		IdempotencyKey:          idempotencyKey(snapshot.Definition.Entry, businessKey),
		WorkflowID:              snapshot.Definition.Name,
		WorkflowName:            snapshot.Definition.Name,
		WorkflowSnapshotID:      snapshot.SnapshotID,
		WorkflowCommitHash:      snapshot.CommitHash,
		WorkflowShortCommitHash: snapshot.ShortCommitHash,
		WorkflowSourceRef:       snapshot.SourceRef,
		Status:                  RequestStatusActive,
		Context:                 contextState,
		Blocks:                  blocks,
		ActiveExecutions: []ExecutionState{{
			ExecutionID: executionID,
			BlockID:     start.ID,
			Status:      ExecutionStatusActive,
			StartedAt:   now,
			UpdatedAt:   now,
		}},
		Revision:  initialRequestRevision,
		CreatedAt: now,
		UpdatedAt: now,
	}
	events := []RequestEvent{newTransitionEvent(now, requestID, executionID, workflow.EventTypeRequestCreated, "request created on active workflow", workflow.NewEventPayload(workflow.PayloadWorkflowCommitHash(snapshot.CommitHash)), correlationID)}
	events = append(events, newTransitionEvent(now, requestID, executionID, workflow.EventTypeStepActivated, "start block activated", workflow.NewEventPayload(workflow.PayloadBlockID(start.ID)), correlationID))
	if err := s.repo.CreateRequest(ctx, request, events); err != nil {
		return Request{}, err
	}
	return request, nil
}

func idempotencyKey(entry EntrySpec, businessKey string) string {
	if entry.IdempotencyKey == "" {
		return ""
	}
	return businessKey
}

func (s *Service) UpdateVariables(ctx context.Context, requestID string, input workflow.UpdateVariablesInput, correlationID string) (Request, error) {
	lock := s.lock(requestID)
	request, err := func() (Request, error) {
		lock.Lock()
		defer lock.Unlock()
		request, err := s.repo.GetRequest(ctx, requestID)
		if err != nil {
			return Request{}, err
		}
		if input.ExpectedRevision != 0 && input.ExpectedRevision != request.Revision {
			return Request{}, ErrConflict
		}
		if err := ValidateUserContextMutations(input.Set); err != nil {
			return Request{}, err
		}
		if request.Context == nil {
			request.Context = map[string]any{}
		}
		beforeContext := cloneContext(request.Context)
		beforeValues := map[string]any{}
		for path, value := range input.Set {
			if previous, ok := workflow.Get(beforeContext, path); ok {
				beforeValues[path] = previous
			}
			if err := Set(request.Context, path, value); err != nil {
				return Request{}, err
			}
		}
		for _, path := range input.Delete {
			if previous, ok := workflow.Get(beforeContext, path); ok {
				beforeValues[path] = previous
			}
			if _, ok := workflow.Get(request.Context, path); !ok {
				continue
			}
			if err := workflow.Delete(request.Context, path); err != nil {
				return Request{}, err
			}
		}
		now := s.now()
		expectedRevision := request.Revision
		request.Revision++
		request.UpdatedAt = now
		afterValues := map[string]any{}
		for path := range input.Set {
			if value, ok := workflow.Get(request.Context, path); ok {
				afterValues[path] = value
			}
		}
		for _, path := range input.Delete {
			if value, ok := workflow.Get(request.Context, path); ok {
				afterValues[path] = value
			}
		}
		payload := map[string]any{"set": input.Set, "delete": input.Delete, "before": beforeValues, "after": afterValues}
		event := newTransitionEvent(now, request.RequestID, "", workflow.EventTypeVariablesUpdated, "request variables updated", payload, correlationID)
		if err := s.repo.UpdateRequest(ctx, request, []RequestEvent{event}, expectedRevision); err != nil {
			return Request{}, err
		}
		return request, nil
	}()
	if err != nil {
		return Request{}, err
	}
	if request.Status == RequestStatusActive {
		if err := s.AdvanceRequest(ctx, requestID); err != nil {
			return Request{}, err
		}
	}
	request, err = s.GetRequest(ctx, requestID)
	if err != nil {
		return Request{}, err
	}
	return request, nil
}

func (s *Service) GetRequest(ctx context.Context, requestID string) (Request, error) {
	request, err := s.repo.GetRequest(ctx, requestID)
	if err != nil {
		return Request{}, err
	}
	request.Events, err = s.repo.ListEvents(ctx, requestID, requestEventHistoryLimit)
	if err != nil {
		return Request{}, err
	}
	return request, nil
}

func (s *Service) ListRequestEvents(ctx context.Context, requestID string, page, pageSize int) (workflow.RequestEventPage, error) {
	if _, err := s.repo.GetRequest(ctx, requestID); err != nil {
		return workflow.RequestEventPage{}, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 100
	}
	if pageSize > 500 {
		pageSize = 500
	}
	items, total, err := s.repo.ListEventsPage(ctx, requestID, (page-1)*pageSize, pageSize)
	if err != nil {
		return workflow.RequestEventPage{}, err
	}
	return workflow.RequestEventPage{Items: items, Total: total, Page: page, PageSize: pageSize}, nil
}

func cloneContext(input map[string]any) map[string]any {
	encoded, err := json.Marshal(input)
	if err != nil {
		return maps.Clone(input)
	}
	var result map[string]any
	if json.Unmarshal(encoded, &result) != nil {
		return maps.Clone(input)
	}
	return result
}

func (s *Service) ListRequests(ctx context.Context, includeCompleted bool, limit int) ([]Request, error) {
	return s.repo.ListRequests(ctx, includeCompleted, limit)
}

func (s *Service) SearchRequests(ctx context.Context, input operator.SearchInput) (operator.RequestsPage, error) {
	return s.repo.SearchRequests(ctx, input)
}

func (s *Service) RuntimeSummary(ctx context.Context) (RuntimeSummary, error) {
	workflows, err := s.repo.ListActiveWorkflows(ctx)
	if err != nil && !errors.Is(err, ErrNoActiveWorkflow) {
		return RuntimeSummary{}, err
	}
	counts, err := s.repo.RequestStatusCounts(ctx)
	if err != nil {
		return RuntimeSummary{}, err
	}
	workflowCommits, _ := s.repo.RequestWorkflowCommitSummaries(ctx)
	deployments, _ := s.repo.ListDeployments(ctx, runtimeDeploymentLimit)
	recentEvents, _ := s.repo.ListRecentEvents(ctx, runtimeRecentEventLimit)
	serviceTopics := []string{}
	definition := WorkflowDefinition{Blocks: []BlockSpec{}}
	seen := map[string]bool{}
	for _, activeWorkflow := range workflows {
		for _, block := range activeWorkflow.Definition.Blocks {
			if block.Kind == BlockKindService && block.Topic != "" && !seen[block.Topic] {
				seen[block.Topic] = true
				serviceTopics = append(serviceTopics, block.Topic)
			}
		}
	}
	sort.Strings(serviceTopics)
	if len(workflows) == 1 {
		definition = workflows[0].Definition
	}
	return RuntimeSummary{
		System:             RuntimeSystem{Now: s.now()},
		Deployments:        deployments,
		WorkflowCommits:    workflowCommits,
		ActiveRequests:     counts.Active,
		CompletedRequests:  counts.Completed,
		IncidentRequests:   counts.Incident,
		ServiceTopics:      serviceTopics,
		RecentEvents:       recentEvents,
		WorkflowDefinition: definition,
	}, nil
}

func (s *Service) ApplyOperatorAction(ctx context.Context, requestID string, action OperatorAction) (Request, error) {
	lock := s.lock(requestID)
	lock.Lock()
	defer lock.Unlock()

	request, err := s.repo.GetRequest(ctx, requestID)
	if err != nil {
		return Request{}, err
	}
	if action.ExpectedRevision != 0 && request.Revision != action.ExpectedRevision {
		return Request{}, ErrConflict
	}
	events := make([]RequestEvent, 0, 1)
	jobWrites := make([]ServiceJobWrite, 0, 1)
	now := s.now()
	switch action.Action {
	case string(OperatorActionCancel):
		request.Status = RequestStatusCancelled
		for idx := range request.ActiveExecutions {
			request.ActiveExecutions[idx].Status = ExecutionStatusCancelled
			request.ActiveExecutions[idx].UpdatedAt = now
		}
		cancelLiveBlockStates(request.Blocks, now)
		events = append(events, newTransitionEvent(now, requestID, action.ExecutionID, workflow.EventTypeOperatorCancelled, "operator cancelled request", nil, action.CorrelationID))
	case string(OperatorActionRestart):
		if request.Status != RequestStatusIncidentRestartable || request.Incident == nil {
			return Request{}, ErrInvalidOperator
		}
		incident := *request.Incident
		activationSequence := -1
		for idx := range request.ActiveExecutions {
			if request.ActiveExecutions[idx].ExecutionID == incident.ExecutionID {
				if request.ActiveExecutions[idx].BlockID != incident.BlockID || request.ActiveExecutions[idx].Status != ExecutionStatusIncident {
					return Request{}, ErrInvalidOperator
				}
				activationSequence = request.ActiveExecutions[idx].ActivationSequence
				request.ActiveExecutions[idx].Status = ExecutionStatusActive
				request.ActiveExecutions[idx].BlockID = incident.BlockID
				request.ActiveExecutions[idx].Attempts = 0
				request.ActiveExecutions[idx].WakeUpAt = nil
				request.ActiveExecutions[idx].UpdatedAt = now
			}
		}
		if activationSequence < 0 {
			return Request{}, ErrInvalidOperator
		}
		block := request.Blocks[incident.BlockID]
		block.Status = BlockRuntimeStatusActive
		block.WakeUpAt = nil
		block.LastError = ""
		request.Blocks[incident.BlockID] = block
		jobWrites = append(jobWrites, ServiceJobWrite{Kind: ServiceJobReset, Result: ServiceCallResult{IdempotencyKey: serviceCallID(requestID, incident.ExecutionID, incident.BlockID, activationSequence)}, Now: now})
		request.Status = RequestStatusActive
		request.Incident = nil
		events = append(events, newTransitionEvent(now, requestID, action.ExecutionID, workflow.EventTypeOperatorRestarted, "operator restarted incident execution", nil, action.CorrelationID))
	default:
		return Request{}, ErrInvalidOperator
	}
	request.Revision++
	request.UpdatedAt = now
	if err := s.repo.CommitRequestTransition(ctx, request, events, request.Revision-1, jobWrites); err != nil {
		return Request{}, err
	}
	return request, nil
}

func serviceCallID(requestID, executionID, blockID string, activationSequence ...int) string {
	key := requestID + ":" + executionID + ":" + blockID
	if len(activationSequence) > 0 && activationSequence[0] > 1 {
		key += ":" + strconv.Itoa(activationSequence[0])
	}
	return key
}

func (s *Service) lock(requestID string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locks[requestID] == nil {
		s.locks[requestID] = &sync.Mutex{}
	}
	return s.locks[requestID]
}

func filterActiveExecutions(items []ExecutionState) []ExecutionState {
	filtered := make([]ExecutionState, 0, len(items))
	for _, item := range items {
		if item.Status != ExecutionStatusCompleted && item.Status != ExecutionStatusCancelled && item.Status != ExecutionStatusKilled {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func activateExecution(request *Request, index int, blockID, executionID string, now time.Time) {
	request.ActiveExecutions[index].ExecutionID = executionID
	request.ActiveExecutions[index].ActivationSequence++
	request.ActiveExecutions[index].BlockID = blockID
	request.ActiveExecutions[index].Status = ExecutionStatusActive
	request.ActiveExecutions[index].WaitingTopic = ""
	request.ActiveExecutions[index].WakeUpAt = nil
	request.ActiveExecutions[index].TaskID = ""
	request.ActiveExecutions[index].TaskTopic = ""
	request.ActiveExecutions[index].Assignee = ""
	request.ActiveExecutions[index].HumanTask = nil
	request.ActiveExecutions[index].ArrivalID = ""
	request.ActiveExecutions[index].DelayedTarget = ""
	request.ActiveExecutions[index].DelayedEdgeID = ""
	request.ActiveExecutions[index].RaceGroupID = ""
	request.ActiveExecutions[index].RaceTarget = ""
	request.ActiveExecutions[index].RaceEdgeID = ""
	request.ActiveExecutions[index].Attempts = 0
	request.ActiveExecutions[index].UpdatedAt = now
	request.Blocks[blockID] = BlockState{BlockID: blockID, Status: BlockRuntimeStatusActive, ExecutionID: executionID, ActivatedAt: new(now)}
}

func cancelLiveBlockStates(blocks map[string]BlockState, now time.Time) {
	for blockID, block := range blocks {
		if block.Status != BlockRuntimeStatusActive && block.Status != BlockRuntimeStatusWaiting {
			continue
		}
		block.Status = BlockRuntimeStatusCancelled
		block.CompletedAt = new(now)
		block.WakeUpAt = nil
		block.WaitingTopic = ""
		blocks[blockID] = block
	}
}

func (s *Service) workflowForRequest(ctx context.Context, request Request) (WorkflowSnapshot, error) {
	if request.WorkflowSnapshotID != "" {
		return s.repo.WorkflowSnapshot(ctx, request.WorkflowSnapshotID)
	}
	return s.repo.WorkflowSnapshotByCommitHash(ctx, request.WorkflowCommitHash)
}

func kebab(name string) string {
	var out strings.Builder
	previousDash := false
	for i, r := range name {
		if r == '_' || r == '-' || r == '.' || r == '/' || unicode.IsSpace(r) {
			if out.Len() > 0 && !previousDash {
				out.WriteByte('-')
				previousDash = true
			}
			continue
		}
		if i > 0 && unicode.IsUpper(r) && !previousDash && out.Len() > 0 {
			out.WriteByte('-')
		}
		out.WriteRune(unicode.ToLower(r))
		previousDash = false
	}
	return strings.Trim(out.String(), "-")
}

func issue(kind, path, value, message, fix string) ValidationIssue {
	return ValidationIssue{Type: kind, Path: path, Value: value, Message: message, Fix: fix}
}
