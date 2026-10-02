package runtime

import (
	"context"
	"errors"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
	"github.com/google/uuid"
)

func (s *Service) ActiveWorkflow(ctx context.Context) (WorkflowSnapshot, error) {
	workflows, err := s.repo.ListActiveWorkflows(ctx)
	if err != nil {
		return WorkflowSnapshot{}, err
	}
	if len(workflows) != 1 {
		return WorkflowSnapshot{}, ErrNoActiveWorkflow
	}
	return workflows[0], nil
}

func (s *Service) ListWorkflows(ctx context.Context) ([]WorkflowSnapshot, error) {
	return s.repo.ListActiveWorkflows(ctx)
}

func (s *Service) Workflow(ctx context.Context, workflowID string) (WorkflowSnapshot, error) {
	if workflowID == "" {
		return WorkflowSnapshot{}, ErrNotFound
	}
	snapshot, err := s.repo.ActiveWorkflow(ctx, workflowID)
	if errors.Is(err, ErrNoActiveWorkflow) {
		return WorkflowSnapshot{}, ErrNotFound
	}
	return snapshot, err
}

func (s *Service) WorkflowByCommitHash(ctx context.Context, commitHash string) (WorkflowSnapshot, error) {
	return s.repo.WorkflowSnapshotByCommitHash(ctx, commitHash)
}

func (s *Service) WorkflowVersions(ctx context.Context, workflowID string) ([]WorkflowSnapshot, error) {
	return s.repo.ListWorkflowSnapshots(ctx, workflowID)
}

func (s *Service) Snapshot(ctx context.Context, snapshotID string) (WorkflowSnapshot, error) {
	return s.repo.WorkflowSnapshot(ctx, snapshotID)
}

func (s *Service) CompareWorkflowVersions(ctx context.Context, workflowID, fromID, toID string) (orqgraph.Diff, error) {
	from, err := s.repo.WorkflowSnapshot(ctx, fromID)
	if err != nil {
		return orqgraph.Diff{}, err
	}
	to, err := s.repo.WorkflowSnapshot(ctx, toID)
	if err != nil {
		return orqgraph.Diff{}, err
	}
	if from.Definition.Name != workflowID || to.Definition.Name != workflowID {
		return orqgraph.Diff{}, ErrNotFound
	}
	return orqgraph.Compare(from.Definition, to.Definition)
}

func (s *Service) WorkflowOperatorOverview(ctx context.Context, workflowID, snapshotID string) (workflow.WorkflowOverview, error) {
	if snapshotID == "" {
		active, err := s.repo.ActiveWorkflow(ctx, workflowID)
		if err != nil {
			return workflow.WorkflowOverview{}, err
		}
		snapshotID = active.SnapshotID
	} else {
		snapshot, err := s.repo.WorkflowSnapshot(ctx, snapshotID)
		if err != nil {
			return workflow.WorkflowOverview{}, err
		}
		if snapshot.Definition.Name != workflowID {
			return workflow.WorkflowOverview{}, ErrNotFound
		}
	}
	return s.repo.WorkflowOverview(ctx, workflowID, snapshotID)
}

func (s *Service) DeployWorkflow(ctx context.Context, input CreateDeploymentInput) (WorkflowDeployment, error) {
	if input.Source.Type == "" {
		input.Source.Type = "git"
	}
	definition, sourceContract, sourceMeta, err := LoadDefinitionDeploymentSource(ctx, input.Source)
	if err != nil {
		return WorkflowDeployment{}, err
	}
	sourceMeta = ensureSourceMetadata(sourceMeta, sourceContract)
	current, currentErr := s.repo.ActiveWorkflow(ctx, definition.Name)
	if currentErr != nil && !errors.Is(currentErr, ErrNotFound) && !errors.Is(currentErr, ErrNoActiveWorkflow) {
		return WorkflowDeployment{}, currentErr
	}
	status := WorkflowDeploymentStatusActive
	var snapshot WorkflowSnapshot
	if currentErr == nil && current.SnapshotID == sourceMeta.SourceGraphHash {
		snapshot = current
		status = WorkflowDeploymentStatusUnchanged
	} else if existing, err := s.repo.WorkflowSnapshot(ctx, sourceMeta.SourceGraphHash); err == nil {
		snapshot = existing
	} else if !errors.Is(err, ErrNotFound) {
		return WorkflowDeployment{}, err
	} else {
		latestRevision, err := s.repo.LatestWorkflowSnapshotRevision(ctx, definition.Name)
		if err != nil {
			return WorkflowDeployment{}, err
		}
		snapshot = buildSnapshot(definition, sourceContract, sourceMeta, latestRevision+1, WorkflowSnapshotLifecycleActive)
	}
	deployment := WorkflowDeployment{
		DeploymentID: uuid.NewString(),
		Status:       status,
		SnapshotID:   snapshot.SnapshotID,
		Source:       input.Source,
		CI:           input.CI,
		Actor:        input.Actor,
		Snapshot:     snapshot,
		CreatedAt:    s.now(),
	}
	if deployment.Source.CommitHash == "" {
		deployment.Source.CommitHash = snapshot.CommitHash
	}
	deployment.Source.ShortCommitHash = snapshot.ShortCommitHash
	deployment.Source.Content = ""
	if err := s.repo.PublishDeployment(ctx, snapshot, deployment); err != nil {
		return WorkflowDeployment{}, err
	}
	return deployment, nil
}

func buildSnapshot(definition WorkflowDefinition, sourceContract string, source SourceMetadata, revision int, lifecycle WorkflowSnapshotLifecycle) WorkflowSnapshot {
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
	}
}

func ensureSourceMetadata(source SourceMetadata, sourceContract string) SourceMetadata {
	if source.CommitHash != "" && source.ShortCommitHash != "" && source.SourceGraphHash != "" {
		return source
	}
	return SourceMetadataForContent([]byte(sourceContract))
}
