package runtime

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

const jobPollInterval = 250 * time.Millisecond

func (s *Service) ListJobs(ctx context.Context, limit int) ([]ServiceCallResult, error) {
	return s.repo.ListServiceJobs(ctx, limit)
}

func (s *Service) ActivateJobs(ctx context.Context, input workflow.ActivateJobsInput) ([]ServiceCallResult, error) {
	deadline := time.Now().Add(input.RequestTimeout)
	for {
		now := time.Now().UTC()
		jobs, err := s.repo.ActivateServiceJobs(ctx, input.WorkerID, input.Topics, input.MaxJobs, now.Add(input.LeaseDuration), now)
		if err != nil || len(jobs) > 0 || input.RequestTimeout <= 0 || !time.Now().Before(deadline) {
			return jobs, err
		}
		timer := time.NewTimer(min(jobPollInterval, time.Until(deadline)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *Service) CompleteJob(ctx context.Context, jobID string, input workflow.CompleteJobInput) (ServiceCallResult, error) {
	if err := ValidateUserContextMutations(input.Output); err != nil {
		return ServiceCallResult{}, err
	}
	return s.repo.CompleteServiceJob(ctx, jobID, input.LeaseToken, input.Output, time.Now().UTC())
}

func (s *Service) FailJob(ctx context.Context, jobID string, input workflow.FailJobInput) (ServiceCallResult, error) {
	failure := strings.TrimSpace(input.ErrorCode)
	if failure == "" {
		failure = strings.TrimSpace(input.Error)
	}
	if failure == "" {
		return ServiceCallResult{}, errors.New("job failure must include error or errorCode")
	}
	return s.repo.FailServiceJob(ctx, jobID, input.LeaseToken, failure, time.Now().UTC())
}

func (s *Service) ExtendJob(ctx context.Context, jobID string, input workflow.LeaseJobInput) (ServiceCallResult, error) {
	now := time.Now().UTC()
	return s.repo.ExtendServiceJob(ctx, jobID, input.LeaseToken, now.Add(input.LeaseDuration), now)
}

func (s *Service) ReleaseJob(ctx context.Context, jobID string, input workflow.LeaseJobInput) (ServiceCallResult, error) {
	return s.repo.ReleaseServiceJob(ctx, jobID, input.LeaseToken, time.Now().UTC())
}
