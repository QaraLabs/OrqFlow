package runtime

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestWorkflowForRequestDoesNotFallbackWhenPinnedSnapshotIsMissing(t *testing.T) {
	ctx := context.Background()
	repo := newBenchmarkRepo(t, benchmarkDefinition())
	service := NewService(repo)
	var snapshot WorkflowSnapshot
	for _, item := range repo.snapshots {
		snapshot = item
	}
	request := Request{WorkflowSnapshotID: "missing-snapshot", WorkflowCommitHash: snapshot.CommitHash}
	_, err := service.workflowForRequest(ctx, request)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected missing pinned snapshot error, got %v", err)
	}
}

func TestCreateWorkflowRequestSelectsWorkflowByID(t *testing.T) {
	ctx := context.Background()
	repo := newBenchmarkRepo(t, multiWorkflowDefinition("FlowA", "a-work"))
	service := NewService(repo)
	flowB, err := service.publishWorkflowForTest(ctx, multiWorkflowDefinition("FlowB", "b-work"), "flow-b-v1", SourceMetadataForContent([]byte("flow-b-v1")))
	if err != nil {
		t.Fatal(err)
	}

	requestA, err := service.CreateWorkflowRequest(ctx, "FlowA", map[string]any{}, "create-a")
	if err != nil {
		t.Fatal(err)
	}
	requestB, err := service.CreateWorkflowRequestWithBusinessKey(ctx, "FlowB", map[string]any{}, "business-b", "create-b")
	if err != nil {
		t.Fatal(err)
	}

	if requestA.WorkflowID != "FlowA" || requestA.WorkflowName != "FlowA" {
		t.Fatalf("request A used the wrong workflow: %+v", requestA)
	}
	if requestB.WorkflowID != "FlowB" || requestB.WorkflowName != "FlowB" || requestB.WorkflowSnapshotID != flowB.SnapshotID || requestB.BusinessKey != "business-b" {
		t.Fatalf("request B used the wrong workflow: %+v", requestB)
	}

	summary, err := service.RuntimeSummary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(summary.ServiceTopics, []string{"a-work", "b-work"}) || len(summary.WorkflowDefinition.Blocks) != 0 {
		t.Fatalf("multi-workflow summary must aggregate topics without choosing one definition: %+v", summary)
	}
}

func TestRedeployKeepsRequestsPinnedAndOtherWorkflowsIsolated(t *testing.T) {
	ctx := context.Background()
	repo := newBenchmarkRepo(t, multiWorkflowDefinition("FlowA", "a-v1"))
	service := NewService(repo)
	flowB, err := service.publishWorkflowForTest(ctx, multiWorkflowDefinition("FlowB", "b-v1"), "flow-b-v1", SourceMetadataForContent([]byte("flow-b-v1")))
	if err != nil {
		t.Fatal(err)
	}
	oldA, err := service.CreateWorkflowRequest(ctx, "FlowA", map[string]any{}, "old-a")
	if err != nil {
		t.Fatal(err)
	}
	requestB, err := service.CreateWorkflowRequest(ctx, "FlowB", map[string]any{}, "b")
	if err != nil {
		t.Fatal(err)
	}

	flowA2, err := service.publishWorkflowForTest(ctx, multiWorkflowDefinition("FlowA", "a-v2"), "flow-a-v2", SourceMetadataForContent([]byte("flow-a-v2")))
	if err != nil {
		t.Fatal(err)
	}
	newA, err := service.CreateWorkflowRequest(ctx, "FlowA", map[string]any{}, "new-a")
	if err != nil {
		t.Fatal(err)
	}

	for _, requestID := range []string{oldA.RequestID, requestB.RequestID, newA.RequestID} {
		if err := service.AdvanceRequest(ctx, requestID); err != nil {
			t.Fatal(err)
		}
	}

	assertPinnedRequest(t, service, oldA.RequestID, oldA.WorkflowSnapshotID, "a-v1")
	assertPinnedRequest(t, service, requestB.RequestID, flowB.SnapshotID, "b-v1")
	assertPinnedRequest(t, service, newA.RequestID, flowA2.SnapshotID, "a-v2")
	activeB, err := service.Workflow(ctx, "FlowB")
	if err != nil {
		t.Fatal(err)
	}
	if activeB.SnapshotID != flowB.SnapshotID {
		t.Fatalf("redeploying FlowA changed FlowB: got %q want %q", activeB.SnapshotID, flowB.SnapshotID)
	}
}

func TestSchedulerAdvancesPinnedRequestWithoutActiveRegistry(t *testing.T) {
	ctx := context.Background()
	definition := multiWorkflowDefinition("PinnedFlow", "pinned-work")
	repo := newRuntimeTestRepo(t, &definition)
	service := NewService(repo)
	request, err := service.CreateWorkflowRequest(ctx, definition.Name, map[string]any{}, "create")
	if err != nil {
		t.Fatal(err)
	}
	repo.activeErr = errString("active workflow registry unavailable")

	advanced, err := service.AdvanceAllWithCount(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if advanced != 1 {
		t.Fatalf("expected one claimed execution, got %d", advanced)
	}
	assertPinnedRequest(t, service, request.RequestID, request.WorkflowSnapshotID, "pinned-work")
}

func multiWorkflowDefinition(name, workBlock string) WorkflowDefinition {
	return WorkflowDefinition{
		Name:  name,
		Entry: EntrySpec{Schema: map[string]any{workflow.SchemaKeyType: string(workflow.SchemaTypeObject)}},
		Blocks: []BlockSpec{
			{ID: "start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{edge("start", workBlock)}},
			{ID: workBlock, Kind: BlockKindService, Topic: workBlock, Outgoing: []FlowEdgeSpec{edge(workBlock, "done")}},
			{ID: "done", Kind: BlockKindFinish},
		},
	}
}

func assertPinnedRequest(t *testing.T, service *Service, requestID, snapshotID, blockID string) {
	t.Helper()
	request, err := service.GetRequest(context.Background(), requestID)
	if err != nil {
		t.Fatal(err)
	}
	if request.WorkflowSnapshotID != snapshotID || len(request.ActiveExecutions) != 1 || request.ActiveExecutions[0].BlockID != blockID {
		t.Fatalf("request did not use its pinned snapshot: %+v", request)
	}
}
