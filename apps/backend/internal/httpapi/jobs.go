package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

const (
	defaultJobLeaseDuration  = 30 * time.Second
	defaultJobRequestTimeout = 20 * time.Second
	maxJobRequestTimeout     = 30 * time.Second
	maxActivatedJobs         = 100
)

type activateJobsRequest struct {
	WorkerID         string   `json:"workerId"`
	Topics           []string `json:"topics"`
	MaxJobs          int      `json:"maxJobs"`
	LeaseDurationMS  int64    `json:"leaseDurationMs"`
	RequestTimeoutMS int64    `json:"requestTimeoutMs"`
}

type completeJobRequest struct {
	LeaseToken string         `json:"leaseToken"`
	Output     map[string]any `json:"output"`
}

type failJobRequest struct {
	LeaseToken string `json:"leaseToken"`
	ErrorCode  string `json:"errorCode,omitempty"`
	Error      string `json:"error"`
}

type extendJobRequest struct {
	LeaseToken      string `json:"leaseToken"`
	LeaseDurationMS int64  `json:"leaseDurationMs"`
}

type releaseJobRequest struct {
	LeaseToken string `json:"leaseToken"`
}

func (h *Handler) activateJobs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	input, ok := decodeStrictJSON[activateJobsRequest](w, r)
	if !ok {
		return
	}
	input.WorkerID = strings.TrimSpace(input.WorkerID)
	input.Topics = normalizedTopics(input.Topics)
	if input.WorkerID == "" || len(input.Topics) == 0 || input.MaxJobs < 0 || input.MaxJobs > maxActivatedJobs || input.LeaseDurationMS < 0 || input.RequestTimeoutMS < 0 {
		badRequest(w, ErrorCodeInvalidRequest, "workerId and topics are required; maxJobs must be at most 100; durations must not be negative")
		return
	}
	if input.MaxJobs == 0 {
		input.MaxJobs = 1
	}
	leaseDuration, ok := milliseconds(w, input.LeaseDurationMS, defaultJobLeaseDuration)
	if !ok {
		return
	}
	requestTimeout, ok := milliseconds(w, input.RequestTimeoutMS, defaultJobRequestTimeout)
	if !ok {
		return
	}
	if requestTimeout > maxJobRequestTimeout {
		requestTimeout = maxJobRequestTimeout
	}
	jobs, err := h.service.ActivateJobs(r.Context(), workflow.ActivateJobsInput{WorkerID: input.WorkerID, Topics: input.Topics, MaxJobs: input.MaxJobs, LeaseDuration: leaseDuration, RequestTimeout: requestTimeout})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, jobs)
}

func (h *Handler) jobByID(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, routeJobsByID), "/")
	if r.Method != http.MethodPost || len(parts) != 2 || strings.TrimSpace(parts[0]) == "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	jobID := parts[0]
	var (
		job workflow.ServiceCallResult
		err error
	)
	switch parts[1] {
	case "complete":
		input, ok := decodeStrictJSON[completeJobRequest](w, r)
		if !ok || !requireLeaseToken(w, input.LeaseToken) {
			return
		}
		input.LeaseToken = strings.TrimSpace(input.LeaseToken)
		if input.Output == nil {
			badRequest(w, ErrorCodeInvalidRequest, "output is required")
			return
		}
		job, err = h.service.CompleteJob(r.Context(), jobID, workflow.CompleteJobInput{LeaseToken: input.LeaseToken, Output: input.Output})
	case "fail":
		input, ok := decodeStrictJSON[failJobRequest](w, r)
		if !ok || !requireLeaseToken(w, input.LeaseToken) {
			return
		}
		input.LeaseToken = strings.TrimSpace(input.LeaseToken)
		input.ErrorCode = strings.TrimSpace(input.ErrorCode)
		input.Error = strings.TrimSpace(input.Error)
		if input.Error == "" && input.ErrorCode == "" {
			badRequest(w, ErrorCodeInvalidRequest, "error or errorCode is required")
			return
		}
		job, err = h.service.FailJob(r.Context(), jobID, workflow.FailJobInput{LeaseToken: input.LeaseToken, ErrorCode: input.ErrorCode, Error: input.Error})
	case "extend":
		input, ok := decodeStrictJSON[extendJobRequest](w, r)
		if !ok || !requireLeaseToken(w, input.LeaseToken) {
			return
		}
		input.LeaseToken = strings.TrimSpace(input.LeaseToken)
		duration, ok := milliseconds(w, input.LeaseDurationMS, defaultJobLeaseDuration)
		if !ok {
			return
		}
		job, err = h.service.ExtendJob(r.Context(), jobID, workflow.LeaseJobInput{LeaseToken: input.LeaseToken, LeaseDuration: duration})
	case "release":
		input, ok := decodeStrictJSON[releaseJobRequest](w, r)
		if !ok || !requireLeaseToken(w, input.LeaseToken) {
			return
		}
		input.LeaseToken = strings.TrimSpace(input.LeaseToken)
		job, err = h.service.ReleaseJob(r.Context(), jobID, workflow.LeaseJobInput{LeaseToken: input.LeaseToken})
	default:
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func decodeStrictJSON[T any](w http.ResponseWriter, r *http.Request) (T, bool) {
	var input T
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		badRequest(w, ErrorCodeInvalidRequest, "invalid job request body")
		return input, false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		badRequest(w, ErrorCodeInvalidRequest, "invalid job request body")
		return input, false
	}
	return input, true
}

func normalizedTopics(topics []string) []string {
	result := make([]string, 0, len(topics))
	seen := make(map[string]struct{}, len(topics))
	for _, topic := range topics {
		topic = strings.TrimSpace(topic)
		if topic == "" {
			continue
		}
		if _, ok := seen[topic]; ok {
			continue
		}
		seen[topic] = struct{}{}
		result = append(result, topic)
	}
	return result
}

func milliseconds(w http.ResponseWriter, value int64, fallback time.Duration) (time.Duration, bool) {
	if value < 0 || value > math.MaxInt64/int64(time.Millisecond) {
		badRequest(w, ErrorCodeInvalidRequest, "duration is out of range")
		return 0, false
	}
	if value == 0 {
		return fallback, true
	}
	return time.Duration(value) * time.Millisecond, true
}

func requireLeaseToken(w http.ResponseWriter, token string) bool {
	if strings.TrimSpace(token) != "" {
		return true
	}
	badRequest(w, ErrorCodeInvalidRequest, "leaseToken is required")
	return false
}
