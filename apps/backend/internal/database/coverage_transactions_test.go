//go:build e2e

package database

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	appruntime "github.com/QaraLabs/OrqFlow/apps/backend/internal/runtime"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func coverageRejectWrites(t *testing.T, s *Store, ctx context.Context, table, operation, condition string) {
	t.Helper()
	coverageExec(t, s, ctx, `CREATE FUNCTION reject_coverage_write() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected persistence failure'; END $$`)
	when := ""
	if condition != "" {
		when = " WHEN (" + condition + ")"
	}
	coverageExec(t, s, ctx, fmt.Sprintf("CREATE TRIGGER reject_coverage_write BEFORE %s ON %s FOR EACH ROW%s EXECUTE FUNCTION reject_coverage_write()", operation, table, when))
}

func coverageWaitingRequest(id string, now time.Time) workflow.Request {
	r := coverageRequest(id, now)
	r.ActiveExecutions = []workflow.ExecutionState{{ExecutionID: "execution", BlockID: "review", Status: workflow.ExecutionStatusWaiting, WaitingTopic: "decision", StartedAt: now, UpdatedAt: now}}
	return r
}

func coverageJob(r workflow.Request, now time.Time) workflow.ServiceCallResult {
	return workflow.ServiceCallResult{IdempotencyKey: "job", RequestID: r.RequestID, ExecutionID: "execution", BlockID: "review", Topic: "decision", Status: workflow.ServiceCallStatusAvailable, Input: map[string]any{}, CreatedAt: now, UpdatedAt: now}
}

func TestCoverageCreateRequestRollsBackEveryStagedWrite(t *testing.T) {
	for _, phase := range []string{"request", "execution", "wake", "event"} {
		t.Run(phase, func(t *testing.T) {
			s, ctx := coverageStore(t)
			now := time.Now().UTC()
			r := coverageWaitingRequest("request", now)
			switch phase {
			case "request":
				coverageRejectWrites(t, s, ctx, "requests", "INSERT", "")
			case "execution":
				coverageRejectWrites(t, s, ctx, "workflow_executions", "INSERT", "")
			case "wake":
				coverageExec(t, s, ctx, `INSERT INTO message_inbox (workflow_id,message_id,request_id,topic,payload,received_at,expires_at) VALUES ($1,$2,$3,$4,'{}',$5,$6)`, "Approval", "message", "request", "decision", now, now.Add(time.Hour))
				coverageRejectWrites(t, s, ctx, "workflow_executions", "UPDATE", "NEW.status = 'ready'")
			case "event":
				coverageRejectWrites(t, s, ctx, "request_events", "INSERT", "")
			}
			err := s.CreateRequest(ctx, r, []workflow.RequestEvent{{EventID: "event", RequestID: r.RequestID, OccurredAt: now}})
			if err == nil {
				t.Fatal("injected write failure acknowledged")
			}
			if _, err := s.GetRequest(ctx, r.RequestID); !errors.Is(err, workflow.ErrNotFound) {
				t.Fatalf("partial request committed after %s failure: %v", phase, err)
			}
			var count int
			if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM workflow_executions`).Scan(&count); err != nil || count != 0 {
				t.Fatalf("partial queue committed after %s failure: %d %v", phase, count, err)
			}
		})
	}
}

func TestCoverageRequestUpdateRollsBackQueueAndJobFailures(t *testing.T) {
	for _, phase := range []string{"request", "execution", "wake", "missing execution", "terminal execution", "terminal job", "cancelled execution job", "event"} {
		t.Run(phase, func(t *testing.T) {
			s, ctx := coverageStore(t)
			now := time.Now().UTC()
			r := coverageWaitingRequest("request", now)
			if err := s.CreateRequest(ctx, r, nil); err != nil {
				t.Fatal(err)
			}
			if _, _, err := s.ReserveServiceCall(ctx, coverageJob(r, now)); err != nil {
				t.Fatal(err)
			}
			r.Revision = 2
			r.Context["changed"] = true
			r.UpdatedAt = now.Add(time.Second)
			switch phase {
			case "request":
				coverageRejectWrites(t, s, ctx, "requests", "UPDATE", "")
			case "execution":
				coverageRejectWrites(t, s, ctx, "workflow_executions", "INSERT OR UPDATE", "")
			case "wake":
				coverageExec(t, s, ctx, `INSERT INTO message_inbox (workflow_id,message_id,request_id,topic,payload,received_at,expires_at) VALUES ($1,$2,$3,$4,'{}',$5,$6)`, "Approval", "message", "request", "decision", now, now.Add(time.Hour))
				coverageRejectWrites(t, s, ctx, "workflow_executions", "UPDATE", "NEW.status = 'ready'")
			case "missing execution":
				r.ActiveExecutions = nil
				coverageRejectWrites(t, s, ctx, "workflow_executions", "UPDATE", "NEW.status = 'cancelled'")
			case "terminal execution":
				r.Status = workflow.RequestStatusCompleted
				coverageRejectWrites(t, s, ctx, "workflow_executions", "UPDATE", "NEW.status = 'completed'")
			case "terminal job":
				r.Status = workflow.RequestStatusCompleted
				coverageRejectWrites(t, s, ctx, "service_call_results", "UPDATE", "NEW.status = 'cancelled'")
			case "cancelled execution job":
				r.ActiveExecutions = nil
				coverageRejectWrites(t, s, ctx, "service_call_results", "UPDATE", "NEW.status = 'cancelled'")
			case "event":
				coverageRejectWrites(t, s, ctx, "request_events", "INSERT", "")
			}
			if err := s.UpdateRequest(ctx, r, []workflow.RequestEvent{{EventID: "event", RequestID: r.RequestID, OccurredAt: now}}, 1); err == nil {
				t.Fatal("partial update acknowledged")
			}
			saved, err := s.GetRequest(ctx, r.RequestID)
			if err != nil || saved.Revision != 1 || saved.Context["changed"] != nil {
				t.Fatalf("revision/context leaked after %s failure: %+v %v", phase, saved, err)
			}
			var status string
			if err := s.pool.QueryRow(ctx, `SELECT status FROM workflow_executions WHERE execution_id='execution'`).Scan(&status); err != nil || status != string(workflow.WorkflowExecutionStatusWaiting) {
				t.Fatalf("queue leaked after %s failure: %s %v", phase, status, err)
			}
			job, err := s.ServiceCall(ctx, "job")
			if err != nil || job.Status != workflow.ServiceCallStatusAvailable {
				t.Fatalf("job leaked after %s failure: %+v %v", phase, job, err)
			}
		})
	}
}

func TestCoverageTransitionJobWriteFailuresRollBackRequest(t *testing.T) {
	for _, kind := range []appruntime.ServiceJobWriteKind{appruntime.ServiceJobReserve, appruntime.ServiceJobRetry, appruntime.ServiceJobReset, appruntime.ServiceJobConsumeInbox} {
		t.Run(string(kind), func(t *testing.T) {
			s, ctx := coverageStore(t)
			now := time.Now().UTC()
			r := coverageWaitingRequest("request", now)
			if err := s.CreateRequest(ctx, r, nil); err != nil {
				t.Fatal(err)
			}
			job := coverageJob(r, now)
			if kind != appruntime.ServiceJobReserve {
				job.Status = workflow.ServiceCallStatusFailed
				if _, _, err := s.ReserveServiceCall(ctx, job); err != nil {
					t.Fatal(err)
				}
			}
			if kind == appruntime.ServiceJobConsumeInbox {
				coverageExec(t, s, ctx, `INSERT INTO message_inbox (workflow_id,message_id,request_id,topic,payload,received_at,expires_at) VALUES ('Approval','message','request','decision','{}',$1,$2)`, now, now.Add(time.Hour))
				coverageRejectWrites(t, s, ctx, "message_inbox", "UPDATE", "")
			} else {
				coverageRejectWrites(t, s, ctx, "service_call_results", "INSERT OR UPDATE", "")
			}
			r.Revision = 2
			r.Context["changed"] = true
			write := appruntime.ServiceJobWrite{Kind: kind, Result: job, Now: now, AvailableAt: now, MessageID: "message", ExecutionID: "execution"}
			if err := s.CommitRequestTransition(ctx, r, nil, 1, []appruntime.ServiceJobWrite{write}); err == nil {
				t.Fatal("failing staged job write acknowledged")
			}
			saved, err := s.GetRequest(ctx, r.RequestID)
			if err != nil || saved.Revision != 1 || saved.Context["changed"] != nil {
				t.Fatalf("request leaked after staged %s failure: %+v %v", kind, saved, err)
			}
		})
	}
}
