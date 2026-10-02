package database

import (
	"strings"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/database/dbgen"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestCoveragePersistedRequestDecodeFailures(t *testing.T) {
	row := dbgen.Request{RequestID: "request", WorkflowName: "Approval", WorkflowSnapshotID: "snapshot", BusinessKey: "order", IdempotencyKey: "create-once", Context: []byte(`{"approved":true}`), Blocks: []byte(`{}`), Executions: []byte(`[]`), Incident: []byte(`null`), Metadata: []byte(`{}`)}
	request, err := decodeRequest(row)
	if err != nil || request.WorkflowID != "Approval" || request.BusinessKey != "order" || request.IdempotencyKey != "create-once" || request.Context["approved"] != true {
		t.Fatalf("request identity/context decode: %+v %v", request, err)
	}
	for _, field := range []string{"context", "blocks", "executions", "incident", "metadata"} {
		t.Run(field, func(t *testing.T) {
			broken := row
			switch field {
			case "context":
				broken.Context = []byte(`[]`)
			case "blocks":
				broken.Blocks = []byte(`[]`)
			case "executions":
				broken.Executions = []byte(`{}`)
			case "incident":
				broken.Incident = []byte(`[]`)
			case "metadata":
				broken.Metadata = []byte(`[]`)
			}
			if _, err := decodeRequests([]dbgen.Request{row, broken}); err == nil || !strings.Contains(err.Error(), "decode request "+field) {
				t.Fatalf("corruption in %s must reject the whole page: %v", field, err)
			}
		})
	}
}

func TestCoveragePersistedEventAndSnapshotDecodeFailures(t *testing.T) {
	now := time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)
	events, err := decodeEvents([]dbgen.RequestEvent{{EventID: "event", RequestID: "request", ExecutionID: pgtype.Text{String: "execution", Valid: true}, CorrelationID: pgtype.Text{String: "correlation", Valid: true}, Payload: []byte(`{"edgeId":"chosen"}`), OccurredAt: pgtype.Timestamp{Time: now, Valid: true}}})
	if err != nil || len(events) != 1 || events[0].ExecutionID != "execution" || events[0].Correlation != "correlation" || events[0].Payload["edgeId"] != "chosen" {
		t.Fatalf("event metadata lost: %+v %v", events, err)
	}
	if _, err := decodeEvents([]dbgen.RequestEvent{{Payload: []byte(`[]`)}}); err == nil || !strings.Contains(err.Error(), "event payload") {
		t.Fatalf("event corruption accepted: %v", err)
	}
	row := dbgen.WorkflowSnapshot{SnapshotID: "snapshot", SourceGraph: []byte(`[]`), Definition: []byte(`{"name":"Approval","blocks":[]}`), Validation: []byte(`[]`)}
	for _, field := range []string{"source graph", "definition", "validation issues"} {
		t.Run(field, func(t *testing.T) {
			broken := row
			switch field {
			case "source graph":
				broken.SourceGraph = []byte(`{}`)
			case "definition":
				broken.Definition = []byte(`[]`)
			case "validation issues":
				broken.Validation = []byte(`{}`)
			}
			if _, err := decodeSnapshot(broken); err == nil || !strings.Contains(err.Error(), field) {
				t.Fatalf("snapshot corruption %s accepted: %v", field, err)
			}
		})
	}
}

func TestCoverageInboxDecodeConsumptionAndCorruption(t *testing.T) {
	now := time.Now().UTC()
	message, err := decodeInboxMessage(dbgen.MessageInbox{MessageID: "message", WorkflowID: "Approval", Payload: []byte(`{"decision":"approve"}`), ConsumedAt: pgtype.Timestamptz{Time: now, Valid: true}, ConsumedRequestID: "request", ConsumedExecutionID: "execution"})
	if err != nil || message.ConsumedAt == nil || !message.ConsumedAt.Equal(now) || message.ConsumedExecutionID != "execution" || message.Payload["decision"] != "approve" {
		t.Fatalf("consumption state lost: %+v %v", message, err)
	}
	if _, err := decodeInboxMessage(dbgen.MessageInbox{Payload: []byte(`[]`)}); err == nil {
		t.Fatal("corrupt inbox payload accepted")
	}
}

func TestCoverageDeploymentSourceFallbacks(t *testing.T) {
	for _, tt := range []struct {
		name           string
		source         workflow.DeploymentSource
		path, expected string
	}{
		{"local", workflow.DeploymentSource{Type: "local", Path: "workflow.orq"}, "fallback.orq", "local:workflow.orq"},
		{"git", workflow.DeploymentSource{Type: "git", Remote: "https://example.test/repo.git", CommitHash: "abcdef", Path: "flow.orq"}, "", "git+https://example.test/repo.git@abcdef:flow.orq"},
		{"git incomplete", workflow.DeploymentSource{Type: "git"}, "fallback.orq", "fallback.orq"},
		{"unknown", workflow.DeploymentSource{Type: "other", Path: "source.orq"}, "", "source.orq"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := deploymentSourceRef(tt.source, tt.path); got != tt.expected {
				t.Fatalf("source reference=%q want %q", got, tt.expected)
			}
		})
	}
	for _, tt := range []struct {
		name          string
		row           dbgen.WorkflowDeployment
		commit, short string
	}{
		{"snapshot priority", dbgen.WorkflowDeployment{SnapshotCommitHash: "snapshot-commit", CommitHash: "deploy-commit", Source: []byte(`{"commitHash":"source-commit","shortCommitHash":"human-short"}`)}, "snapshot-commit", "human-short"},
		{"deployment fallback", dbgen.WorkflowDeployment{CommitHash: "deploy-commit", Source: []byte(`{}`)}, "deploy-commit", "deploy-c"},
		{"source fallback", dbgen.WorkflowDeployment{Source: []byte(`{"commitHash":"source-commit"}`)}, "source-commit", "source-c"},
		{"empty", dbgen.WorkflowDeployment{}, "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decodeDeploymentSummary(tt.row)
			if err != nil || got.CommitHash != tt.commit || got.ShortCommitHash != tt.short {
				t.Fatalf("deployment=%+v err=%v", got, err)
			}
		})
	}
	if _, err := decodeDeploymentSummary(dbgen.WorkflowDeployment{Source: []byte(`[]`)}); err == nil {
		t.Fatal("corrupt deployment source accepted")
	}
}

func TestCoverageExecutionQueueStateAndTimestampFallbacks(t *testing.T) {
	now := time.Now().UTC()
	later := now.Add(time.Minute)
	for _, tt := range []struct {
		state    workflow.ExecutionStatus
		wake     *time.Time
		expected workflow.WorkflowExecutionStatus
	}{
		{workflow.ExecutionStatusWaiting, nil, workflow.WorkflowExecutionStatusWaiting},
		{workflow.ExecutionStatusWaiting, &later, workflow.WorkflowExecutionStatusReady},
		{workflow.ExecutionStatusCompleted, nil, workflow.WorkflowExecutionStatusCompleted},
		{workflow.ExecutionStatusKilled, nil, workflow.WorkflowExecutionStatusCompleted},
		{workflow.ExecutionStatusCancelled, nil, workflow.WorkflowExecutionStatusCancelled},
		{workflow.ExecutionStatusIncident, nil, workflow.WorkflowExecutionStatusIncident},
		{workflow.ExecutionStatusActive, nil, workflow.WorkflowExecutionStatusReady},
	} {
		t.Run(string(tt.state), func(t *testing.T) {
			got := workflowExecutionFromRequest(workflow.Request{RequestID: "request", WorkflowSnapshotID: "snapshot"}, workflow.ExecutionState{ExecutionID: "execution", BlockID: "review", Status: tt.state, WakeUpAt: tt.wake}, now)
			if got.Status != tt.expected || !got.CreatedAt.Equal(now) || !got.UpdatedAt.Equal(now) || got.IdempotencyKey != "request:execution:review" {
				t.Fatalf("execution=%+v", got)
			}
			if tt.wake != nil && !got.RunAt.Equal(later) {
				t.Fatalf("timer lost runAt: %+v", got)
			}
		})
	}
	for _, tt := range []struct {
		status   workflow.RequestStatus
		expected workflow.WorkflowExecutionStatus
	}{
		{workflow.RequestStatusCompleted, workflow.WorkflowExecutionStatusCompleted}, {workflow.RequestStatusFailed, workflow.WorkflowExecutionStatusIncident}, {workflow.RequestStatusCancelled, workflow.WorkflowExecutionStatusCancelled},
	} {
		if got, ok := terminalWorkflowExecutionStatus(tt.status); !ok || got != tt.expected {
			t.Fatalf("terminal %s mapped to %s/%v", tt.status, got, ok)
		}
	}
	if got := timePtrTimestamptz(&now); !got.Valid || !got.Time.Equal(now) {
		t.Fatalf("timestamp=%+v", got)
	}
	if got := string(encode(make(chan int))); got != "{}" {
		t.Fatalf("unencodable payload fallback=%q", got)
	}
	if got := string(encodeNullable(make(chan int))); got != "null" {
		t.Fatalf("unencodable nullable fallback=%q", got)
	}
}
