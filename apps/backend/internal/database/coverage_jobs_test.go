//go:build e2e

package database

import (
	"errors"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestCoverageDurableJobReleaseExtendFailRetryAndFencing(t *testing.T) {
	s, ctx := coverageStore(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	r := coverageWaitingRequest("request", now)
	if err := s.CreateRequest(ctx, r, nil); err != nil {
		t.Fatal(err)
	}
	j := coverageJob(r, now)
	j.CreatedAt = time.Time{} // availableAt must fall back to updatedAt.
	reserved, inserted, err := s.ReserveServiceCall(ctx, j)
	if err != nil || !inserted || !reserved.AvailableAt.Equal(now) {
		t.Fatalf("reservation timestamp fallback: %+v %v %v", reserved, inserted, err)
	}
	_, inserted, err = s.ReserveServiceCall(ctx, j)
	if err != nil || inserted {
		t.Fatalf("duplicate reservation changed identity: %v %v", inserted, err)
	}
	leases, err := s.ActivateServiceJobs(ctx, "worker", []string{"decision"}, 0, now.Add(time.Minute), now)
	if err != nil || len(leases) != 1 {
		t.Fatalf("lease activation: %+v %v", leases, err)
	}
	lease := leases[0]
	if _, err := s.ExtendServiceJob(ctx, "job", "stale", now.Add(time.Hour), now); !errors.Is(err, workflow.ErrConflict) {
		t.Fatalf("stale extension: %v", err)
	}
	extended, err := s.ExtendServiceJob(ctx, "job", lease.LeaseToken, now.Add(2*time.Minute), now)
	if err != nil || extended.LeaseExpiresAt == nil || !extended.LeaseExpiresAt.Equal(now.Add(2*time.Minute)) {
		t.Fatalf("lease extension: %+v %v", extended, err)
	}
	if _, err := s.ReleaseServiceJob(ctx, "job", "stale", now); !errors.Is(err, workflow.ErrConflict) {
		t.Fatalf("stale release: %v", err)
	}
	released, err := s.ReleaseServiceJob(ctx, "job", lease.LeaseToken, now)
	if err != nil || released.Status != workflow.ServiceCallStatusAvailable || released.LeaseToken != "" || released.WorkerID != "" {
		t.Fatalf("release: %+v %v", released, err)
	}
	leases, err = s.ActivateServiceJobs(ctx, "worker2", []string{"decision"}, 1, now.Add(time.Minute), now)
	if err != nil || len(leases) != 1 {
		t.Fatalf("reactivation: %+v %v", leases, err)
	}
	lease = leases[0]
	failed, err := s.FailServiceJob(ctx, "job", lease.LeaseToken, "worker unavailable", "worker_error", now)
	if err != nil || failed.Status != workflow.ServiceCallStatusFailed || failed.ErrorCode != "worker_error" {
		t.Fatalf("failure: %+v %v", failed, err)
	}
	repeated, err := s.FailServiceJob(ctx, "job", lease.LeaseToken, "repeat", "worker_error", now)
	if err != nil || repeated.Error != "worker unavailable" {
		t.Fatalf("idempotent failure: %+v %v", repeated, err)
	}
	if _, err := s.CompleteServiceJob(ctx, "job", lease.LeaseToken, map[string]any{}, now); !errors.Is(err, workflow.ErrConflict) {
		t.Fatalf("terminal status mismatch: %v", err)
	}
	if _, err := s.FailServiceJob(ctx, "missing", "missing", "failure", "", now); !errors.Is(err, workflow.ErrConflict) {
		t.Fatalf("missing terminal job: %v", err)
	}
	if err := s.RetryServiceJob(ctx, "job", now, now); err != nil {
		t.Fatal(err)
	}
	jobs, err := s.ListServiceJobs(ctx, 0)
	if err != nil || len(jobs) != 1 || jobs[0].Status != workflow.ServiceCallStatusAvailable {
		t.Fatalf("retry listing: %+v %v", jobs, err)
	}
}
