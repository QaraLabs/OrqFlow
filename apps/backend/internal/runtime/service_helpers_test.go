package runtime

import (
	"context"
	"errors"
)

func (s *Service) publishWorkflowForTest(ctx context.Context, definition WorkflowDefinition, sourceContract string, source SourceMetadata) (WorkflowSnapshot, error) {
	source = ensureSourceMetadata(source, sourceContract)
	if current, err := s.repo.ActiveWorkflow(ctx, definition.Name); err == nil && current.SnapshotID == source.SourceGraphHash {
		return current, nil
	}
	if existing, err := s.repo.WorkflowSnapshot(ctx, source.SourceGraphHash); err == nil {
		if err := s.repo.PublishSnapshot(ctx, existing); err != nil {
			return WorkflowSnapshot{}, err
		}
		return existing, nil
	} else if !errors.Is(err, ErrNotFound) {
		return WorkflowSnapshot{}, err
	}
	latestRevision, err := s.repo.LatestWorkflowSnapshotRevision(ctx, definition.Name)
	if err != nil {
		return WorkflowSnapshot{}, err
	}
	published := buildSnapshot(definition, sourceContract, source, latestRevision+1, WorkflowSnapshotLifecycleActive)
	if err := s.repo.PublishSnapshot(ctx, published); err != nil {
		return WorkflowSnapshot{}, err
	}
	return published, nil
}
