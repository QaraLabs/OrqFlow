package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestPostgresNativeGraphDeploymentAPI(t *testing.T) {
	rt, _, _ := newPostgresRuntime(t)
	definition := orqgraph.WorkflowDefinition{SchemaVersion: orqgraph.SchemaVersion, Semantics: orqgraph.SemanticsBPMN, Name: "NativeAPIRoundTrip", Blocks: []orqgraph.BlockSpec{
		{ID: "start", Title: "Start", Kind: workflow.BlockKindStart, Outgoing: []workflow.FlowEdgeSpec{{ID: "start-done", From: "start", To: "done"}}},
		{ID: "done", Title: "Done", Kind: workflow.BlockKindEnd, EndStatus: "token"},
	}}
	data, err := orqgraph.Canonical(definition)
	if err != nil {
		t.Fatal(err)
	}
	deployTestSource(t, rt, workflow.DeploymentSource{Type: "local", Path: "native.orq.json", Content: string(data)})
	created := createTestRequest(t, rt, "NativeAPIRoundTrip", map[string]any{})
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	got := getTestRequest(t, rt, created.RequestID)
	if got.Status != workflow.RequestStatusCompleted {
		t.Fatalf("native graph request status = %s, want completed", got.Status)
	}
}

func TestPostgresBPMNRuntimeAPIEndToEnd(t *testing.T) {
	rt, _, schema := newPostgresRuntime(t)
	bpmnPath := filepath.Join(testProjectRoot(t), "examples", "migration", "order.bpmn")
	bpmn, err := os.ReadFile(bpmnPath)
	if err != nil {
		t.Fatal(err)
	}

	first := deployTestSource(t, rt, workflow.DeploymentSource{Type: "local", Path: "order.bpmn", Content: string(bpmn)})
	request := createTestRequest(t, rt, first.Snapshot.Definition.Name, map[string]any{"amount": 100})
	if request.WorkflowSnapshotID != first.Snapshot.SnapshotID {
		t.Fatalf("request snapshot %q, want %q", request.WorkflowSnapshotID, first.Snapshot.SnapshotID)
	}

	// Publish a changed graph after request creation. The existing request must
	// continue to use its original imported snapshot and service topic.
	updatedBPMN := strings.Replace(string(bpmn), `camunda:topic="validate-order"`, `camunda:topic="validate-order-v2"`, 1)
	if updatedBPMN == string(bpmn) {
		t.Fatal("failed to prepare second BPMN snapshot")
	}
	second := deployTestSource(t, rt, workflow.DeploymentSource{Type: "local", Path: "order.bpmn", Content: updatedBPMN})
	if second.Snapshot.SnapshotID == first.Snapshot.SnapshotID {
		t.Fatal("changed BPMN did not publish a new snapshot")
	}
	if got := getTestRequest(t, rt, request.RequestID); got.WorkflowSnapshotID != first.Snapshot.SnapshotID {
		t.Fatalf("redeploy repinned request to %q", got.WorkflowSnapshotID)
	}

	// The start event and external validation task are distinct durable engine
	// steps. Complete validation, then advance into the nested parallel branch.
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	validation := activateTestJob(t, rt, "validate-order")
	if _, status := completeTestJob(t, rt, validation, map[string]any{}); status != http.StatusOK {
		t.Fatalf("validation complete status = %d", status)
	}
	advanceEngine(t, rt) // validation result -> decision
	advanceEngine(t, rt) // decision -> subprocess
	advanceEngine(t, rt) // subprocess -> nested start
	advanceEngine(t, rt) // nested start -> fork
	advanceEngine(t, rt) // fork -> parallel service tasks
	advanceEngine(t, rt) // create external jobs for both branches
	jobs := activateTestJobs(t, rt, []string{"reserve-stock", "charge-payment"}, 2)
	if len(jobs) != 2 {
		t.Fatalf("got %d fork jobs, want reserve and charge", len(jobs))
	}
	seen := map[string]bool{}
	for _, job := range jobs {
		seen[job.Topic] = true
	}
	if !seen["reserve-stock"] || !seen["charge-payment"] {
		t.Fatalf("fork jobs = %v", seen)
	}
	for _, job := range jobs {
		if _, status := completeTestJob(t, rt, job, map[string]any{}); status != http.StatusOK {
			t.Fatalf("complete %s returned %d", job.Topic, status)
		}
	}

	// Reconstruct the complete app on the same schema while the BPMN receive
	// task and its boundary timer are durable waits.
	if err := rt.Store.Close(); err != nil {
		t.Fatal(err)
	}
	rt = buildTestRuntime(t, schemaURL(t, os.Getenv("ORQFLOW_TEST_DATABASE_URL"), schema))
	request = getTestRequest(t, rt, request.RequestID)
	if request.Status != workflow.RequestStatusActive {
		t.Fatalf("restarted request status = %s", request.Status)
	}
	if !hasFutureWait(request, "deadline") {
		t.Fatalf("boundary timer wait did not survive app reconstruction: %+v", request.ActiveExecutions)
	}
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	request = getTestRequest(t, rt, request.RequestID)
	if !hasWaitingBlock(request, "approval") {
		t.Fatalf("receive task wait did not survive restart: %+v", request.ActiveExecutions)
	}

	// A message correlated through the API wakes the persisted receive wait.
	response := apiCall(t, rt, http.MethodPost, "/api/v1/messages/dispatch-approved", map[string]any{"requestId": request.RequestID, "payload": map[string]any{"approved": true}})
	assertStatus(t, response, http.StatusOK)
	advanceEngine(t, rt) // receive result -> dispatch service task
	advanceEngine(t, rt) // reserve dispatch job
	dispatch := activateTestJob(t, rt, "dispatch-order")
	if _, status := completeTestJob(t, rt, dispatch, map[string]any{}); status != http.StatusOK {
		t.Fatalf("dispatch complete status = %d", status)
	}
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	request = getTestRequest(t, rt, request.RequestID)
	if request.Status != workflow.RequestStatusCompleted {
		t.Fatalf("BPMN happy path status = %s, active=%+v", request.Status, request.ActiveExecutions)
	}
}

func TestPostgresBPMNBoundaryCancelsLeasedJob(t *testing.T) {
	rt, schemaDB, _ := newPostgresRuntime(t)
	ctx := context.Background()
	bpmn, err := os.ReadFile(filepath.Join(testProjectRoot(t), "examples", "migration", "order.bpmn"))
	if err != nil {
		t.Fatal(err)
	}
	deployed := deployTestSource(t, rt, workflow.DeploymentSource{Type: "local", Path: "order.bpmn", Content: string(bpmn)})
	request := createTestRequest(t, rt, deployed.Snapshot.Definition.Name, map[string]any{"amount": 50})
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	validation := activateTestJob(t, rt, "validate-order")
	completeTestJobExpectOK(t, rt, validation, map[string]any{})
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	stale := activateTestJob(t, rt, "reserve-stock")
	if err := forceBoundaryDue(ctx, schemaDB, request.RequestID); err != nil {
		t.Fatal(err)
	}
	advanceEngine(t, rt)
	_ = getTestRequest(t, rt, request.RequestID)
	_, status := completeTestJob(t, rt, stale, map[string]any{"reserved": true})
	if status != http.StatusConflict {
		t.Fatalf("stale leased worker completion status = %d, want %d", status, http.StatusConflict)
	}
	if request = getTestRequest(t, rt, request.RequestID); request.Status != workflow.RequestStatusActive {
		t.Fatalf("boundary must route through notification task before terminal completion: %s", request.Status)
	}
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	notification := activateTestJob(t, rt, "notify-cancellation")
	completeTestJobExpectOK(t, rt, notification, map[string]any{})
	advanceEngine(t, rt)
	advanceEngine(t, rt)
	if request = getTestRequest(t, rt, request.RequestID); request.Status != workflow.RequestStatusCompleted {
		t.Fatalf("boundary path end status = %s, want completed", request.Status)
	}
}

func newPostgresRuntime(t *testing.T) (*Runtime, *sql.DB, string) {
	t.Helper()
	raw := os.Getenv("ORQFLOW_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("ORQFLOW_TEST_DATABASE_URL is not set")
	}
	admin, err := sql.Open("pgx", raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := admin.PingContext(ctx); err != nil {
		t.Fatalf("connect to ORQFLOW_TEST_DATABASE_URL: %v", err)
	}
	schema := "orqflow_bpmn_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.ExecContext(context.Background(), "DROP SCHEMA "+identifier+" CASCADE") })
	dsn := schemaURL(t, raw, schema)
	schemaDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = schemaDB.Close() })
	rt := buildTestRuntime(t, dsn)
	return rt, schemaDB, schema
}

func buildTestRuntime(t *testing.T, dsn string) *Runtime {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rt, err := Build(ctx, config.RuntimeConfig{DatabaseURL: dsn, ProjectRoot: testProjectRoot(t), Role: "api", WorkerID: "integration-test", WorkerBatchSize: 20, WorkerConcurrency: 1, WorkerLeaseTTL: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Store.Close() })
	return rt
}

func schemaURL(t *testing.T, raw, schema string) string {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

func testProjectRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func apiCall(t *testing.T, rt *Runtime, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var data bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&data).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &data)
	rec := httptest.NewRecorder()
	rt.HTTPServer.Handler.ServeHTTP(rec, req)
	return rec
}

func assertStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("HTTP status=%d want=%d body=%s", rec.Code, want, rec.Body.String())
	}
}

func deployTestSource(t *testing.T, rt *Runtime, source workflow.DeploymentSource) workflow.WorkflowDeployment {
	t.Helper()
	rec := apiCall(t, rt, http.MethodPost, "/api/v1/deployments", workflow.CreateDeploymentInput{Source: source, Actor: "integration-test", Activate: true})
	assertStatus(t, rec, http.StatusCreated)
	var deployed workflow.WorkflowDeployment
	if err := json.Unmarshal(rec.Body.Bytes(), &deployed); err != nil {
		t.Fatal(err)
	}
	return deployed
}

func createTestRequest(t *testing.T, rt *Runtime, id string, payload map[string]any) workflow.Request {
	t.Helper()
	rec := apiCall(t, rt, http.MethodPost, "/api/v1/workflows/"+url.PathEscape(id)+"/requests", payload)
	assertStatus(t, rec, http.StatusCreated)
	var request workflow.Request
	if err := json.Unmarshal(rec.Body.Bytes(), &request); err != nil {
		t.Fatal(err)
	}
	return request
}

func getTestRequest(t *testing.T, rt *Runtime, id string) workflow.Request {
	t.Helper()
	rec := apiCall(t, rt, http.MethodGet, "/api/v1/requests/"+url.PathEscape(id), nil)
	assertStatus(t, rec, http.StatusOK)
	var request workflow.Request
	if err := json.Unmarshal(rec.Body.Bytes(), &request); err != nil {
		t.Fatal(err)
	}
	return request
}

func advanceEngine(t *testing.T, rt *Runtime) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	count, err := rt.Service.AdvanceAllWithCount(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return count
}

func activateTestJobs(t *testing.T, rt *Runtime, topics []string, maxJobs int) []workflow.ServiceCallResult {
	t.Helper()
	rec := apiCall(t, rt, http.MethodPost, "/api/v1/jobs/activate", map[string]any{"workerId": "integration-worker", "topics": topics, "maxJobs": maxJobs, "leaseDurationMs": 30000, "requestTimeoutMs": 1})
	assertStatus(t, rec, http.StatusOK)
	var jobs []workflow.ServiceCallResult
	if err := json.Unmarshal(rec.Body.Bytes(), &jobs); err != nil {
		t.Fatal(err)
	}
	return jobs
}

func activateTestJob(t *testing.T, rt *Runtime, topic string) workflow.ServiceCallResult {
	t.Helper()
	jobs := activateTestJobs(t, rt, []string{topic}, 1)
	if len(jobs) != 1 {
		t.Fatalf("topic %s returned %d jobs, want 1", topic, len(jobs))
	}
	return jobs[0]
}

func completeTestJob(t *testing.T, rt *Runtime, job workflow.ServiceCallResult, output map[string]any) (*httptest.ResponseRecorder, int) {
	t.Helper()
	rec := apiCall(t, rt, http.MethodPost, "/api/v1/jobs/"+url.PathEscape(job.IdempotencyKey)+"/complete", map[string]any{"leaseToken": job.LeaseToken, "output": output})
	return rec, rec.Code
}

func completeTestJobExpectOK(t *testing.T, rt *Runtime, job workflow.ServiceCallResult, output map[string]any) {
	t.Helper()
	rec, status := completeTestJob(t, rt, job, output)
	if status != http.StatusOK {
		t.Fatalf("complete %s: status=%d body=%s", job.Topic, status, rec.Body.String())
	}
}

func hasFutureWait(request workflow.Request, blockID string) bool {
	for _, execution := range request.ActiveExecutions {
		if execution.BlockID == blockID && execution.Status == workflow.ExecutionStatusWaiting && execution.WakeUpAt != nil && execution.WakeUpAt.After(time.Now()) {
			return true
		}
	}
	return false
}

func hasWaitingBlock(request workflow.Request, blockID string) bool {
	for _, execution := range request.ActiveExecutions {
		if execution.BlockID == blockID && execution.Status == workflow.ExecutionStatusWaiting {
			return true
		}
	}
	return false
}

func forceBoundaryDue(ctx context.Context, db *sql.DB, requestID string) error {
	past := time.Now().UTC().Add(-time.Second).Format(time.RFC3339Nano)
	result, err := db.ExecContext(ctx, `UPDATE requests AS r SET executions = (
  SELECT COALESCE(jsonb_agg(CASE WHEN e->>'scopeInterruptId' = $2 THEN jsonb_set(e, '{wakeUpAt}', to_jsonb($3::text), true) ELSE e END), '[]'::jsonb)
  FROM jsonb_array_elements(r.executions) AS e
) WHERE r.request_id = $1`, requestID, "deadline", past)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil {
		return err
	} else if count != 1 {
		return fmt.Errorf("request %s not updated", requestID)
	}
	result, err = db.ExecContext(ctx, `UPDATE workflow_executions SET run_at = $3 WHERE request_id = $1 AND block_id = $2 AND status = $4`, requestID, "deadline", time.Now().UTC().Add(-time.Second), string(workflow.WorkflowExecutionStatusReady))
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil {
		return err
	} else if count == 0 {
		return fmt.Errorf("no ready deadline execution for request %s", requestID)
	}
	return nil
}
