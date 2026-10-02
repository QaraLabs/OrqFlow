package runtime

import (
	"context"
	"errors"
	"testing"
)

func TestCoverageWorkflowSnapshotsAndStructuralDiff(t *testing.T) {
	ctx := context.Background()
	base := benchmarkDefinition()
	repo := newBenchmarkRepo(t, base)
	service := NewService(repo)
	first, err := service.ActiveWorkflow(ctx)
	if err != nil {
		t.Fatal(err)
	}
	changed := base
	changed.Blocks = append([]BlockSpec(nil), base.Blocks...)
	changed.Blocks[1].Title = "Renamed completion"
	second, err := service.publishWorkflowForTest(ctx, changed, "source revision two", SourceMetadataForContent([]byte("source revision two")))
	if err != nil {
		t.Fatal(err)
	}
	versions, err := service.WorkflowVersions(ctx, base.Name)
	if err != nil || len(versions) != 2 {
		t.Fatalf("workflow versions = %d, %v", len(versions), err)
	}
	loaded, err := service.Snapshot(ctx, first.SnapshotID)
	if err != nil || loaded.SnapshotID != first.SnapshotID {
		t.Fatalf("snapshot lookup = %+v, %v", loaded, err)
	}
	diff, err := service.CompareWorkflowVersions(ctx, base.Name, first.SnapshotID, second.SnapshotID)
	if err != nil || len(diff.Changes) == 0 || !diff.PresentationChanged {
		t.Fatalf("presentation-only diff = %+v, %v", diff, err)
	}
	if _, err := service.CompareWorkflowVersions(ctx, "different-workflow", first.SnapshotID, second.SnapshotID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-workflow comparison = %v", err)
	}
	if _, err := service.Snapshot(ctx, "absent-snapshot"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing snapshot lookup = %v", err)
	}
	if _, err := service.WorkflowVersions(ctx, "absent-workflow"); err != nil {
		t.Fatalf("empty version list should be valid: %v", err)
	}
}
