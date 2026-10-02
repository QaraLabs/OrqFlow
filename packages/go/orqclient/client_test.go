package orqclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/packages/go/orqtest"
)

func TestWorkerRunsTypedHandlerAndUsesBearerToken(t *testing.T) {
	var mu sync.Mutex
	var completed bool
	completedCh := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		if r.URL.Path == "/api/v1/jobs/activate" {
			mu.Lock()
			isCompleted := completed
			mu.Unlock()
			if isCompleted {
				_ = json.NewEncoder(w).Encode([]Job{})
				return
			}
			_ = json.NewEncoder(w).Encode([]Job{{IdempotencyKey: "job-1", Topic: "check", LeaseToken: "lease-1", Input: map[string]any{"id": "x"}}})
			return
		}
		if r.URL.Path == "/api/v1/jobs/job-1/complete" {
			var body struct {
				LeaseToken string         `json:"leaseToken"`
				Output     map[string]any `json:"output"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.LeaseToken != "lease-1" || body.Output["ok"] != true {
				t.Errorf("complete body = %+v, err=%v", body, err)
			}
			mu.Lock()
			completed = true
			mu.Unlock()
			close(completedCh)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		t.Errorf("unexpected request %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	w := New(Config{BaseURL: server.URL, WorkerID: "worker-1", Token: "secret", Concurrency: 1, LeaseDuration: time.Minute})
	w.Handle("check", Adapt(func(ctx context.Context, input struct {
		ID string `json:"id"`
	}) (struct {
		OK bool `json:"ok"`
	}, error,
	) {
		if input.ID != "x" {
			t.Errorf("input = %+v", input)
		}
		job, ok := JobFromContext(ctx)
		if !ok || job.IdempotencyKey != "job-1" {
			t.Errorf("job context = %+v, ok = %t", job, ok)
		}
		return struct {
			OK bool `json:"ok"`
		}{OK: true}, nil
	}))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	select {
	case <-completedCh:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for completion")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestAdaptRejectsNonObjectOutput(t *testing.T) {
	handler := Adapt(func(context.Context, struct{}) (string, error) { return "bad", nil })
	if _, err := handler(context.Background(), Job{}); err == nil {
		t.Fatal("expected output object error")
	}
}

func TestFailSendsBusinessErrorCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["errorCode"] != "CustomerNotFound" || body["error"] != "customer is missing" {
			t.Fatalf("body = %+v", body)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	w := New(Config{BaseURL: server.URL})
	err := w.Fail(context.Background(), Job{IdempotencyKey: "job-1", LeaseToken: "lease-1"}, BusinessError{Code: "CustomerNotFound", Message: "customer is missing"})
	if err != nil {
		t.Fatal(err)
	}
}

func TestFailPreservesWrappedPointerBusinessCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["errorCode"] != "DECLINED" {
			t.Fatalf("payload = %#v", body)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	got := New(Config{BaseURL: server.URL}).Fail(context.Background(), Job{IdempotencyKey: "job", LeaseToken: "t"}, fmt.Errorf("wrapped: %w", &BusinessError{Code: "DECLINED"}))
	if got != nil {
		t.Fatal(got)
	}
}

func TestFailHandlesNilBusinessErrorPointer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		if payload["error"] != "job failed" {
			t.Errorf("payload=%+v", payload)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	var businessErr *BusinessError
	if err := New(Config{BaseURL: server.URL}).Fail(context.Background(), Job{IdempotencyKey: "j"}, businessErr); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerCancellationReleasesAndRedelivers(t *testing.T) {
	fixture := orqtest.New()
	defer fixture.Close()
	if err := fixture.Enqueue(orqtest.Job{IdempotencyKey: "job", Topic: "work", Input: map[string]any{"secret": "never observed"}}); err != nil {
		t.Fatal(err)
	}
	w := New(Config{BaseURL: fixture.URL(), WorkerID: "worker", LeaseDuration: time.Second})
	started := make(chan struct{})
	w.Handle("work", func(ctx context.Context, _ Job) (map[string]any, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("handler did not start")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	job, ok := fixture.Get("job")
	if !ok || job.Status != "queued" {
		t.Fatalf("after cancel: %+v", job)
	}
	w2 := New(Config{BaseURL: fixture.URL(), WorkerID: "worker-2", LeaseDuration: time.Second})
	completed := make(chan struct{})
	w2.Handle("work", func(context.Context, Job) (map[string]any, error) {
		close(completed)
		return map[string]any{"ok": true}, nil
	})
	ctx2, cancel2 := context.WithCancel(context.Background())
	d2 := make(chan error, 1)
	go func() { d2 <- w2.Run(ctx2) }()
	select {
	case <-completed:
	case <-time.After(time.Second):
		t.Fatal("redelivery did not run")
	}
	deadline2 := time.Now().Add(time.Second)
	for time.Now().Before(deadline2) {
		job, _ = fixture.Get("job")
		if job.Status == "completed" {
			break
		}
		time.Sleep(time.Millisecond)
	}
	cancel2()
	if err := <-d2; err != nil {
		t.Fatal(err)
	}
	job, _ = fixture.Get("job")
	if job.Status != "completed" || job.Attempt != 2 {
		t.Fatalf("after redelivery: %+v", job)
	}
}

func TestWorkerObserverOmitsPayloadAndLeaseToken(t *testing.T) {
	fixture := orqtest.New()
	defer fixture.Close()
	_ = fixture.Enqueue(orqtest.Job{IdempotencyKey: "job", Topic: "work", Input: map[string]any{"sensitive": "payload"}})
	events := make(chan LifecycleEvent, 4)
	w := New(Config{BaseURL: fixture.URL(), WorkerID: "worker", Observer: func(e LifecycleEvent) { events <- e }})
	w.Handle("work", func(context.Context, Job) (map[string]any, error) { return map[string]any{"secret": "output"}, nil })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	deadline := time.After(time.Second)
	sawCompletion := false
	for !sawCompletion {
		select {
		case e := <-events:
			if strings.Contains(fmt.Sprintf("%+v", e), "sensitive") || strings.Contains(fmt.Sprintf("%+v", e), "output") || strings.Contains(fmt.Sprintf("%+v", e), "leaseToken") {
				t.Fatalf("unsafe event: %+v", e)
			}
			sawCompletion = e.Type == "job_completed"
		case <-deadline:
			t.Fatal("missing completion event")
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestWorkerPublicActionsAndAdapters(t *testing.T) {
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.Path)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	w := New(Config{BaseURL: server.URL})
	job := Job{IdempotencyKey: "j", LeaseToken: "l"}
	if err := w.Complete(context.Background(), job, nil); err != nil {
		t.Fatal(err)
	}
	if err := w.Extend(context.Background(), job, time.Second); err != nil {
		t.Fatal(err)
	}
	if err := w.Release(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	if err := w.Fail(context.Background(), job, nil); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 4 {
		t.Fatalf("calls=%v", calls)
	}
	void := AdaptVoid(func(context.Context, struct {
		ID string `json:"id"`
	},
	) error {
		return nil
	})
	if output, err := void(context.Background(), Job{Input: map[string]any{"id": "a"}}); err != nil || len(output) != 0 {
		t.Fatalf("void=%v err=%v", output, err)
	}
	if _, err := AdaptVoid(func(context.Context, struct {
		ID int `json:"id"`
	},
	) error {
		return nil
	})(context.Background(), Job{Input: map[string]any{"id": "bad"}}); err == nil {
		t.Fatal("expected decode error")
	}
}

func TestRunValidationAndWorkerFailure(t *testing.T) {
	if err := New(Config{}).Run(context.Background()); err == nil {
		t.Fatal("expected config validation")
	}
	noTopics := New(Config{BaseURL: "http://localhost", WorkerID: "w"})
	if err := noTopics.Run(context.Background()); err == nil {
		t.Fatal("expected handler validation")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", http.StatusServiceUnavailable) }))
	defer server.Close()
	w := New(Config{BaseURL: server.URL, WorkerID: "w"})
	w.Handle("x", func(context.Context, Job) (map[string]any, error) { return nil, nil })
	if err := w.Run(context.Background()); err == nil {
		t.Fatal("expected activation error")
	}
}

func TestWorkerActivationFailureCancelsAndDrainsActiveHandlers(t *testing.T) {
	var activation atomic.Int32
	started := make(chan string, 2)
	firstCompleted := make(chan struct{})
	released := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/jobs/activate":
			if activation.Add(1) == 1 {
				_ = json.NewEncoder(w).Encode([]Job{
					{IdempotencyKey: "job-1", Topic: "work", LeaseToken: "lease-1"},
					{IdempotencyKey: "job-2", Topic: "work", LeaseToken: "lease-2"},
				})
				return
			}
			seen := map[string]bool{}
			for len(seen) < 2 {
				select {
				case key := <-started:
					seen[key] = true
				case <-time.After(time.Second):
					http.Error(w, "handlers did not start", http.StatusInternalServerError)
					return
				}
			}
			select {
			case <-firstCompleted:
			case <-time.After(time.Second):
				http.Error(w, "first job did not complete", http.StatusInternalServerError)
				return
			}
			http.Error(w, "activation unavailable", http.StatusServiceUnavailable)
		case "/api/v1/jobs/job-1/complete":
			close(firstCompleted)
			_, _ = w.Write([]byte(`{}`))
		case "/api/v1/jobs/job-2/release":
			released <- "job-2"
			_, _ = w.Write([]byte(`{}`))
		default:
			http.Error(w, "unexpected route", http.StatusNotFound)
		}
	}))
	defer server.Close()

	w := New(Config{BaseURL: server.URL, WorkerID: "worker", Concurrency: 2, LeaseDuration: time.Minute})
	w.Handle("work", func(ctx context.Context, job Job) (map[string]any, error) {
		started <- job.IdempotencyKey
		if job.IdempotencyKey == "job-2" {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return map[string]any{"ok": true}, nil
	})
	done := make(chan error, 1)
	go func() { done <- w.Run(context.Background()) }()
	select {
	case err := <-done:
		var httpErr *HTTPError
		if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("Run error = %v, want activation HTTP 503", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not cancel and drain active handlers after activation failed")
	}
	select {
	case <-released:
	case <-time.After(time.Second):
		t.Fatal("active handler lease was not released during shutdown")
	}
}

func TestWorkerFailureCancelsInFlightActivation(t *testing.T) {
	longPollStarted := make(chan struct{})
	longPollCanceled := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/jobs/activate":
			_ = json.NewEncoder(w).Encode([]Job{{IdempotencyKey: "job", Topic: "work", LeaseToken: "lease"}})
		case "/api/v1/jobs/job/complete":
			select {
			case <-longPollStarted:
			case <-time.After(time.Second):
				http.Error(w, "worker did not start next activation", http.StatusInternalServerError)
				return
			}
			http.Error(w, `{"error":{"code":"stale_lease"}}`, http.StatusConflict)
		case "/api/v1/jobs/job/release":
			_, _ = w.Write([]byte(`{}`))
		default:
			http.Error(w, "unexpected route", http.StatusNotFound)
		}
	}))
	defer server.Close()

	var activation atomic.Int32
	transport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/api/v1/jobs/activate" && activation.Add(1) > 1 {
			close(longPollStarted)
			<-req.Context().Done()
			close(longPollCanceled)
			return nil, req.Context().Err()
		}
		return http.DefaultTransport.RoundTrip(req)
	})
	w := New(Config{BaseURL: server.URL, WorkerID: "worker", Concurrency: 2, LeaseDuration: time.Minute, HTTPClient: &http.Client{Transport: transport}})
	w.Handle("work", func(context.Context, Job) (map[string]any, error) { return map[string]any{"ok": true}, nil })
	done := make(chan error, 1)
	go func() { done <- w.Run(context.Background()) }()
	select {
	case err := <-done:
		var httpErr *HTTPError
		if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusConflict {
			t.Fatalf("Run error = %v, want completion HTTP 409", err)
		}
	case <-time.After(time.Second):
		t.Fatal("worker failure was delayed behind in-flight activation")
	}
	select {
	case <-longPollCanceled:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("worker failure did not cancel in-flight activation")
	}
}

func TestWorkerReleasesJobsBeyondRequestedCapacity(t *testing.T) {
	var activateCalls atomic.Int32
	completed := make(chan struct{})
	released := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/jobs/activate":
			if activateCalls.Add(1) > 1 {
				_ = json.NewEncoder(w).Encode([]Job{})
				return
			}
			var request struct {
				MaxJobs int `json:"maxJobs"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.MaxJobs != 1 {
				t.Errorf("activation request = %+v, err=%v", request, err)
			}
			_ = json.NewEncoder(w).Encode([]Job{
				{IdempotencyKey: "job-1", Topic: "work", LeaseToken: "lease-1"},
				{IdempotencyKey: "job-2", Topic: "work", LeaseToken: "lease-2"},
			})
		case "/api/v1/jobs/job-1/complete":
			close(completed)
			_, _ = w.Write([]byte(`{}`))
		case "/api/v1/jobs/job-2/release":
			close(released)
			_, _ = w.Write([]byte(`{}`))
		default:
			http.Error(w, "unexpected route", http.StatusNotFound)
		}
	}))
	defer server.Close()
	w := New(Config{BaseURL: server.URL, WorkerID: "worker", Concurrency: 1, LeaseDuration: time.Minute})
	w.Handle("work", func(context.Context, Job) (map[string]any, error) { return map[string]any{"ok": true}, nil })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	for _, signal := range []<-chan struct{}{completed, released} {
		select {
		case <-signal:
		case <-time.After(time.Second):
			cancel()
			t.Fatal("worker did not complete its job and release the excess lease")
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after context cancellation")
	}
}

func TestWorkerRunWithAlreadyCanceledContextSkipsActivation(t *testing.T) {
	var activations atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		activations.Add(1)
		_ = json.NewEncoder(w).Encode([]Job{})
	}))
	defer server.Close()
	w := New(Config{BaseURL: server.URL, WorkerID: "worker"})
	w.Handle("work", func(context.Context, Job) (map[string]any, error) { return nil, nil })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := w.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if activations.Load() != 0 {
		t.Fatalf("already canceled worker activated %d batches", activations.Load())
	}
}

func TestWorkerReleasesActivationResponseRacingWithCancellation(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	activationStarted := make(chan struct{})
	released := make(chan struct{})
	transport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		response := func(body string) *http.Response {
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}
		}
		if req.URL.Path == "/api/v1/jobs/activate" {
			close(activationStarted)
			<-req.Context().Done()
			return response(`[{"idempotencyKey":"raced-job","topic":"work","leaseToken":"lease"}]`), nil
		}
		if req.URL.Path == "/api/v1/jobs/raced-job/release" {
			close(released)
			return response(`{}`), nil
		}
		return response(`{}`), nil
	})
	w := New(Config{BaseURL: server.URL, WorkerID: "worker", HTTPClient: &http.Client{Transport: transport}})
	w.Handle("work", func(context.Context, Job) (map[string]any, error) {
		t.Error("canceled activation job must not run")
		return nil, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	select {
	case <-activationStarted:
	case <-time.After(time.Second):
		t.Fatal("worker did not start activation")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after activation cancellation")
	}
	select {
	case <-released:
	case <-time.After(time.Second):
		t.Fatal("job returned with the canceled activation was not released")
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (roundTrip roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return roundTrip(req)
}

func TestRenewalRequestIsBoundedAndCancelsHandler(t *testing.T) {
	entered := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/activate") {
			_, _ = w.Write([]byte(`[{"idempotencyKey":"j","topic":"x","leaseToken":"lease"}]`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/extend") {
			close(entered)
			time.Sleep(80 * time.Millisecond)
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(200)
	}))
	defer server.Close()
	w := New(Config{BaseURL: server.URL, WorkerID: "w", LeaseDuration: 30 * time.Millisecond, RequestTimeout: 20 * time.Millisecond})
	handlerCanceled := make(chan struct{})
	w.Handle("x", func(ctx context.Context, _ Job) (map[string]any, error) {
		<-ctx.Done()
		close(handlerCanceled)
		return nil, ctx.Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("renewal never started")
	}
	select {
	case <-handlerCanceled:
	case <-time.After(60 * time.Millisecond):
		t.Fatal("renewal request did not honor its timeout")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("worker did not stop")
	}
}

func TestRenewalRequestStopsBeforeKnownLeaseExpiry(t *testing.T) {
	started := time.Now()
	leaseExpiry := started.Add(450 * time.Millisecond)
	enteredRenewal := make(chan struct{})
	handlerCanceled := make(chan time.Time, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/extend") {
			close(enteredRenewal)
			// Simulate a slow server that does not finish the renewal in time.
			time.Sleep(600 * time.Millisecond)
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	w := New(Config{BaseURL: server.URL, WorkerID: "w", LeaseDuration: 400 * time.Millisecond, RequestTimeout: time.Second})
	w.Handle("x", func(ctx context.Context, _ Job) (map[string]any, error) {
		<-ctx.Done()
		handlerCanceled <- time.Now()
		return nil, ctx.Err()
	})
	job := Job{IdempotencyKey: "j", Topic: "x", LeaseToken: "lease", LeaseExpiresAt: &leaseExpiry}
	processDone := make(chan error, 1)
	go func() { processDone <- w.process(context.Background(), job) }()
	select {
	case <-enteredRenewal:
	case <-time.After(time.Second):
		t.Fatal("renewal request never started")
	}
	var handlerAt time.Time
	select {
	case handlerAt = <-handlerCanceled:
	case <-time.After(time.Second):
		t.Fatal("renewal timeout did not cancel handler")
	}
	if !handlerAt.Before(leaseExpiry) {
		t.Fatalf("worker noticed stalled renewal after lease expiry: handler=%s expiry=%s", handlerAt, leaseExpiry)
	}
	if remaining := time.Until(leaseExpiry); remaining < 10*time.Millisecond {
		t.Fatalf("renewal timeout left too little fencing margin: %s", remaining)
	}
	select {
	case err := <-processDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("process did not finish release after renewal failure")
	}
}

func TestRenewalReschedulesFromServerExtendedLeaseExpiry(t *testing.T) {
	initialExpiry := time.Now().Add(180 * time.Millisecond)
	firstRenewal := make(chan time.Time, 1)
	secondRenewal := make(chan time.Time, 1)
	var renewalCount atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/extend") {
			if renewalCount.Add(1) == 1 {
				firstRenewal <- time.Now()
				expires := time.Now().Add(350 * time.Millisecond)
				_ = json.NewEncoder(w).Encode(Job{LeaseExpiresAt: &expires})
				return
			}
			secondRenewal <- time.Now()
			expires := time.Now().Add(350 * time.Millisecond)
			_ = json.NewEncoder(w).Encode(Job{LeaseExpiresAt: &expires})
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	w := New(Config{BaseURL: server.URL, WorkerID: "w", LeaseDuration: 350 * time.Millisecond, RequestTimeout: time.Second})
	w.Handle("x", func(ctx context.Context, _ Job) (map[string]any, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	processDone := make(chan error, 1)
	go func() {
		processDone <- w.process(ctx, Job{IdempotencyKey: "j", Topic: "x", LeaseToken: "lease", LeaseExpiresAt: &initialExpiry})
	}()
	var firstAt time.Time
	select {
	case firstAt = <-firstRenewal:
	case <-time.After(time.Second):
		t.Fatal("first renewal never started")
	}
	select {
	case secondAt := <-secondRenewal:
		if delay := secondAt.Sub(firstAt); delay < 90*time.Millisecond || delay > 250*time.Millisecond {
			t.Fatalf("second renewal delay=%s; want schedule based on extended server expiry", delay)
		}
		cancel()
	case <-time.After(time.Second):
		t.Fatal("worker did not schedule renewal against the extended expiry")
	}
	select {
	case err := <-processDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("process did not finish after cancellation")
	}
}

func TestRenewalRequestTimeoutUsesRemainingLeaseBudget(t *testing.T) {
	if got := renewalRequestTimeout(time.Second, 100*time.Millisecond); got != 90*time.Millisecond {
		t.Fatalf("lease-limited timeout=%s", got)
	}
	if got := renewalRequestTimeout(25*time.Millisecond, 100*time.Millisecond); got != 25*time.Millisecond {
		t.Fatalf("configured timeout=%s", got)
	}
	if got := renewalRequestTimeout(time.Second, 0); got != 0 {
		t.Fatalf("expired lease timeout=%s", got)
	}
	if got := renewalRequestTimeout(0, 100*time.Millisecond); got != 90*time.Millisecond {
		t.Fatalf("non-positive request timeout should use lease budget: %s", got)
	}
	if got := renewalInterval(0); got != time.Millisecond {
		t.Fatalf("zero remaining interval=%s", got)
	}
}

func TestProcessRejectsAlreadyExpiredRenewalResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/extend") {
			expired := time.Now().Add(-time.Second)
			_ = json.NewEncoder(w).Encode(Job{LeaseExpiresAt: &expired})
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	w := New(Config{BaseURL: server.URL, WorkerID: "w", LeaseDuration: 30 * time.Millisecond, RequestTimeout: time.Second})
	handlerCanceled := make(chan struct{})
	w.Handle("x", func(ctx context.Context, _ Job) (map[string]any, error) {
		<-ctx.Done()
		close(handlerCanceled)
		return nil, ctx.Err()
	})
	expires := time.Now().Add(90 * time.Millisecond)
	err := w.process(context.Background(), Job{IdempotencyKey: "j", Topic: "x", LeaseToken: "lease", LeaseExpiresAt: &expires})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-handlerCanceled:
	default:
		t.Fatal("handler continued after server reported an expired lease")
	}
}

func TestLifecycleEventContainsOnlySafeHTTPMetadata(t *testing.T) {
	w := New(Config{WorkerID: "worker-safe"})
	event := w.event("job_failed", Job{Topic: "payments", IdempotencyKey: "idem-1", Attempt: 2, Input: map[string]any{"secret": "payload"}, LeaseToken: "lease-secret"}, time.Now().Add(-time.Second), &HTTPError{StatusCode: http.StatusConflict, Code: "stale_lease", Message: "lease-token-secret"})
	if event.WorkerID != "worker-safe" || event.Topic != "payments" || event.IdempotencyKey != "idem-1" || event.Attempt != 2 || event.HTTPStatus != http.StatusConflict || event.ErrorCode != "stale_lease" || event.Duration < time.Second {
		t.Fatalf("missing safe lifecycle metadata: %+v", event)
	}
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"payload", "secret", "lease-secret", "lease-token-secret"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("lifecycle event leaked %q: %s", secret, raw)
		}
	}
}

func TestProcessFailureAndUnknownHandlerRelease(t *testing.T) {
	fixture := orqtest.New()
	defer fixture.Close()
	if err := fixture.Enqueue(orqtest.Job{IdempotencyKey: "failed", Topic: "fail"}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.Enqueue(orqtest.Job{IdempotencyKey: "unknown", Topic: "unregistered"}); err != nil {
		t.Fatal(err)
	}
	w := New(Config{BaseURL: fixture.URL(), WorkerID: "w"})
	w.Handle("fail", func(context.Context, Job) (map[string]any, error) { return nil, errors.New("handler failed") })
	for _, topic := range []string{"fail", "unregistered"} {
		jobs, err := w.activate(context.Background(), []string{topic}, 1)
		if err != nil || len(jobs) != 1 {
			t.Fatalf("activate %s: jobs=%+v err=%v", topic, jobs, err)
		}
		if err := w.process(context.Background(), jobs[0]); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHTTPErrorAdaptAndRequestFailures(t *testing.T) {
	if got := (&HTTPError{StatusCode: 400, Message: "bad"}).Error(); !strings.Contains(got, "400") {
		t.Fatal(got)
	}
	if got := (&HTTPError{Code: "bad", Message: "reason"}).Error(); !strings.Contains(got, "bad") {
		t.Fatal(got)
	}
	client := NewClient(Config{BaseURL: "not a url"})
	if _, err := client.GetRequest(context.Background(), "x"); err == nil {
		t.Fatal("expected malformed URL error")
	}
	if _, err := NewClient(Config{}).GetRequest(context.Background(), "x"); err == nil {
		t.Fatal("expected empty URL error")
	}
	if _, err := NewClient(Config{BaseURL: "http://127.0.0.1:1"}).GetRequest(context.Background(), "x"); err == nil {
		t.Fatal("expected transport error")
	}
	badBody := Adapt(func(context.Context, struct{}) (int, error) { return 0, nil })
	if _, err := badBody(context.Background(), Job{Input: map[string]any{"bad": make(chan int)}}); err == nil {
		t.Fatal("expected input marshal error")
	}
	if got := (BusinessError{Code: "only-code"}).Error(); got != "only-code" {
		t.Fatal(got)
	}
	msgServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"error":{"message":"only message"}}`))
	}))
	defer msgServer.Close()
	_, err := NewClient(Config{BaseURL: msgServer.URL}).GetRequest(context.Background(), "x")
	var apiErr *HTTPError
	if !errors.As(err, &apiErr) || apiErr.Message != "only message" {
		t.Fatalf("api error=%+v", err)
	}
	plainServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(502)
		_, _ = w.Write([]byte(" plain failure "))
	}))
	defer plainServer.Close()
	_, err = NewClient(Config{BaseURL: plainServer.URL}).GetRequest(context.Background(), "x")
	if !errors.As(err, &apiErr) || apiErr.Message != "plain failure" {
		t.Fatalf("plain error=%+v", err)
	}
	bad := Adapt(func(context.Context, struct {
		N int `json:"n"`
	},
	) (int, error) {
		return 0, nil
	})
	if _, err := bad(context.Background(), Job{Input: map[string]any{"n": "wrong"}}); err == nil {
		t.Fatal("expected typed input error")
	}
	marshal := Adapt(func(context.Context, struct{}) (any, error) { return make(chan int), nil })
	if _, err := marshal(context.Background(), Job{}); err == nil {
		t.Fatal("expected output marshal error")
	}
	if _, err := AdaptVoid(func(context.Context, struct{}) error { return errors.New("no") })(context.Background(), Job{}); err == nil {
		t.Fatal("expected handler error")
	}
}

func TestSendMessageOptionalArgumentsAndMalformedSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, ok := body["requestId"]; ok {
			t.Errorf("unexpected request id: %+v", body)
		}
		if _, ok := body["businessKey"]; ok {
			t.Errorf("unexpected business key: %+v", body)
		}
		_, _ = w.Write([]byte("not json"))
	}))
	defer server.Close()
	_, err := NewClient(Config{BaseURL: server.URL}).SendMessage(context.Background(), "topic", "", "", nil)
	if err == nil {
		t.Fatal("expected malformed success response error")
	}
}

func TestPublishMessageSendsScopedInboxFieldsAndReceipt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/messages/approval-result" {
			t.Errorf("path=%s", r.URL.Path)
		}
		var input map[string]any
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Fatal(err)
		}
		if input["workflowId"] != "Orders" || input["messageId"] != "msg-1" || input["requestId"] != "req-1" || input["ttlSeconds"] != 60.0 {
			t.Errorf("body=%+v", input)
		}
		if _, ok := input["businessKey"]; ok {
			t.Errorf("both correlation forms supplied: %+v", input)
		}
		_, _ = w.Write([]byte(`{"messageId":"msg-1","status":"consumed","expiresAt":"2026-10-02T00:00:00Z","consumedBy":{"requestId":"req-1","executionId":"exec-1"}}`))
	}))
	defer server.Close()
	receipt, err := NewClient(Config{BaseURL: server.URL}).PublishMessage(context.Background(), " approval-result ", PublishMessageOptions{WorkflowID: " Orders ", MessageID: " msg-1 ", RequestID: " req-1 ", TTL: time.Minute}, map[string]any{"approved": true})
	if err != nil || receipt.Status != "consumed" || receipt.ConsumedBy == nil || receipt.ConsumedBy.ExecutionID != "exec-1" {
		t.Fatalf("receipt=%+v err=%v", receipt, err)
	}
}

func TestPublishMessageValidatesCorrelationAndRequiredFields(t *testing.T) {
	c := NewClient(Config{BaseURL: "http://127.0.0.1:1"})
	for _, options := range []PublishMessageOptions{{}, {WorkflowID: "w", MessageID: "m"}, {WorkflowID: "w", MessageID: "m", RequestID: "r", BusinessKey: "b"}} {
		if _, err := c.PublishMessage(context.Background(), "topic", options, map[string]any{}); err == nil {
			t.Errorf("accepted invalid options %+v", options)
		}
	}
}

func TestPublishMessageBusinessKeyAndTTLSecondsRoundUp(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["businessKey"] != "customer-7" || body["ttlSeconds"] != 2.0 {
			t.Errorf("body=%+v", body)
		}
		if _, ok := body["requestId"]; ok {
			t.Errorf("unexpected requestId: %+v", body)
		}
		_, _ = w.Write([]byte(`{"messageId":"m","status":"pending","expiresAt":"2026-10-02T00:00:00Z"}`))
	}))
	defer server.Close()
	_, err := NewClient(Config{BaseURL: server.URL}).PublishMessage(context.Background(), "approval", PublishMessageOptions{WorkflowID: "Orders", MessageID: "m", BusinessKey: "customer-7", TTL: 1500 * time.Millisecond}, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSendMessageRequestIDWithoutBusinessKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["requestId"] != "req-2" {
			t.Errorf("body=%+v", body)
		}
		if _, ok := body["businessKey"]; ok {
			t.Errorf("unexpected business key: %+v", body)
		}
		_, _ = w.Write([]byte(`{"requestId":"req-2"}`))
	}))
	defer server.Close()
	if _, err := NewClient(Config{BaseURL: server.URL}).SendMessage(context.Background(), "topic", "req-2", "", nil); err != nil {
		t.Fatal(err)
	}
}

func TestStartRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/workflows/ApprovalFlow/requests" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("X-OrqFlow-Business-Key"); got != "application-1" {
			t.Fatalf("business key = %q", got)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"requestId":"request-1","workflowId":"ApprovalFlow","status":"running"}`))
	}))
	defer server.Close()

	request, err := StartRequest(context.Background(), server.URL, "ApprovalFlow", "application-1", map[string]any{"application_id": "application-1"})
	if err != nil || request.RequestID != "request-1" || request.WorkflowID != "ApprovalFlow" {
		t.Fatalf("request = %+v, err = %v", request, err)
	}
}

func TestSendMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			BusinessKey string         `json:"businessKey"`
			Payload     map[string]any `json:"payload"`
		}
		if r.URL.Path != "/api/v1/messages/decide-application-receiver" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.BusinessKey != "application-1" || body.Payload["approved"] != true {
			t.Errorf("body = %+v, err = %v", body, err)
		}
		_, _ = w.Write([]byte(`{"requestId":"request-1","workflowId":"ApprovalFlow","status":"completed"}`))
	}))
	defer server.Close()

	request, err := SendMessage(context.Background(), server.URL, "decide-application-receiver", "", "application-1", map[string]any{"approved": true})
	if err != nil || request.RequestID != "request-1" {
		t.Fatalf("request = %+v, err = %v", request, err)
	}
}

func TestConfiguredClientReusesAuthorizationAndHTTPClient(t *testing.T) {
	seen := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = true
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/requests/request-1" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer configured-token" {
			t.Fatalf("authorization = %q", r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"requestId":"request-1","businessKey":"application-1","workflowId":"ApprovalFlow","workflowSnapshotId":"snapshot-1","status":"running","context":{"result":{"approved":true}},"revision":7,"incident":{"executionId":"execution-1","blockId":"charge","reason":"rejected"},"activeExecutions":[{"executionId":"execution-1","blockId":"approval","status":"waiting","waitingTopic":"approval-receiver"}]}`))
	}))
	defer server.Close()

	client := NewClient(Config{BaseURL: server.URL, Token: "configured-token", HTTPClient: server.Client()})
	request, err := client.GetRequest(context.Background(), "request-1")
	if err != nil || !seen || request.RequestID != "request-1" || request.WorkflowID != "ApprovalFlow" || request.BusinessKey != "application-1" || request.WorkflowSnapshotID != "snapshot-1" || request.Revision != 7 || request.Context["result"].(map[string]any)["approved"] != true || request.Incident == nil || request.Incident.Reason != "rejected" || len(request.ActiveExecutions) != 1 || request.ActiveExecutions[0].WaitingTopic != "approval-receiver" {
		t.Fatalf("request = %+v, seen = %t, err = %v", request, seen, err)
	}
}

func TestConfiguredClientReturnsTypedAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":"not_found","message":"request was not found"}}`))
	}))
	defer server.Close()

	_, err := NewClient(Config{BaseURL: server.URL}).GetRequest(context.Background(), "missing")
	var apiErr *HTTPError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound || apiErr.Code != "not_found" || apiErr.Message != "request was not found" {
		t.Fatalf("error = %#v", err)
	}
}
