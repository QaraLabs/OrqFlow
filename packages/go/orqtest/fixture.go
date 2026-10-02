// Package orqtest provides an in-memory HTTP fixture for exercising orqclient workers.
// It models the public jobs HTTP contract, including lease fencing and redelivery;
// it is not an implementation or durability test of the OrqFlow runtime engine.
package orqtest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Job is a controllable queued job accepted by Fixture.Enqueue.
type Job struct {
	IdempotencyKey string         `json:"idempotencyKey"`
	RequestID      string         `json:"requestId,omitempty"`
	ExecutionID    string         `json:"executionId,omitempty"`
	BlockID        string         `json:"blockId,omitempty"`
	Topic          string         `json:"topic"`
	Input          map[string]any `json:"input"`
	Attempt        int            `json:"attempt"`
	AvailableAt    time.Time      `json:"availableAt"`
	LeaseToken     string         `json:"leaseToken,omitempty"`
	LeaseExpiresAt *time.Time     `json:"leaseExpiresAt,omitempty"`
	Status         string         `json:"status"`
	Response       map[string]any `json:"response,omitempty"`
	Error          string         `json:"error,omitempty"`
	ErrorCode      string         `json:"errorCode,omitempty"`
}

type record struct{ job Job }

// Fixture is a controllable HTTP server for the OrqFlow jobs API.
type Fixture struct {
	server   *httptest.Server
	mu       sync.Mutex
	jobs     map[string]*record
	order    []string
	sequence uint64
}

// New starts a fixture server. Call Close when finished.
func New() *Fixture {
	f := &Fixture{jobs: make(map[string]*record)}
	f.server = httptest.NewServer(http.HandlerFunc(f.serveHTTP))
	return f
}

// URL returns the fixture's base URL.
func (f *Fixture) URL() string { return f.server.URL }

// Close shuts down the fixture HTTP server.
func (f *Fixture) Close() { f.server.Close() }

// Enqueue adds a job. Empty status and availability default to queued and now.
func (f *Fixture) Enqueue(job Job) error {
	if job.IdempotencyKey == "" || job.Topic == "" {
		return fmt.Errorf("orqtest: idempotency key and topic are required")
	}
	if job.Status == "" {
		job.Status = "queued"
	}
	if job.AvailableAt.IsZero() {
		job.AvailableAt = time.Now()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.jobs[job.IdempotencyKey]; exists {
		return fmt.Errorf("orqtest: duplicate job %q", job.IdempotencyKey)
	}
	f.jobs[job.IdempotencyKey] = &record{job: job}
	f.order = append(f.order, job.IdempotencyKey)
	return nil
}

// Get returns a copy of the current fixture job state.
func (f *Fixture) Get(key string) (Job, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.jobs[key]
	if !ok {
		return Job{}, false
	}
	return clone(r.job), true
}

func clone(j Job) Job {
	if j.LeaseExpiresAt != nil {
		t := *j.LeaseExpiresAt
		j.LeaseExpiresAt = &t
	}
	return j
}

func (f *Fixture) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost && r.URL.Path == "/api/v1/jobs/activate" {
		f.activate(w, r)
		return
	}
	const prefix = "/api/v1/jobs/"
	if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, prefix) {
		http.NotFound(w, r)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, prefix), "/")
	if len(parts) != 2 {
		http.NotFound(w, r)
		return
	}
	key, action := parts[0], parts[1]
	var body struct {
		LeaseToken      string         `json:"leaseToken"`
		LeaseDurationMS int64          `json:"leaseDurationMs"`
		Output          map[string]any `json:"output"`
		Error           string         `json:"error"`
		ErrorCode       string         `json:"errorCode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	rec := f.jobs[key]
	if rec == nil {
		http.Error(w, `{"error":{"code":"not_found"}}`, http.StatusNotFound)
		return
	}
	if rec.job.Status != "leased" || body.LeaseToken == "" || body.LeaseToken != rec.job.LeaseToken {
		http.Error(w, `{"error":{"code":"stale_lease","message":"lease token is stale"}}`, http.StatusConflict)
		return
	}
	switch action {
	case "extend":
		if body.LeaseDurationMS <= 0 {
			http.Error(w, "invalid duration", http.StatusBadRequest)
			return
		}
		expires := time.Now().Add(time.Duration(body.LeaseDurationMS) * time.Millisecond)
		rec.job.LeaseExpiresAt = &expires
	case "release":
		rec.job.Status = "queued"
		rec.job.LeaseToken = ""
		rec.job.LeaseExpiresAt = nil
	case "complete":
		rec.job.Status = "completed"
		rec.job.Response = body.Output
		rec.job.LeaseToken = ""
		rec.job.LeaseExpiresAt = nil
	case "fail":
		rec.job.Status = "failed"
		rec.job.Error = body.Error
		rec.job.ErrorCode = body.ErrorCode
		rec.job.LeaseToken = ""
		rec.job.LeaseExpiresAt = nil
	default:
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{}`))
}

func (f *Fixture) activate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Topics          []string `json:"topics"`
		MaxJobs         int      `json:"maxJobs"`
		LeaseDurationMS int64    `json:"leaseDurationMs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MaxJobs < 0 || req.LeaseDurationMS <= 0 {
		http.Error(w, "invalid activation", http.StatusBadRequest)
		return
	}
	allowed := make(map[string]bool, len(req.Topics))
	for _, topic := range req.Topics {
		allowed[topic] = true
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	jobs := make([]Job, 0, req.MaxJobs)
	now := time.Now()
	for _, key := range f.order {
		rec := f.jobs[key]
		if len(jobs) >= req.MaxJobs {
			break
		}
		j := &rec.job
		if !allowed[j.Topic] {
			continue
		}
		if j.Status == "leased" && j.LeaseExpiresAt != nil && !j.LeaseExpiresAt.After(now) {
			j.Status = "queued"
			j.LeaseToken = ""
			j.LeaseExpiresAt = nil
		}
		if j.Status != "queued" || j.AvailableAt.After(now) {
			continue
		}
		f.sequence++
		j.Attempt++
		j.Status = "leased"
		j.LeaseToken = strconv.FormatUint(f.sequence, 10)
		expires := now.Add(time.Duration(req.LeaseDurationMS) * time.Millisecond)
		j.LeaseExpiresAt = &expires
		jobs = append(jobs, clone(*j))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(jobs)
}
