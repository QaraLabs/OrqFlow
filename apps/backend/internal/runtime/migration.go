package runtime

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"sort"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

func (s *Service) PreviewMigration(ctx context.Context, requestID string, input MigrationInput) (MigrationPreview, error) {
	request, err := s.repo.GetRequest(ctx, requestID)
	if err != nil {
		return MigrationPreview{}, err
	}
	return s.buildMigrationPreview(ctx, request, input)
}

func (s *Service) buildMigrationPreview(ctx context.Context, request Request, input MigrationInput) (MigrationPreview, error) {
	if input.ExpectedRevision == 0 || input.ExpectedRevision != request.Revision {
		return MigrationPreview{}, ErrConflict
	}
	if request.Status != RequestStatusActive && request.Status != RequestStatusIncidentRestartable {
		return MigrationPreview{}, ErrInvalidOperator
	}
	before, err := s.workflowForRequest(ctx, request)
	if err != nil {
		return MigrationPreview{}, err
	}
	after, err := s.repo.WorkflowSnapshot(ctx, input.TargetSnapshotID)
	if err != nil {
		return MigrationPreview{}, err
	}
	if after.Definition.Name != request.WorkflowName || before.Definition.Name != request.WorkflowName {
		return MigrationPreview{}, ErrNotFound
	}
	active := make([]string, 0, len(request.ActiveExecutions))
	for _, execution := range request.ActiveExecutions {
		if execution.Status == ExecutionStatusCompleted || execution.Status == ExecutionStatusCancelled || execution.Status == ExecutionStatusKilled {
			continue
		}
		active = append(active, execution.BlockID)
	}
	issues := orqgraph.ValidateMigration(before.Definition, after.Definition, input.Mapping, active)
	oldBlocks, newBlocks := before.Definition.BlockMap(), after.Definition.BlockMap()
	addIssue := func(code, path, id, message string) {
		issues = append(issues, orqgraph.Issue{Code: code, Path: path, ID: id, Message: message})
	}
	mapID := func(id string) string {
		if mapped, ok := input.Mapping[id]; ok {
			return mapped
		}
		return id
	}
	checkAllCoordination := hasLiveConcurrentMarking(request) || hasPersistedJoinArrivals(request.Context)
	mappedTo := map[string]string{}
	for _, source := range slices.Sorted(maps.Keys(oldBlocks)) {
		target := mapID(source)
		if previous, exists := mappedTo[target]; exists && previous != source {
			addIssue("non_injective_mapping", "mapping/"+source, source, "different source blocks cannot map to one target")
		}
		mappedTo[target] = source
	}
	for _, execution := range request.ActiveExecutions {
		if execution.Status == ExecutionStatusCompleted || execution.Status == ExecutionStatusCancelled || execution.Status == ExecutionStatusKilled {
			continue
		}
		oldBlock := oldBlocks[execution.BlockID]
		targetID := execution.BlockID
		if mapped, ok := input.Mapping[execution.BlockID]; ok {
			targetID = mapped
		}
		newBlock, ok := newBlocks[targetID]
		if !ok {
			continue
		}
		if oldBlock.Kind == BlockKindService && targetID != execution.BlockID {
			addIssue("active_service_rename", "mapping/"+execution.BlockID, execution.BlockID, "active service calls cannot be renamed until the durable job drains")
		}
		if isActiveCoordinator(oldBlock.Kind) {
			if !sameCoordinator(oldBlock, newBlock, mapID) {
				addIssue("active_coordination_changed", "mapping/"+execution.BlockID, execution.BlockID, "active gateway, join, or race routes must remain stable")
			}
		}
		if (execution.ScopeID != "" && mapID(execution.ScopeID) != execution.ScopeID) || (execution.ScopeInterruptID != "" && mapID(execution.ScopeInterruptID) != execution.ScopeInterruptID) {
			addIssue("active_scope_identity", "mapping/"+execution.BlockID, execution.BlockID, "active scope and boundary identities must remain stable")
		}
		if execution.ArrivalID != "" && (oldBlock.Kind == BlockKindJoin || newBlock.Kind == BlockKindJoin) && !hasJoinArrival(newBlock, execution.ArrivalID) {
			addIssue("active_join_arrival", "mapping/"+execution.BlockID, execution.BlockID, "active join arrival IDs must remain stable")
		}
		if execution.ArrivalID != "" && definitionHasJoinArrival(before.Definition, execution.ArrivalID) && !definitionHasJoinArrival(after.Definition, execution.ArrivalID) {
			addIssue("active_join_arrival", "mapping/"+execution.BlockID, execution.BlockID, "active branch arrival IDs must remain available to their join")
		}
		if execution.DelayedTarget != "" && !hasOutgoingRoute(newBlock, execution.DelayedEdgeID, mapID(execution.DelayedTarget)) {
			addIssue("active_delayed_route", "mapping/"+execution.BlockID, execution.BlockID, "an active delayed route target and edge must remain available")
		}
		if execution.RaceTarget != "" && !hasOutgoingRoute(newBlock, execution.RaceEdgeID, mapID(execution.RaceTarget)) {
			addIssue("active_race_route", "mapping/"+execution.BlockID, execution.BlockID, "an active race route target and edge must remain available")
		}
	}
	if checkAllCoordination {
		if !sameWorkflowCoordination(before.Definition, after.Definition, input.Mapping) {
			addIssue("active_coordination_changed", "coordination", "", "coordination structures must remain stable while parallel tokens or saved join arrivals are active")
		}
	}
	sort.Slice(issues, func(i, j int) bool {
		if issues[i].Path == issues[j].Path {
			return issues[i].Code < issues[j].Code
		}
		return issues[i].Path < issues[j].Path
	})
	diff, err := orqgraph.Compare(before.Definition, after.Definition)
	if err != nil {
		return MigrationPreview{}, err
	}
	return MigrationPreview{SourceSnapshotID: before.SnapshotID, TargetSnapshotID: after.SnapshotID, ExpectedRevision: request.Revision, CanMigrate: len(issues) == 0, Issues: issues, Diff: diff}, nil
}

func hasLiveConcurrentMarking(request Request) bool {
	live := 0
	for _, execution := range request.ActiveExecutions {
		if execution.Status == ExecutionStatusCompleted || execution.Status == ExecutionStatusCancelled || execution.Status == ExecutionStatusKilled {
			continue
		}
		live++
		if live > 1 {
			return true
		}
	}
	return false
}

func hasPersistedJoinArrivals(context map[string]any) bool {
	value, ok := workflow.Get(context, workflow.SystemContextKey+"."+systemPathJoins)
	if !ok {
		return false
	}
	joins, ok := value.(map[string]any)
	if !ok {
		return false
	}
	for _, rawGroups := range joins {
		groups, ok := rawGroups.(map[string]any)
		if !ok {
			continue
		}
		for _, arrivals := range groups {
			if values, ok := arrivals.([]any); ok && len(values) > 0 {
				return true
			}
		}
	}
	return false
}

func sameWorkflowCoordination(before, after WorkflowDefinition, mapping map[string]string) bool {
	beforeBlocks, afterBlocks := before.BlockMap(), after.BlockMap()
	mapID := func(id string) string {
		if target, ok := mapping[id]; ok {
			return target
		}
		return id
	}
	seen := make(map[string]bool)
	for id, oldBlock := range beforeBlocks {
		targetID := mapID(id)
		// Saved join arrival state is keyed by the immutable join block ID in
		// request context. ApplyMigration remaps execution positions atomically,
		// but cannot safely rewrite that durable coordination key.
		if isActiveCoordinator(oldBlock.Kind) && targetID != id {
			return false
		}
		newBlock, ok := afterBlocks[targetID]
		if !ok || !sameWorkflowBlockRoutes(oldBlock, newBlock, mapID) {
			return false
		}
		if isActiveCoordinator(oldBlock.Kind) {
			if !isActiveCoordinator(newBlock.Kind) || !sameCoordinator(oldBlock, newBlock, mapID) {
				return false
			}
			seen[targetID] = true
		} else if isActiveCoordinator(newBlock.Kind) {
			return false
		}
	}
	for id, block := range afterBlocks {
		if isActiveCoordinator(block.Kind) && !seen[id] {
			return false
		}
	}
	return true
}

func sameCoordinator(before, after BlockSpec, mapID func(string) string) bool {
	if before.Kind != after.Kind || before.JoinMode != after.JoinMode || before.JoinQuorum != after.JoinQuorum || !reflect.DeepEqual(before.JoinArrivals, after.JoinArrivals) || !reflect.DeepEqual(before.Gateway, after.Gateway) {
		return false
	}
	if mapID(before.ParentID) != after.ParentID {
		return false
	}
	return sameWorkflowBlockRoutes(before, after, mapID)
}

func sameWorkflowBlockRoutes(before, after BlockSpec, mapID func(string) string) bool {
	edges := append([]FlowEdgeSpec(nil), before.Outgoing...)
	for i := range edges {
		edges[i].From = mapID(edges[i].From)
		edges[i].To = mapID(edges[i].To)
		edges[i].Label = "" // Labels are presentation; edge identity and executable routing remain significant.
	}
	current := append([]FlowEdgeSpec(nil), after.Outgoing...)
	for i := range current {
		current[i].Label = ""
	}
	return reflect.DeepEqual(edges, current)
}

func hasJoinArrival(block BlockSpec, arrivalID string) bool {
	for _, arrival := range block.JoinArrivals {
		if arrival.ID == arrivalID {
			return true
		}
	}
	return false
}

func hasOutgoingRoute(block BlockSpec, edgeID, targetID string) bool {
	for _, edge := range block.Outgoing {
		if edge.ID == edgeID && edge.To == targetID {
			return true
		}
	}
	return false
}

func definitionHasJoinArrival(definition WorkflowDefinition, arrivalID string) bool {
	for _, block := range definition.Blocks {
		if hasJoinArrival(block, arrivalID) {
			return true
		}
	}
	return false
}

func isActiveCoordinator(kind BlockKind) bool {
	switch kind {
	case BlockKindExclusiveGateway, BlockKindInclusiveGateway, BlockKindParallelGateway, BlockKindLoopGateway, BlockKindChoose, BlockKindFork, BlockKindJoin, BlockKindRace:
		return true
	default:
		return false
	}
}

func (s *Service) ApplyMigration(ctx context.Context, requestID string, input MigrationInput, correlationID string) (Request, error) {
	lock := s.lock(requestID)
	lock.Lock()
	defer lock.Unlock()
	request, err := s.repo.GetRequest(ctx, requestID)
	if err != nil {
		return Request{}, err
	}
	preview, err := s.buildMigrationPreview(ctx, request, input)
	if err != nil {
		return Request{}, err
	}
	if !preview.CanMigrate {
		return Request{}, ErrInvalidMigration
	}
	target, err := s.repo.WorkflowSnapshot(ctx, preview.TargetSnapshotID)
	if err != nil {
		return Request{}, err
	}
	oldBlocks := request.Blocks
	newBlocks := make(map[string]BlockState, len(oldBlocks))
	mapID := func(id string) string {
		if value, ok := input.Mapping[id]; ok {
			return value
		}
		return id
	}
	for id, state := range oldBlocks {
		targetID := mapID(id)
		if _, exists := newBlocks[targetID]; exists && targetID != id {
			return Request{}, ErrInvalidMigration
		}
		state.BlockID = targetID
		newBlocks[state.BlockID] = state
	}
	request.Blocks = newBlocks
	for i := range request.ActiveExecutions {
		request.ActiveExecutions[i].BlockID = mapID(request.ActiveExecutions[i].BlockID)
		request.ActiveExecutions[i].DelayedTarget = mapID(request.ActiveExecutions[i].DelayedTarget)
		request.ActiveExecutions[i].RaceTarget = mapID(request.ActiveExecutions[i].RaceTarget)
	}
	if request.Incident != nil {
		request.Incident.BlockID = mapID(request.Incident.BlockID)
	}
	request.WorkflowSnapshotID = target.SnapshotID
	request.WorkflowCommitHash = target.CommitHash
	request.WorkflowShortCommitHash = target.ShortCommitHash
	request.WorkflowSourceRef = target.SourceRef
	workflow.SetWorkflowSystemMetadata(request.Context, target)
	now := s.now()
	expected := request.Revision
	request.Revision++
	request.UpdatedAt = now
	event := newTransitionEvent(now, request.RequestID, "", workflow.EventTypeMigrationApplied, "request migrated to workflow snapshot", map[string]any{"fromSnapshotId": preview.SourceSnapshotID, "toSnapshotId": preview.TargetSnapshotID, "mapping": input.Mapping}, correlationID)
	if err := s.repo.UpdateRequest(ctx, request, []RequestEvent{event}, expected); err != nil {
		return Request{}, err
	}
	return request, nil
}
