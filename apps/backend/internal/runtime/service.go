package runtime

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
	"github.com/google/uuid"
)

type TopicExecutor interface {
	Execute(ctx context.Context, version WorkflowSnapshot, request Request, execution ExecutionState, block BlockSpec) (map[string]any, error)
	Topics(definition WorkflowDefinition) []string
}

type Service struct {
	repo              Repository
	executor          TopicExecutor
	logEntriesFn      func() []LogEntry
	mu                sync.Mutex
	locks             map[string]*sync.Mutex
	workerID          string
	workerBatch       int
	workerConcurrency int
	leaseTTL          time.Duration
}

const (
	initialRequestRevision   = 1
	requestEventHistoryLimit = 100
	runtimeRecentEventLimit  = 50
	defaultWorkerBatchSize   = 32
	defaultWorkerConcurrency = 4
	defaultWorkerLeaseTTL    = 30 * time.Second
)

type OperatorActionType string

const (
	OperatorActionCancel  OperatorActionType = "cancel"
	OperatorActionRestart OperatorActionType = "restart"
)

func NewService(repo Repository, executor TopicExecutor) *Service {
	return &Service{repo: repo, executor: executor, locks: map[string]*sync.Mutex{}, workerID: uuid.NewString(), workerBatch: defaultWorkerBatchSize, workerConcurrency: defaultWorkerConcurrency, leaseTTL: defaultWorkerLeaseTTL}
}

func (s *Service) SetRuntimeProviders(logEntriesFn func() []LogEntry) {
	s.logEntriesFn = logEntriesFn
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

func (s *Service) RecentLogs() []LogEntry {
	if s.logEntriesFn == nil {
		return nil
	}
	return s.logEntriesFn()
}

func (s *Service) BootstrapEmpty(ctx context.Context) error {
	return s.repo.BootstrapEmpty(ctx, RuntimeStatus{
		ObservedAt: time.Now().UTC(),
		Healthy:    true,
		LastError:  ErrNoActiveWorkflow.Error(),
	})
}

func (s *Service) CreateRequest(ctx context.Context, payload map[string]any, correlationID string) (Request, error) {
	snapshot, err := s.repo.ActiveSnapshot(ctx)
	if err != nil {
		return Request{}, err
	}
	if issues := ValidatePayload(snapshot.Definition.Entry.Schema, payload); len(issues) > 0 {
		return Request{}, ValidationErrors{Issues: issues}
	}
	for key := range payload {
		if len(key) > 0 && key[0] == '_' {
			return Request{}, ValidationErrors{Issues: []ValidationIssue{issue("reserved_key", "payload", key, fmt.Sprintf("payload key %q is reserved", key), "remove top-level keys starting with underscore")}}
		}
	}
	now := time.Now().UTC()
	requestID := uuid.NewString()
	executionID := uuid.NewString()
	start := snapshot.Definition.StartBlock()
	blocks := map[string]BlockState{
		start.ID: {
			BlockID:     start.ID,
			Status:      BlockRuntimeStatusActive,
			ExecutionID: executionID,
			ActivatedAt: ptr(now),
		},
	}
	contextState := maps.Clone(payload)
	SetSystemValue(contextState, "request.requestId", requestID)
	SetSystemValue(contextState, "workflow.commitHash", snapshot.CommitHash)
	SetSystemValue(contextState, "workflow.shortCommitHash", snapshot.ShortCommitHash)
	SetSystemValue(contextState, "workflow.sourceRef", snapshot.SourceRef)
	SetSystemValue(contextState, "workflow.snapshotId", snapshot.SnapshotID)
	request := Request{
		RequestID:               requestID,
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
	events := []RequestEvent{newTransitionEvent(now, requestID, executionID, workflow.EventTypeRequestCreated, "request created on active workflow", map[string]any{workflow.EventPayloadWorkflowCommitHash: snapshot.CommitHash}, correlationID)}
	events = append(events, newTransitionEvent(now, requestID, executionID, workflow.EventTypeStepActivated, "start block activated", map[string]any{workflow.EventPayloadBlockID: start.ID}, correlationID))
	if err := s.repo.CreateRequest(ctx, request, events); err != nil {
		return Request{}, err
	}
	return request, nil
}

func (s *Service) GetRequest(ctx context.Context, requestID string) (Request, error) {
	request, err := s.repo.GetRequest(ctx, requestID)
	if err != nil {
		return Request{}, err
	}
	request.Events, _ = s.repo.ListEvents(ctx, requestID, requestEventHistoryLimit)
	return request, nil
}

func (s *Service) ListRequests(ctx context.Context, includeCompleted bool) ([]Request, error) {
	return s.repo.ListRequests(ctx, includeCompleted)
}

func (s *Service) RuntimeSummary(ctx context.Context) (RuntimeSummary, error) {
	activeSnapshot, err := s.repo.ActiveSnapshot(ctx)
	noActiveWorkflow := errors.Is(err, ErrNoActiveWorkflow)
	if err != nil && !noActiveWorkflow {
		return RuntimeSummary{}, err
	}
	requests, err := s.repo.ListRequests(ctx, true)
	if err != nil {
		return RuntimeSummary{}, err
	}
	status, _ := s.repo.RuntimeStatus(ctx)
	recentEvents, _ := s.repo.ListRecentEvents(ctx, runtimeRecentEventLimit)
	activeCount := 0
	completedCount := 0
	incidentCount := 0
	for _, request := range requests {
		switch request.Status {
		case RequestStatusActive:
			activeCount++
		case RequestStatusCompleted, RequestStatusFailed:
			completedCount++
		case RequestStatusIncidentRestartable:
			incidentCount++
		}
	}
	recentLogs := []LogEntry{}
	if s.logEntriesFn != nil {
		recentLogs = s.logEntriesFn()
	}
	serviceTopics := []string{}
	definition := activeSnapshot.Definition
	if !noActiveWorkflow {
		serviceTopics = s.executor.Topics(activeSnapshot.Definition)
	} else {
		definition.Blocks = []BlockSpec{}
	}
	return RuntimeSummary{
		System:             map[string]any{"now": time.Now().UTC()},
		WorkflowStatus:     status,
		ActiveRequests:     activeCount,
		CompletedRequests:  completedCount,
		IncidentRequests:   incidentCount,
		ServiceTopics:      serviceTopics,
		RecentEvents:       recentEvents,
		RecentLogs:         recentLogs,
		WorkflowDefinition: definition,
		WorkflowValidation: status.ValidationIssues,
	}, nil
}

func (s *Service) HandleReceive(ctx context.Context, requestID, executionID, topic string, payload map[string]any, correlationID string) (Request, error) {
	lock := s.lock(requestID)
	lock.Lock()
	defer lock.Unlock()

	request, err := s.repo.GetRequest(ctx, requestID)
	if err != nil {
		return Request{}, err
	}
	if request.Status == RequestStatusCancelled || request.Status == RequestStatusCompleted || request.Status == RequestStatusFailed {
		return Request{}, ErrInvalidReceiveState
	}
	version, err := s.workflowForRequest(ctx, request)
	if err != nil {
		return Request{}, err
	}
	blockByID := version.Definition.BlockMap()
	events := make([]RequestEvent, 0)
	now := time.Now().UTC()
	found := false
	for idx, execution := range request.ActiveExecutions {
		if execution.ExecutionID != executionID {
			continue
		}
		block := blockByID[execution.BlockID]
		if execution.Status != ExecutionStatusWaiting || block.Kind != BlockKindReceive || block.Topic != topic {
			return Request{}, ErrInvalidReceiveState
		}
		for key, value := range payload {
			if err := Set(request.Context, key, value); err != nil {
				return Request{}, ValidationErrors{Issues: []ValidationIssue{issue("invalid_context_mutation", key, key, err.Error(), "use only non-system top-level keys")}}
			}
		}
		request.ActiveExecutions[idx].Status = ExecutionStatusActive
		request.ActiveExecutions[idx].WaitingTopic = ""
		request.ActiveExecutions[idx].UpdatedAt = now
		blockState := request.Blocks[execution.BlockID]
		blockState.Status = BlockRuntimeStatusCompleted
		blockState.CompletedAt = ptr(now)
		blockState.WaitingTopic = ""
		request.Blocks[execution.BlockID] = blockState
		next, ok := firstOutgoing(block)
		if !ok {
			return Request{}, ErrInvalidReceiveState
		}
		activateExecution(&request, idx, next.To, executionID, now)
		events = append(events, newTransitionEvent(now, requestID, executionID, workflow.EventTypeReceiveMessageAccepted, "receive topic accepted", map[string]any{workflow.EventPayloadTopic: topic}, correlationID))
		events = append(events, newTransitionEvent(now, requestID, executionID, workflow.EventTypeStepActivated, fmt.Sprintf("block %s activated", next.To), map[string]any{workflow.EventPayloadBlockID: next.To, workflow.EventPayloadEdgeID: next.ID}, correlationID))
		found = true
		break
	}
	if !found {
		return Request{}, ErrInvalidReceiveState
	}
	request.Revision++
	request.UpdatedAt = now
	if err := s.repo.UpdateRequest(ctx, request, events, request.Revision-1); err != nil {
		return Request{}, err
	}
	return request, nil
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
	now := time.Now().UTC()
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
		for idx := range request.ActiveExecutions {
			if request.ActiveExecutions[idx].ExecutionID == request.Incident.ExecutionID {
				request.ActiveExecutions[idx].Status = ExecutionStatusActive
				request.ActiveExecutions[idx].BlockID = request.Incident.BlockID
				request.ActiveExecutions[idx].UpdatedAt = now
			}
		}
		request.Status = RequestStatusActive
		request.Incident = nil
		events = append(events, newTransitionEvent(now, requestID, action.ExecutionID, workflow.EventTypeOperatorRestarted, "operator restarted incident execution", nil, action.CorrelationID))
	default:
		return Request{}, ErrInvalidOperator
	}
	request.Revision++
	request.UpdatedAt = now
	if err := s.repo.UpdateRequest(ctx, request, events, request.Revision-1); err != nil {
		return Request{}, err
	}
	return request, nil
}

func (s *Service) TeleportRequest(ctx context.Context, requestID string, input TeleportInput, correlationID string) (Request, error) {
	if input.TargetBlockID == "" {
		return Request{}, ErrInvalidOperator
	}
	lock := s.lock(requestID)
	lock.Lock()
	defer lock.Unlock()

	request, err := s.repo.GetRequest(ctx, requestID)
	if err != nil {
		return Request{}, err
	}
	var snapshot WorkflowSnapshot
	switch {
	case input.TargetWorkflowSnapshotID != "":
		snapshot, err = s.repo.WorkflowSnapshot(ctx, input.TargetWorkflowSnapshotID)
	case input.TargetWorkflowCommitHash != "":
		snapshot, err = s.repo.WorkflowSnapshotByCommitHash(ctx, input.TargetWorkflowCommitHash)
	case request.WorkflowSnapshotID != "":
		snapshot, err = s.repo.WorkflowSnapshot(ctx, request.WorkflowSnapshotID)
	default:
		snapshot, err = s.repo.WorkflowSnapshotByCommitHash(ctx, request.WorkflowCommitHash)
	}
	if err != nil {
		return Request{}, err
	}
	blockByID := snapshot.Definition.BlockMap()
	block, ok := blockByID[input.TargetBlockID]
	if !ok || block.Kind == BlockKindStart {
		return Request{}, ErrInvalidOperator
	}
	now := time.Now().UTC()
	executionID := uuid.NewString()
	for idx := range request.ActiveExecutions {
		request.ActiveExecutions[idx].Status = ExecutionStatusCancelled
		request.ActiveExecutions[idx].UpdatedAt = now
	}
	request.ActiveExecutions = append(request.ActiveExecutions, ExecutionState{ExecutionID: executionID, BlockID: input.TargetBlockID, Status: ExecutionStatusActive, StartedAt: now, UpdatedAt: now})
	request.ActiveExecutions = filterActiveExecutions(request.ActiveExecutions)
	request.WorkflowName = snapshot.Definition.Name
	request.WorkflowSnapshotID = snapshot.SnapshotID
	request.WorkflowCommitHash = snapshot.CommitHash
	request.WorkflowShortCommitHash = snapshot.ShortCommitHash
	request.WorkflowSourceRef = snapshot.SourceRef
	request.Status = RequestStatusActive
	request.Incident = nil
	SetSystemValue(request.Context, "workflow.commitHash", snapshot.CommitHash)
	SetSystemValue(request.Context, "workflow.shortCommitHash", snapshot.ShortCommitHash)
	SetSystemValue(request.Context, "workflow.sourceRef", snapshot.SourceRef)
	SetSystemValue(request.Context, "workflow.snapshotId", snapshot.SnapshotID)
	request.Blocks[input.TargetBlockID] = BlockState{BlockID: input.TargetBlockID, Status: BlockRuntimeStatusActive, ExecutionID: executionID, ActivatedAt: ptr(now)}
	request.Revision++
	request.UpdatedAt = now
	events := []RequestEvent{newTransitionEvent(now, requestID, executionID, workflow.EventTypeRequestTeleported, "operator teleported request", map[string]any{workflow.EventPayloadTargetWorkflowCommitHash: snapshot.CommitHash, workflow.EventPayloadTargetBlockID: input.TargetBlockID}, correlationID)}
	if err := s.repo.UpdateRequest(ctx, request, events, request.Revision-1); err != nil {
		return Request{}, err
	}
	return request, nil
}

func (s *Service) TopicUsages(ctx context.Context) ([]TopicUsage, error) {
	activeSnapshot, err := s.repo.ActiveSnapshot(ctx)
	if errors.Is(err, ErrNoActiveWorkflow) {
		return []TopicUsage{}, nil
	}
	if err != nil {
		return nil, err
	}
	usages := topicDeclarations(activeSnapshot.SourceContract)
	requests, err := s.repo.ListRequests(ctx, false)
	if err != nil {
		return nil, err
	}
	for _, request := range requests {
		snapshot, err := s.workflowForRequest(ctx, request)
		if err != nil {
			return nil, err
		}
		blocks := snapshot.Definition.BlockMap()
		for _, execution := range request.ActiveExecutions {
			block := blocks[execution.BlockID]
			if block.Topic == "" {
				continue
			}
			usage := usages[block.Topic]
			if usage.Topic == "" {
				usage = TopicUsage{Topic: block.Topic, Kind: string(block.Kind), Name: block.Title, Deprecated: block.Deprecated}
			}
			usage.ActiveRequests++
			if execution.Status == ExecutionStatusWaiting {
				usage.WaitingRequests++
			}
			usage.WorkflowCommitHashes = appendUnique(usage.WorkflowCommitHashes, request.WorkflowCommitHash)
			usages[block.Topic] = usage
		}
	}
	items := make([]TopicUsage, 0, len(usages))
	for _, usage := range usages {
		usage.SafeToRemove = usage.ActiveRequests == 0
		sort.Strings(usage.WorkflowCommitHashes)
		items = append(items, usage)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Topic < items[j].Topic })
	return items, nil
}

func (s *Service) ActiveWorkflow(ctx context.Context) (WorkflowSnapshot, error) {
	return s.repo.ActiveSnapshot(ctx)
}

func (s *Service) RuntimeStatus(ctx context.Context) (RuntimeStatus, error) {
	return s.repo.RuntimeStatus(ctx)
}

func (s *Service) RuntimeQueue(ctx context.Context) (RuntimeQueueSummary, error) {
	return s.repo.RuntimeQueue(ctx)
}

func (s *Service) RuntimeWorkers(ctx context.Context) ([]RuntimeWorkerSummary, error) {
	return s.repo.RuntimeWorkers(ctx)
}

func (s *Service) PublishWorkflow(ctx context.Context, definition WorkflowDefinition, sourceContract string, source SourceMetadata) (WorkflowSnapshot, error) {
	source = ensureSourceMetadata(source, sourceContract)
	if current, err := s.repo.ActiveSnapshot(ctx); err == nil && current.SnapshotID == source.SourceGraphHash {
		return current, nil
	}
	latestRevision, err := s.repo.LatestSnapshotRevision(ctx, source.SourceGraphHash)
	if err != nil {
		return WorkflowSnapshot{}, err
	}
	published, err := buildSnapshot(definition, sourceContract, source, latestRevision+1, WorkflowSnapshotLifecycleActive)
	if err != nil {
		return WorkflowSnapshot{}, err
	}
	status := RuntimeStatus{ObservedAt: time.Now().UTC(), Healthy: true, SnapshotID: published.SnapshotID, CommitHash: published.CommitHash, ShortCommitHash: published.ShortCommitHash, SourceRef: published.SourceRef, SourceGraphHash: published.SourceGraphHash}
	if err := s.repo.PublishSnapshot(ctx, published, status); err != nil {
		return WorkflowSnapshot{}, err
	}
	return published, nil
}

func (s *Service) MarkWorkflowDeploymentError(ctx context.Context, err error) error {
	status, _ := s.repo.RuntimeStatus(ctx)
	status.ObservedAt = time.Now().UTC()
	status.Healthy = false
	status.LastError = err.Error()
	return s.repo.UpdateRuntimeStatus(ctx, status)
}

func (s *Service) DeployWorkflow(ctx context.Context, input CreateDeploymentInput) (WorkflowDeployment, error) {
	if input.Source.Type == "" {
		input.Source.Type = "git"
	}
	current, currentErr := s.repo.ActiveSnapshot(ctx)
	definition, sourceContract, sourceMeta, err := LoadDefinitionDeploymentSource(ctx, input.Source)
	if err != nil {
		_ = s.MarkWorkflowDeploymentError(ctx, err)
		return WorkflowDeployment{}, err
	}
	sourceMeta = ensureSourceMetadata(sourceMeta, sourceContract)
	status := WorkflowDeploymentStatusActive
	var snapshot WorkflowSnapshot
	if currentErr == nil && current.SnapshotID == sourceMeta.SourceGraphHash {
		snapshot = current
		status = WorkflowDeploymentStatusUnchanged
	} else {
		latestRevision, err := s.repo.LatestSnapshotRevision(ctx, sourceMeta.SourceGraphHash)
		if err != nil {
			_ = s.MarkWorkflowDeploymentError(ctx, err)
			return WorkflowDeployment{}, err
		}
		snapshot, err = buildSnapshot(definition, sourceContract, sourceMeta, latestRevision+1, WorkflowSnapshotLifecycleActive)
		if err != nil {
			_ = s.MarkWorkflowDeploymentError(ctx, err)
			return WorkflowDeployment{}, err
		}
	}
	deployment := WorkflowDeployment{
		DeploymentID: uuid.NewString(),
		Status:       status,
		SnapshotID:   snapshot.SnapshotID,
		Source:       input.Source,
		CI:           input.CI,
		Actor:        input.Actor,
		Snapshot:     snapshot,
		CreatedAt:    time.Now().UTC(),
	}
	if deployment.Source.CommitHash == "" {
		deployment.Source.CommitHash = snapshot.CommitHash
	}
	deployment.Source.ShortCommitHash = snapshot.ShortCommitHash
	deployment.Source.Content = ""
	runtimeStatus := RuntimeStatus{ObservedAt: time.Now().UTC(), Healthy: true, SnapshotID: snapshot.SnapshotID, CommitHash: snapshot.CommitHash, ShortCommitHash: snapshot.ShortCommitHash, SourceRef: snapshot.SourceRef, SourceGraphHash: snapshot.SourceGraphHash}
	if err := s.repo.PublishDeployment(ctx, snapshot, runtimeStatus, deployment); err != nil {
		return WorkflowDeployment{}, err
	}
	return deployment, nil
}

func (s *Service) AdvanceAll(ctx context.Context) error {
	_, err := s.AdvanceAllWithCount(ctx)
	return err
}

func (s *Service) AdvanceAllWithCount(ctx context.Context) (int, error) {
	if _, err := s.repo.ActiveSnapshot(ctx); errors.Is(err, ErrNoActiveWorkflow) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	executions, err := s.repo.ClaimReadyExecutions(ctx, s.workerID, s.workerBatch, now.Add(s.leaseTTL), now)
	if err != nil {
		return 0, err
	}
	limit := s.workerConcurrency
	if limit < 1 {
		limit = 1
	}
	sem := make(chan struct{}, limit)
	var wg sync.WaitGroup
	for _, execution := range executions {
		execution := execution
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			_ = s.AdvanceExecution(ctx, execution)
		}()
	}
	wg.Wait()
	return len(executions), nil
}

func (s *Service) AdvanceRequest(ctx context.Context, requestID string) error {
	return s.advanceRequest(ctx, requestID, "")
}

func (s *Service) AdvanceExecution(ctx context.Context, execution WorkflowExecution) error {
	return s.advanceRequest(ctx, execution.RequestID, execution.ExecutionID)
}

func (s *Service) advanceRequest(ctx context.Context, requestID, onlyExecutionID string) error {
	lock := s.lock(requestID)
	lock.Lock()
	defer lock.Unlock()

	request, err := s.repo.GetRequest(ctx, requestID)
	if err != nil {
		return err
	}
	if request.Status != RequestStatusActive {
		return nil
	}
	version, err := s.workflowForRequest(ctx, request)
	if err != nil {
		return err
	}
	blocks := version.Definition.BlockMap()
	events := make([]RequestEvent, 0)
	now := time.Now().UTC()
	step := advanceStep{
		service: s,
		ctx:     ctx,
		version: version,
		request: &request,
		events:  &events,
		now:     now,
	}
	changed := false
	for idx, execution := range request.ActiveExecutions {
		if onlyExecutionID != "" && execution.ExecutionID != onlyExecutionID {
			continue
		}
		block := blocks[execution.BlockID]
		if execution.Status != ExecutionStatusActive && !isDueWaitingExecution(execution, block, now) {
			continue
		}
		changed = true
		step.handleExecution(idx, execution, block)
		if request.Status != RequestStatusActive {
			break
		}
	}
	if !changed {
		return nil
	}
	request.Revision++
	request.UpdatedAt = now
	request.ActiveExecutions = filterActiveExecutions(request.ActiveExecutions)
	if len(request.ActiveExecutions) == 0 && request.Status == RequestStatusActive {
		request.Status = RequestStatusCompleted
	}
	if err := s.repo.UpdateRequest(ctx, request, events, request.Revision-1); err != nil {
		return err
	}
	return nil
}

type advanceStep struct {
	service *Service
	ctx     context.Context
	version WorkflowSnapshot
	request *Request
	events  *[]RequestEvent
	now     time.Time
}

func (step advanceStep) handleExecution(idx int, execution ExecutionState, block BlockSpec) {
	switch block.Kind {
	case BlockKindStart, BlockKindTask:
		step.handleLinearBlock(idx, execution, block)
	case BlockKindService:
		step.handleServiceBlock(idx, execution, block)
	case BlockKindExclusiveGateway, BlockKindLoopGateway:
		step.handleGatewayBlock(idx, execution, block)
	case BlockKindReceive:
		step.handleReceiveBlock(idx, execution, block)
	case BlockKindTimer:
		step.handleTimerBlock(idx, execution, block)
	case BlockKindFinish:
		step.handleFinishBlock(execution, block)
	case BlockKindKill:
		step.handleKillBlock(idx, execution, block)
	default:
		step.handleUnsupportedBlock(idx, execution, block)
	}
}

func (step advanceStep) handleLinearBlock(idx int, execution ExecutionState, block BlockSpec) {
	step.completeAndActivateFirstOutgoing(idx, execution, block, workflow.EventTypeStepCompleted, fmt.Sprintf("block %s completed", block.ID), func(next FlowEdgeSpec) map[string]any {
		return map[string]any{workflow.EventPayloadBlockID: block.ID, workflow.EventPayloadEdgeID: next.ID, workflow.EventPayloadTo: next.To}
	})
}

func (step advanceStep) handleServiceBlock(idx int, execution ExecutionState, block BlockSpec) {
	step.addEvent(execution.ExecutionID, workflow.EventTypeServiceTopicDispatch, "service topic dispatched", map[string]any{workflow.EventPayloadBlockID: block.ID, workflow.EventPayloadTopic: block.Topic})
	step.request.ActiveExecutions[idx].Status = ExecutionStatusActive
	step.request.ActiveExecutions[idx].WakeUpAt = nil
	step.request.ActiveExecutions[idx].Attempts++
	mutations, execErr := step.executeService(execution, block)
	if execErr != nil {
		step.routeServiceFailure(idx, execution, block, execErr)
		return
	}
	for path, value := range mutations {
		if err := Set(step.request.Context, path, value); err != nil {
			step.markIncident(idx, execution, block, err.Error(), "service mutations failed", map[string]any{workflow.EventPayloadBlockID: block.ID})
			return
		}
	}
	current := step.completeBlock(block.ID)
	current.WakeUpAt = nil
	current.LastError = ""
	step.request.Blocks[block.ID] = current
	step.completeAndActivateFirstOutgoingFromCompletedBlock(idx, execution, block, workflow.EventTypeServiceTopicResult, "service topic completed", func(FlowEdgeSpec) map[string]any {
		return map[string]any{workflow.EventPayloadBlockID: block.ID, workflow.EventPayloadTopic: block.Topic}
	})
}

func (step advanceStep) executeService(execution ExecutionState, block BlockSpec) (map[string]any, error) {
	idempotencyKey := serviceCallID(step.request.RequestID, execution.ExecutionID, block.ID)
	reserved, _, err := step.service.repo.ReserveServiceCall(step.ctx, ServiceCallResult{
		IdempotencyKey: idempotencyKey,
		RequestID:      step.request.RequestID,
		ExecutionID:    execution.ExecutionID,
		BlockID:        block.ID,
		Status:         ServiceCallStatusInFlight,
		Response:       map[string]any{},
		CreatedAt:      step.now,
		UpdatedAt:      step.now,
	})
	if err != nil {
		return nil, err
	}
	if reserved.Status == ServiceCallStatusCompleted {
		return reserved.Response, nil
	}
	mutations, execErr := step.service.executor.Execute(step.ctx, step.version, *step.request, execution, block)
	result := ServiceCallResult{
		IdempotencyKey: idempotencyKey,
		RequestID:      step.request.RequestID,
		ExecutionID:    execution.ExecutionID,
		BlockID:        block.ID,
		Status:         ServiceCallStatusCompleted,
		Response:       mutations,
		CreatedAt:      reserved.CreatedAt,
		UpdatedAt:      step.now,
	}
	if execErr != nil {
		result.Status = ServiceCallStatusFailed
		result.Error = execErr.Error()
	}
	if err := step.service.repo.CompleteServiceCall(step.ctx, result); err != nil {
		return nil, err
	}
	return mutations, execErr
}

func (step advanceStep) handleGatewayBlock(idx int, execution ExecutionState, block BlockSpec) {
	step.completeBlock(block.ID)
	next, err := selectConditionalOutgoing(block, step.request.Context)
	if err != nil {
		step.markIncident(idx, execution, block, err.Error(), "gateway condition failed", map[string]any{workflow.EventPayloadBlockID: block.ID, workflow.EventPayloadError: err.Error()})
		return
	}
	step.activateNextBlock(idx, next.To, execution.ExecutionID)
	eventType := workflow.EventTypeGatewayRouted
	payload := map[string]any{workflow.EventPayloadBlockID: block.ID, workflow.EventPayloadEdgeID: next.ID, workflow.EventPayloadTo: next.To}
	if block.Kind == BlockKindLoopGateway {
		eventType = workflow.EventTypeLoopRouted
		payload[workflow.EventPayloadLoopRole] = next.LoopRole
	}
	step.addEvent(execution.ExecutionID, eventType, fmt.Sprintf("%s %s selected %s", block.Kind, block.ID, next.To), payload)
	step.addActivatedEvent(execution.ExecutionID, next.To, next.ID)
}

func (step advanceStep) handleReceiveBlock(idx int, execution ExecutionState, block BlockSpec) {
	current := step.request.Blocks[block.ID]
	current.Status = BlockRuntimeStatusWaiting
	current.WaitingTopic = block.Topic
	step.request.Blocks[block.ID] = current
	step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
	step.request.ActiveExecutions[idx].WaitingTopic = block.Topic
	step.request.ActiveExecutions[idx].UpdatedAt = step.now
	step.addEvent(execution.ExecutionID, workflow.EventTypeStepWaiting, "execution is waiting on receive topic", map[string]any{workflow.EventPayloadBlockID: block.ID, workflow.EventPayloadTopic: block.Topic})
}

func (step advanceStep) handleTimerBlock(idx int, execution ExecutionState, block BlockSpec) {
	if execution.Status == ExecutionStatusWaiting {
		current := step.completeBlock(block.ID)
		current.WakeUpAt = nil
		step.request.Blocks[block.ID] = current
		step.completeAndActivateFirstOutgoingFromCompletedBlock(idx, execution, block, workflow.EventTypeTimerFired, "timer fired", func(FlowEdgeSpec) map[string]any {
			return map[string]any{workflow.EventPayloadBlockID: block.ID}
		})
		return
	}
	duration, err := time.ParseDuration(block.Duration)
	if err != nil {
		current := step.request.Blocks[block.ID]
		current.LastError = err.Error()
		step.request.Blocks[block.ID] = current
		step.markIncident(idx, execution, block, err.Error(), "timer duration is invalid", map[string]any{workflow.EventPayloadBlockID: block.ID, workflow.EventPayloadError: err.Error()})
		return
	}
	wakeUpAt := step.now.Add(duration)
	current := step.request.Blocks[block.ID]
	current.Status = BlockRuntimeStatusWaiting
	current.WakeUpAt = &wakeUpAt
	step.request.Blocks[block.ID] = current
	step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
	step.request.ActiveExecutions[idx].WakeUpAt = &wakeUpAt
	step.request.ActiveExecutions[idx].UpdatedAt = step.now
	step.addEvent(execution.ExecutionID, workflow.EventTypeTimerScheduled, "timer scheduled", map[string]any{workflow.EventPayloadBlockID: block.ID, workflow.EventPayloadWakeUpAt: wakeUpAt})
}

func (step advanceStep) handleFinishBlock(execution ExecutionState, block BlockSpec) {
	step.completeBlock(block.ID)
	for executionIndex := range step.request.ActiveExecutions {
		if step.request.ActiveExecutions[executionIndex].ExecutionID == execution.ExecutionID {
			step.request.ActiveExecutions[executionIndex].Status = ExecutionStatusCompleted
		} else {
			step.request.ActiveExecutions[executionIndex].Status = ExecutionStatusCancelled
			step.addEvent(step.request.ActiveExecutions[executionIndex].ExecutionID, workflow.EventTypeExecutionCancelledByFinish, "execution cancelled because request reached finish", map[string]any{workflow.EventPayloadFinishBlockID: block.ID})
		}
		step.request.ActiveExecutions[executionIndex].UpdatedAt = step.now
	}
	step.request.Status = RequestStatusCompleted
	step.addEvent(execution.ExecutionID, workflow.EventTypeRequestCompleted, "request reached finish block", map[string]any{workflow.EventPayloadBlockID: block.ID})
}

func (step advanceStep) handleKillBlock(idx int, execution ExecutionState, block BlockSpec) {
	step.completeBlock(block.ID)
	step.request.ActiveExecutions[idx].Status = ExecutionStatusKilled
	step.request.ActiveExecutions[idx].UpdatedAt = step.now
	step.addEvent(execution.ExecutionID, workflow.EventTypeTokenKilled, "execution token reached kill block", map[string]any{workflow.EventPayloadBlockID: block.ID})
}

func (step advanceStep) handleUnsupportedBlock(idx int, execution ExecutionState, block BlockSpec) {
	reason := fmt.Sprintf("block kind %s has no runtime implementation", block.Kind)
	current := step.request.Blocks[block.ID]
	current.LastError = reason
	step.request.Blocks[block.ID] = current
	step.markIncident(idx, execution, block, reason, "block kind is not executable", map[string]any{workflow.EventPayloadBlockID: block.ID, workflow.EventPayloadKind: block.Kind})
}

func (step advanceStep) routeServiceFailure(idx int, execution ExecutionState, block BlockSpec, execErr error) {
	current := step.request.Blocks[block.ID]
	failMessage, isFail := failReason(execErr)
	if declared, ok := MatchBlockError(block, execErr.Error()); ok {
		errorName := declared.Name
		current.LastError = block.Title + "." + errorName
		step.request.Blocks[block.ID] = current
		if target := ErrorRouteTarget(block, errorName); target != "" {
			step.completeBlock(block.ID)
			step.activateNextBlock(idx, target, execution.ExecutionID)
			step.addEvent(execution.ExecutionID, workflow.EventTypeServiceTopicErrorRouted, "declared service error routed", map[string]any{workflow.EventPayloadBlockID: block.ID, workflow.EventPayloadTopic: block.Topic, workflow.EventPayloadError: errorName, workflow.EventPayloadTo: target})
			step.addEvent(execution.ExecutionID, workflow.EventTypeStepActivated, fmt.Sprintf("block %s activated", target), map[string]any{workflow.EventPayloadBlockID: target})
			return
		}
		if block.FailTarget != "" {
			step.completeBlock(block.ID)
			step.activateNextBlock(idx, block.FailTarget, execution.ExecutionID)
			step.addEvent(execution.ExecutionID, workflow.EventTypeServiceTopicFailed, "declared service error routed to on_fail target", map[string]any{workflow.EventPayloadBlockID: block.ID, workflow.EventPayloadTopic: block.Topic, workflow.EventPayloadError: errorName, workflow.EventPayloadTo: block.FailTarget})
			step.addEvent(execution.ExecutionID, workflow.EventTypeStepActivated, fmt.Sprintf("block %s activated", block.FailTarget), map[string]any{workflow.EventPayloadBlockID: block.FailTarget})
			return
		}
		step.failRequest(idx, execution.ExecutionID, workflow.EventTypeRequestFailed, "declared service error failed request", map[string]any{workflow.EventPayloadBlockID: block.ID, workflow.EventPayloadTopic: block.Topic, workflow.EventPayloadError: errorName})
		return
	}
	if retryAt, ok := nextRetryAt(block, step.request.ActiveExecutions[idx].Attempts, step.now); ok {
		current.Status = BlockRuntimeStatusWaiting
		current.LastError = execErr.Error()
		current.WakeUpAt = &retryAt
		step.request.Blocks[block.ID] = current
		step.request.ActiveExecutions[idx].Status = ExecutionStatusWaiting
		step.request.ActiveExecutions[idx].WakeUpAt = &retryAt
		step.request.ActiveExecutions[idx].UpdatedAt = step.now
		step.addEvent(execution.ExecutionID, workflow.EventTypeServiceTopicRetryScheduled, "service topic retry scheduled", map[string]any{workflow.EventPayloadBlockID: block.ID, workflow.EventPayloadTopic: block.Topic, workflow.EventPayloadAttempt: step.request.ActiveExecutions[idx].Attempts, workflow.EventPayloadRetryAt: retryAt})
		return
	}
	if isFail {
		current.LastError = failMessage
		step.request.Blocks[block.ID] = current
		if block.FailTarget != "" {
			step.completeBlock(block.ID)
			step.activateNextBlock(idx, block.FailTarget, execution.ExecutionID)
			step.addEvent(execution.ExecutionID, workflow.EventTypeServiceTopicFailed, "service topic failed and routed to on_fail target", map[string]any{workflow.EventPayloadBlockID: block.ID, workflow.EventPayloadTopic: block.Topic, workflow.EventPayloadError: failMessage, workflow.EventPayloadTo: block.FailTarget})
			step.addEvent(execution.ExecutionID, workflow.EventTypeStepActivated, fmt.Sprintf("block %s activated", block.FailTarget), map[string]any{workflow.EventPayloadBlockID: block.FailTarget})
			return
		}
		step.failRequest(idx, execution.ExecutionID, workflow.EventTypeRequestFailed, "service topic failed", map[string]any{workflow.EventPayloadBlockID: block.ID, workflow.EventPayloadTopic: block.Topic, workflow.EventPayloadError: failMessage})
		return
	}
	current.LastError = execErr.Error()
	step.request.Blocks[block.ID] = current
	step.markIncident(idx, execution, block, execErr.Error(), "service topic execution failed", map[string]any{workflow.EventPayloadBlockID: block.ID, workflow.EventPayloadError: execErr.Error()})
}

func (step advanceStep) markIncident(idx int, execution ExecutionState, block BlockSpec, reason, eventMessage string, payload map[string]any) {
	step.request.ActiveExecutions[idx].Status = ExecutionStatusIncident
	step.request.ActiveExecutions[idx].UpdatedAt = step.now
	step.request.Status = RequestStatusIncidentRestartable
	step.request.Incident = &Incident{ExecutionID: execution.ExecutionID, BlockID: block.ID, Reason: reason, CreatedAt: step.now}
	if eventMessage != "" {
		step.addEvent(execution.ExecutionID, workflow.EventTypeIncidentCreated, eventMessage, payload)
	}
}

func (step advanceStep) failRequest(idx int, executionID string, eventType workflow.EventType, message string, payload map[string]any) {
	step.request.ActiveExecutions[idx].Status = ExecutionStatusCompleted
	step.request.Status = RequestStatusFailed
	step.addEvent(executionID, eventType, message, payload)
}

func (step advanceStep) completeBlock(blockID string) BlockState {
	current := step.request.Blocks[blockID]
	current.Status = BlockRuntimeStatusCompleted
	current.CompletedAt = ptr(step.now)
	step.request.Blocks[blockID] = current
	return current
}

func (step advanceStep) activateNextBlock(idx int, blockID, executionID string) {
	activateExecution(step.request, idx, blockID, executionID, step.now)
}

func (step advanceStep) completeAndActivateFirstOutgoing(idx int, execution ExecutionState, block BlockSpec, eventType workflow.EventType, message string, payload func(FlowEdgeSpec) map[string]any) {
	step.completeBlock(block.ID)
	step.completeAndActivateFirstOutgoingFromCompletedBlock(idx, execution, block, eventType, message, payload)
}

func (step advanceStep) completeAndActivateFirstOutgoingFromCompletedBlock(idx int, execution ExecutionState, block BlockSpec, eventType workflow.EventType, message string, payload func(FlowEdgeSpec) map[string]any) {
	next, ok := firstOutgoing(block)
	if !ok {
		step.markIncident(idx, execution, block, "block has no outgoing edge", "", nil)
		return
	}
	step.activateNextBlock(idx, next.To, execution.ExecutionID)
	step.addEvent(execution.ExecutionID, eventType, message, payload(next))
	step.addActivatedEvent(execution.ExecutionID, next.To, next.ID)
}

func (step advanceStep) addActivatedEvent(executionID, blockID, edgeID string) {
	step.addEvent(executionID, workflow.EventTypeStepActivated, fmt.Sprintf("block %s activated", blockID), map[string]any{workflow.EventPayloadBlockID: blockID, workflow.EventPayloadEdgeID: edgeID})
}

func (step advanceStep) addEvent(executionID string, eventType workflow.EventType, message string, payload map[string]any) {
	*step.events = append(*step.events, newTransitionEvent(step.now, step.request.RequestID, executionID, eventType, message, payload, ""))
}

func buildSnapshot(definition WorkflowDefinition, sourceContract string, source SourceMetadata, revision int, lifecycle WorkflowSnapshotLifecycle) (WorkflowSnapshot, error) {
	source = ensureSourceMetadata(source, sourceContract)
	now := time.Now().UTC()
	return WorkflowSnapshot{
		SnapshotID:            source.SourceGraphHash,
		CommitHash:            source.CommitHash,
		ShortCommitHash:       source.ShortCommitHash,
		SourceRef:             source.SourceRef,
		SourceGraphHash:       source.SourceGraphHash,
		SourceGraph:           source.SourceGraph,
		Revision:              revision,
		Lifecycle:             lifecycle,
		Definition:            definition,
		SourceContract:        sourceContract,
		PublishedAt:           now,
		LastContractUpdatedAt: now,
	}, nil
}

func ensureSourceMetadata(source SourceMetadata, sourceContract string) SourceMetadata {
	if source.CommitHash != "" && source.ShortCommitHash != "" && source.SourceGraphHash != "" {
		return source
	}
	return SourceMetadataForContent([]byte(sourceContract))
}

func serviceCallID(requestID, executionID, blockID string) string {
	return requestID + ":" + executionID + ":" + blockID
}

func (s *Service) lock(requestID string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locks[requestID] == nil {
		s.locks[requestID] = &sync.Mutex{}
	}
	return s.locks[requestID]
}

func ptr[T any](value T) *T {
	return &value
}

func newTransitionEvent(occurredAt time.Time, requestID, executionID string, eventType workflow.EventType, message string, payload map[string]any, correlationID string) RequestEvent {
	return workflow.NewEventAt(requestID, executionID, eventType, message, payload, correlationID, occurredAt)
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

func isDueWaitingExecution(execution ExecutionState, block BlockSpec, now time.Time) bool {
	if execution.Status != ExecutionStatusWaiting || execution.WakeUpAt == nil {
		return false
	}
	if block.Kind != BlockKindTimer && block.Kind != BlockKindService {
		return false
	}
	return !now.Before(*execution.WakeUpAt)
}

func nextRetryAt(block BlockSpec, attempts int, now time.Time) (time.Time, bool) {
	if block.Retry == nil || block.Retry.MaxAttempts < 2 || attempts >= block.Retry.MaxAttempts {
		return time.Time{}, false
	}
	backoff := time.Duration(0)
	if block.Retry.Backoff != "" {
		parsed, err := time.ParseDuration(block.Retry.Backoff)
		if err == nil {
			backoff = parsed
		}
	}
	return now.Add(backoff), true
}

func activateExecution(request *Request, index int, blockID, executionID string, now time.Time) {
	request.ActiveExecutions[index].BlockID = blockID
	request.ActiveExecutions[index].Status = ExecutionStatusActive
	request.ActiveExecutions[index].WaitingTopic = ""
	request.ActiveExecutions[index].WakeUpAt = nil
	request.ActiveExecutions[index].Attempts = 0
	request.ActiveExecutions[index].UpdatedAt = now
	request.Blocks[blockID] = BlockState{BlockID: blockID, Status: BlockRuntimeStatusActive, ExecutionID: executionID, ActivatedAt: ptr(now)}
}

func cancelLiveBlockStates(blocks map[string]BlockState, now time.Time) {
	for blockID, block := range blocks {
		if block.Status != BlockRuntimeStatusActive && block.Status != BlockRuntimeStatusWaiting {
			continue
		}
		block.Status = BlockRuntimeStatusCancelled
		block.CompletedAt = ptr(now)
		block.WakeUpAt = nil
		block.WaitingTopic = ""
		blocks[blockID] = block
	}
}

func firstOutgoing(block BlockSpec) (FlowEdgeSpec, bool) {
	if len(block.Outgoing) == 0 {
		return FlowEdgeSpec{}, false
	}
	return block.Outgoing[0], true
}

func selectConditionalOutgoing(block BlockSpec, context map[string]any) (FlowEdgeSpec, error) {
	defaultRoute, hasDefault := FlowEdgeSpec{}, false
	for _, outgoing := range block.Outgoing {
		if outgoing.IsDefault {
			defaultRoute = outgoing
			hasDefault = true
			continue
		}
		matched, err := EvaluateCondition(outgoing.Condition, context)
		if err != nil {
			return FlowEdgeSpec{}, fmt.Errorf("%s %s route %s: %w", block.Kind, block.ID, outgoing.ID, err)
		}
		if matched {
			return outgoing, nil
		}
	}
	if hasDefault {
		return defaultRoute, nil
	}
	return FlowEdgeSpec{}, fmt.Errorf("%s %s has no default route", block.Kind, block.ID)
}

func (s *Service) workflowForRequest(ctx context.Context, request Request) (WorkflowSnapshot, error) {
	if request.WorkflowSnapshotID != "" {
		snapshot, err := s.repo.WorkflowSnapshot(ctx, request.WorkflowSnapshotID)
		if err == nil || !errors.Is(err, ErrNotFound) {
			return snapshot, err
		}
	}
	return s.repo.WorkflowSnapshotByCommitHash(ctx, request.WorkflowCommitHash)
}

func topicDeclarations(sourceContract string) map[string]TopicUsage {
	usages := map[string]TopicUsage{}
	doc, err := orqcontract.ParseBytes([]byte(sourceContract))
	if err != nil {
		return usages
	}
	for _, receiver := range doc.Receivers {
		topic := kebab(receiver.Name)
		usages[topic] = TopicUsage{Topic: topic, Kind: "receiver", Name: receiver.Name, Deprecated: receiver.Deprecated}
	}
	for _, cube := range doc.Cubes {
		topic := kebab(cube.Name)
		usages[topic] = TopicUsage{Topic: topic, Kind: "cube", Name: cube.Name, Deprecated: cube.Deprecated}
	}
	return usages
}

func appendUnique(items []string, value string) []string {
	if slices.Contains(items, value) {
		return items
	}
	return append(items, value)
}

func kebab(name string) string {
	var out strings.Builder
	previousDash := false
	for i, r := range name {
		if r == '_' || r == '-' || r == '.' || r == '/' {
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
