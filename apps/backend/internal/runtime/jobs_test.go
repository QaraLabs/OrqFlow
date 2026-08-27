package runtime

import (
	"context"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestServiceJobLeaseFencesCompetingWorkers(t *testing.T) {
	ctx := context.Background()
	repo := newBenchmarkRepo(t, benchmarkDefinition())
	now := time.Now().UTC()
	repo.serviceCalls["job-1"] = ServiceCallResult{IdempotencyKey: "job-1", Topic: "check", Status: ServiceCallStatusAvailable, AvailableAt: now}
	service := NewService(repo)

	first, err := service.ActivateJobs(ctx, workflow.ActivateJobsInput{WorkerID: "pod-a", Topics: []string{"check"}, MaxJobs: 1, LeaseDuration: time.Minute})
	if err != nil || len(first) != 1 {
		t.Fatalf("activate first job: jobs=%+v err=%v", first, err)
	}
	second, err := service.ActivateJobs(ctx, workflow.ActivateJobsInput{WorkerID: "pod-b", Topics: []string{"check"}, MaxJobs: 1, LeaseDuration: time.Minute})
	if err != nil || len(second) != 0 {
		t.Fatalf("competing worker must not receive leased job: jobs=%+v err=%v", second, err)
	}
	if _, err := service.CompleteJob(ctx, "job-1", workflow.CompleteJobInput{LeaseToken: "stale", Output: map[string]any{"ok": true}}); err != ErrConflict {
		t.Fatalf("stale lease must be fenced, got %v", err)
	}
}

func TestServiceJobReleaseMakesSameJobAvailable(t *testing.T) {
	ctx := context.Background()
	repo := newBenchmarkRepo(t, benchmarkDefinition())
	repo.serviceCalls["job-1"] = ServiceCallResult{IdempotencyKey: "job-1", Topic: "check", Status: ServiceCallStatusAvailable, AvailableAt: time.Now().UTC()}
	service := NewService(repo)

	jobs, err := service.ActivateJobs(ctx, workflow.ActivateJobsInput{WorkerID: "pod-a", Topics: []string{"check"}, MaxJobs: 1, LeaseDuration: time.Minute})
	if err != nil || len(jobs) != 1 {
		t.Fatalf("activate job: jobs=%+v err=%v", jobs, err)
	}
	if _, err := service.ReleaseJob(ctx, "job-1", workflow.LeaseJobInput{LeaseToken: jobs[0].LeaseToken}); err != nil {
		t.Fatal(err)
	}
	reissued, err := service.ActivateJobs(ctx, workflow.ActivateJobsInput{WorkerID: "pod-b", Topics: []string{"check"}, MaxJobs: 1, LeaseDuration: time.Minute})
	if err != nil || len(reissued) != 1 || reissued[0].IdempotencyKey != "job-1" {
		t.Fatalf("expected same released job id, jobs=%+v err=%v", reissued, err)
	}
}
