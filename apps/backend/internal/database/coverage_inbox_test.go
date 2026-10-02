//go:build e2e

package database

import (
	"errors"
	"testing"
	"time"

	appruntime "github.com/QaraLabs/OrqFlow/apps/backend/internal/runtime"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestCoverageInboxWritePhasesAreAtomic(t *testing.T) {
	for _, phase := range []string{"expiration cleanup", "insert", "wake"} {
		t.Run(phase, func(t *testing.T) {
			s, ctx := coverageStore(t)
			now := time.Now().UTC()
			r := coverageWaitingRequest("request", now)
			if err := s.CreateRequest(ctx, r, nil); err != nil {
				t.Fatal(err)
			}
			coverageExec(t, s, ctx, `INSERT INTO message_inbox (workflow_id,message_id,request_id,topic,payload,received_at,expires_at) VALUES ('Approval','expired','request','decision','{}',$1,$2)`, now.Add(-time.Hour), now.Add(-time.Minute))
			switch phase {
			case "expiration cleanup":
				coverageRejectWrites(t, s, ctx, "message_inbox", "DELETE", "")
			case "insert":
				coverageRejectWrites(t, s, ctx, "message_inbox", "INSERT", "")
			case "wake":
				coverageRejectWrites(t, s, ctx, "workflow_executions", "UPDATE", "")
			}
			message := appruntime.InboxMessage{WorkflowID: "Approval", MessageID: "new", RequestID: "request", Topic: "decision", Payload: map[string]any{"approved": true}, ReceivedAt: now, ExpiresAt: now.Add(time.Hour)}
			if _, _, err := s.StoreInboxMessage(ctx, message); err == nil {
				t.Fatal("failed message transaction acknowledged")
			}
			if _, err := s.InboxMessage(ctx, "new"); !errors.Is(err, workflow.ErrNotFound) {
				t.Fatalf("failed inbox insert leaked: %v", err)
			}
			if _, err := s.InboxMessage(ctx, "expired"); err != nil {
				t.Fatalf("failed transaction deleted expired message: %v", err)
			}
			var status string
			if err := s.pool.QueryRow(ctx, `SELECT status FROM workflow_executions WHERE execution_id='execution'`).Scan(&status); err != nil || status != string(workflow.WorkflowExecutionStatusWaiting) {
				t.Fatalf("failed message woke queue: %s %v", status, err)
			}
		})
	}
}

func TestCoverageInboxRejectsCorruptPendingAndDuplicatePayloads(t *testing.T) {
	s, ctx := coverageStore(t)
	now := time.Now().UTC()
	message := appruntime.InboxMessage{WorkflowID: "Approval", MessageID: "message", RequestID: "request", Topic: "decision", Payload: map[string]any{}, ReceivedAt: now, ExpiresAt: now.Add(time.Hour)}
	if _, inserted, err := s.StoreInboxMessage(ctx, message); err != nil || !inserted {
		t.Fatalf("initial insertion: %v %v", inserted, err)
	}
	coverageExec(t, s, ctx, `UPDATE message_inbox SET payload='[]'::jsonb WHERE message_id='message'`)
	if _, err := s.PendingInboxMessage(ctx, "Approval", "request", "", "decision", now); err == nil {
		t.Fatal("corrupt pending message accepted")
	}
	if _, err := s.InboxMessage(ctx, "message"); err == nil {
		t.Fatal("corrupt inbox message accepted")
	}
	if _, inserted, err := s.StoreInboxMessage(ctx, message); err == nil || inserted {
		t.Fatalf("corrupt duplicate acknowledged: %v %v", inserted, err)
	}
}
