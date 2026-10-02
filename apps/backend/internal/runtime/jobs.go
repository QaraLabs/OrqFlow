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
		now := s.now()
		jobs, err := s.repo.ActivateServiceJobs(ctx, input.WorkerID, input.Topics, input.MaxJobs, now.Add(input.LeaseDuration), now)
		if err != nil {
			return jobs, err
		}
		if len(jobs) > 0 {
			return s.refreshBPMNJobInputs(ctx, jobs)
		}
		if input.RequestTimeout <= 0 || !time.Now().Before(deadline) {
			return jobs, nil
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

// refreshBPMNJobInputs mirrors Camunda's fetchAndLock variable view. The
// activity's mapped local values were captured on entry in ActivityVariables;
// process and enclosing-scope values are read from the pinned request snapshot
// after the worker has obtained a fenced lease.
func (s *Service) refreshBPMNJobInputs(ctx context.Context, jobs []ServiceCallResult) ([]ServiceCallResult, error) {
	refreshed := make([]ServiceCallResult, 0, len(jobs))
	for _, job := range jobs {
		current, include, err := s.refreshBPMNJobInput(ctx, job)
		if err != nil {
			return nil, errors.Join(err, s.releaseActivatedJobs(ctx, jobs))
		}
		if include {
			refreshed = append(refreshed, current)
		} else {
			// The request may have completed between repository lease and
			// hydration. Return the lease promptly if it is still ours.
			if err := s.releaseActivatedJobs(ctx, []ServiceCallResult{job}); err != nil {
				return nil, errors.Join(err, s.releaseActivatedJobs(ctx, jobs))
			}
		}
	}
	return refreshed, nil
}

func (s *Service) refreshBPMNJobInput(ctx context.Context, job ServiceCallResult) (ServiceCallResult, bool, error) {
	lock := s.lock(job.RequestID)
	lock.Lock()
	defer lock.Unlock()

	request, err := s.repo.GetRequest(ctx, job.RequestID)
	if err != nil {
		// Jobs created by older callers or maintenance tooling may not have an
		// associated request. Preserve the existing lease API for those jobs.
		if errors.Is(err, ErrNotFound) {
			return job, true, nil
		}
		return ServiceCallResult{}, false, err
	}
	if request.Status != workflow.RequestStatusActive {
		return ServiceCallResult{}, false, nil
	}
	version, err := s.workflowForRequest(ctx, request)
	if err != nil {
		return ServiceCallResult{}, false, err
	}
	if version.Definition.Semantics != "bpmn" {
		return job, true, nil
	}
	var execution *workflow.ExecutionState
	for index := range request.ActiveExecutions {
		candidate := &request.ActiveExecutions[index]
		if candidate.ExecutionID != job.ExecutionID || candidate.BlockID != job.BlockID || candidate.Status != workflow.ExecutionStatusWaiting {
			continue
		}
		if serviceCallID(request.RequestID, candidate.ExecutionID, candidate.BlockID, candidate.ActivationSequence) != job.IdempotencyKey {
			continue
		}
		execution = candidate
		break
	}
	if execution == nil {
		return ServiceCallResult{}, false, nil
	}
	currentInput := handlerInput(&request, execution.ExecutionID)
	if err := s.repo.RefreshServiceJobInput(ctx, job.IdempotencyKey, job.LeaseToken, currentInput, s.now()); err != nil {
		if errors.Is(err, ErrConflict) {
			return ServiceCallResult{}, false, nil
		}
		return ServiceCallResult{}, false, err
	}
	job.Input = currentInput
	return job, true, nil
}

func (s *Service) releaseActivatedJobs(ctx context.Context, jobs []ServiceCallResult) error {
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	var releaseErrors []error
	for _, job := range jobs {
		if _, err := s.repo.ReleaseServiceJob(releaseCtx, job.IdempotencyKey, job.LeaseToken, s.now()); err != nil && !errors.Is(err, ErrConflict) {
			releaseErrors = append(releaseErrors, err)
		}
	}
	return errors.Join(releaseErrors...)
}

func (s *Service) CompleteJob(ctx context.Context, jobID string, input workflow.CompleteJobInput) (ServiceCallResult, error) {
	if err := ValidateUserContextMutations(input.Output); err != nil {
		return ServiceCallResult{}, err
	}
	return s.repo.CompleteServiceJob(ctx, jobID, input.LeaseToken, input.Output, s.now())
}

func (s *Service) FailJob(ctx context.Context, jobID string, input workflow.FailJobInput) (ServiceCallResult, error) {
	failure := strings.TrimSpace(input.Error)
	errorCode := strings.TrimSpace(input.ErrorCode)
	if failure == "" && errorCode == "" {
		return ServiceCallResult{}, errors.New("job failure must include error or errorCode")
	}
	return s.repo.FailServiceJob(ctx, jobID, input.LeaseToken, failure, errorCode, s.now())
}

func (s *Service) ExtendJob(ctx context.Context, jobID string, input workflow.LeaseJobInput) (ServiceCallResult, error) {
	now := s.now()
	return s.repo.ExtendServiceJob(ctx, jobID, input.LeaseToken, now.Add(input.LeaseDuration), now)
}

func (s *Service) ReleaseJob(ctx context.Context, jobID string, input workflow.LeaseJobInput) (ServiceCallResult, error) {
	return s.repo.ReleaseServiceJob(ctx, jobID, input.LeaseToken, s.now())
}
