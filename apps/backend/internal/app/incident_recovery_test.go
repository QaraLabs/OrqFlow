package app

import (
	"net/http"
	"net/url"
	"os"
	"testing"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestPostgresIncidentRecoverySurvivesReconstructionAndFencesOldWorker(t *testing.T) {
	rt, _, schema := newPostgresRuntime(t)
	source := `{"schemaVersion":"orqflow/v1","semantics":"bpmn","name":"Recovery","entry":{},"blocks":[{"id":"start","kind":"start","title":"Start","input":{},"outgoing":[{"id":"a","from":"start","to":"charge"}]},{"id":"charge","kind":"service","title":"Charge","topic":"recovery-charge","input":{},"outgoing":[{"id":"b","from":"charge","to":"end"}]},{"id":"end","kind":"end","title":"End","input":{},"endStatus":"token"}]}`
	deployment := deployTestSource(t, rt, workflow.DeploymentSource{Type: "local", Path: "recovery.orq.json", Content: source})
	created := createTestRequest(t, rt, "Recovery", map[string]any{"amount": 100})
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	original := activateTestJob(t, rt, "recovery-charge")
	failure := apiCall(t, rt, http.MethodPost, "/api/v1/jobs/"+url.PathEscape(original.IdempotencyKey)+"/fail", map[string]any{"leaseToken": original.LeaseToken, "error": "temporary provider outage"})
	assertStatus(t, failure, http.StatusOK)
	advanceEngine(t, rt)
	incident := getTestRequest(t, rt, created.RequestID)
	if incident.Status != workflow.RequestStatusIncidentRestartable || incident.Incident == nil {
		t.Fatalf("expected durable incident: %+v", incident)
	}
	executionID := incident.Incident.ExecutionID
	if err := rt.Store.Close(); err != nil {
		t.Fatal(err)
	}
	rt = buildTestRuntime(t, schemaURL(t, os.Getenv("ORQFLOW_TEST_DATABASE_URL"), schema))
	restored := getTestRequest(t, rt, created.RequestID)
	if restored.Incident == nil || restored.Incident.ExecutionID != executionID || restored.WorkflowSnapshotID != deployment.Snapshot.SnapshotID {
		t.Fatalf("incident identity lost: %+v", restored)
	}
	actionURL := "/api/v1/operator/requests/" + created.RequestID + "/actions"
	stale := apiCall(t, rt, http.MethodPost, actionURL, map[string]any{"action": "restart", "executionId": executionID, "expectedRevision": restored.Revision - 1})
	assertStatus(t, stale, http.StatusConflict)
	restart := apiCall(t, rt, http.MethodPost, actionURL, map[string]any{"action": "restart", "executionId": executionID, "expectedRevision": restored.Revision})
	assertStatus(t, restart, http.StatusOK)
	// Reconstruct before the next engine tick: the reset and request transition
	// must commit together, so a crash cannot leave the job permanently failed.
	if err := rt.Store.Close(); err != nil {
		t.Fatal(err)
	}
	rt = buildTestRuntime(t, schemaURL(t, os.Getenv("ORQFLOW_TEST_DATABASE_URL"), schema))
	advanceEngine(t, rt)
	retried := activateTestJob(t, rt, "recovery-charge")
	if retried.ExecutionID != original.ExecutionID || retried.IdempotencyKey != original.IdempotencyKey || retried.LeaseToken == original.LeaseToken || retried.Attempt != 1 {
		t.Fatalf("recovery identity/fencing invalid: old=%+v new=%+v", original, retried)
	}
	_, status := completeTestJob(t, rt, original, map[string]any{"charged": false})
	if status != http.StatusConflict {
		t.Fatalf("stale worker accepted: %d", status)
	}
	completeTestJobExpectOK(t, rt, retried, map[string]any{"charged": true})
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	finished := getTestRequest(t, rt, created.RequestID)
	if finished.Status != workflow.RequestStatusCompleted || finished.Incident != nil || finished.Context["charged"] != true {
		t.Fatalf("recovery did not complete: %+v", finished)
	}
	events := apiCall(t, rt, http.MethodGet, "/api/v1/operator/requests/"+created.RequestID+"/events?page=1&pageSize=100", nil)
	assertStatus(t, events, http.StatusOK)
}
