package app

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

func TestPostgresMigrationPreservesLeasedJobAndPinnedExecution(t *testing.T) {
	rt, _, _ := newPostgresRuntime(t)
	definition := orqgraph.WorkflowDefinition{SchemaVersion: orqgraph.SchemaVersion, Semantics: orqgraph.SemanticsBPMN, Name: "LiveMigration", Blocks: []orqgraph.BlockSpec{
		{ID: "start", Title: "Start", Kind: orqgraph.BlockKindStart, Outgoing: []orqgraph.FlowEdgeSpec{{ID: "a", From: "start", To: "work"}}},
		{ID: "work", Title: "Perform work", Kind: orqgraph.BlockKindService, Topic: "migration-work", Outgoing: []orqgraph.FlowEdgeSpec{{ID: "b", From: "work", To: "done"}}},
		{ID: "done", Title: "Done", Kind: orqgraph.BlockKindEnd, EndStatus: "token"},
	}}
	deploy := func() workflow.WorkflowDeployment {
		source, err := orqgraph.Canonical(definition)
		if err != nil {
			t.Fatal(err)
		}
		return deployTestSource(t, rt, workflow.DeploymentSource{Type: "local", Path: "migration.orq.json", Content: string(source)})
	}
	first := deploy()
	created := createTestRequest(t, rt, definition.Name, map[string]any{"amount": 125})
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	leased := activateTestJob(t, rt, "migration-work")
	before := getTestRequest(t, rt, created.RequestID)
	definition.Blocks[1].Title = "Perform reviewed work"
	second := deploy()
	if first.Snapshot.SnapshotID == second.Snapshot.SnapshotID {
		t.Fatal("presentation change reused immutable snapshot")
	}
	current := getTestRequest(t, rt, created.RequestID)
	if current.WorkflowSnapshotID != first.Snapshot.SnapshotID {
		t.Fatal("deployment changed a running request's pinned snapshot")
	}
	payload := map[string]any{"targetSnapshotId": second.Snapshot.SnapshotID, "expectedRevision": current.Revision, "mapping": map[string]string{}}
	endpoint := "/api/v1/operator/requests/" + created.RequestID + "/migration"
	preview := apiCall(t, rt, http.MethodPost, endpoint+"/preview", payload)
	assertStatus(t, preview, http.StatusOK)
	var result struct {
		CanMigrate bool `json:"canMigrate"`
	}
	if err := json.Unmarshal(preview.Body.Bytes(), &result); err != nil || !result.CanMigrate {
		t.Fatalf("valid migration refused: %s %v", preview.Body.String(), err)
	}
	applied := apiCall(t, rt, http.MethodPost, endpoint, payload)
	assertStatus(t, applied, http.StatusOK)
	stale := apiCall(t, rt, http.MethodPost, endpoint, payload)
	assertStatus(t, stale, http.StatusConflict)
	migrated := getTestRequest(t, rt, created.RequestID)
	if migrated.WorkflowSnapshotID != second.Snapshot.SnapshotID || migrated.ActiveExecutions[0].ExecutionID != before.ActiveExecutions[0].ExecutionID || migrated.ActiveExecutions[0].ActivationSequence != before.ActiveExecutions[0].ActivationSequence {
		t.Fatalf("migration changed live execution identity: %+v", migrated)
	}
	// The outstanding worker's lease remains usable; migration is not a restart.
	completeTestJobExpectOK(t, rt, leased, map[string]any{"done": true})
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	completed := getTestRequest(t, rt, created.RequestID)
	if completed.Status != workflow.RequestStatusCompleted || completed.Context["done"] != true {
		t.Fatalf("migrated worker did not finish: %+v", completed)
	}
	events := apiCall(t, rt, http.MethodGet, "/api/v1/operator/requests/"+created.RequestID+"/events?page=1&pageSize=100", nil)
	assertStatus(t, events, http.StatusOK)
	var page workflow.RequestEventPage
	if err := json.Unmarshal(events.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, event := range page.Items {
		if event.Type == string(workflow.EventTypeMigrationApplied) {
			found = true
			if event.Payload["fromSnapshotId"] != first.Snapshot.SnapshotID || event.Payload["toSnapshotId"] != second.Snapshot.SnapshotID {
				t.Fatalf("incomplete migration audit: %+v", event)
			}
		}
	}
	if !found {
		t.Fatal("migration missing from durable event history")
	}
}
