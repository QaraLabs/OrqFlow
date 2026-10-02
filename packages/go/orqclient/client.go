// Package orqclient is a small pull worker client for the OrqFlow jobs API.
package orqclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Config struct {
	BaseURL        string
	WorkerID       string
	Token          string
	Concurrency    int
	LeaseDuration  time.Duration
	RequestTimeout time.Duration
	HTTPClient     *http.Client
	Observer       LifecycleObserver
}

// LifecycleEvent reports a worker transition without job data, credentials, or lease tokens.
type LifecycleEvent struct {
	Type           string
	WorkerID       string
	Topic          string
	IdempotencyKey string
	Attempt        int
	Duration       time.Duration
	ErrorCode      string
	HTTPStatus     int
}

// LifecycleObserver receives best-effort worker lifecycle notifications.
type LifecycleObserver func(LifecycleEvent)

type Job struct {
	IdempotencyKey string         `json:"idempotencyKey"`
	RequestID      string         `json:"requestId"`
	ExecutionID    string         `json:"executionId"`
	BlockID        string         `json:"blockId"`
	Topic          string         `json:"topic"`
	Input          map[string]any `json:"input"`
	Status         string         `json:"status"`
	Response       map[string]any `json:"response,omitempty"`
	Error          string         `json:"error,omitempty"`
	WorkerID       string         `json:"workerId,omitempty"`
	LeaseToken     string         `json:"leaseToken,omitempty"`
	LeaseExpiresAt *time.Time     `json:"leaseExpiresAt,omitempty"`
	Attempt        int            `json:"attempt"`
	AvailableAt    time.Time      `json:"availableAt"`
	CreatedAt      time.Time      `json:"createdAt"`
	UpdatedAt      time.Time      `json:"updatedAt"`
}

type Request struct {
	RequestID          string         `json:"requestId"`
	BusinessKey        string         `json:"businessKey,omitempty"`
	WorkflowID         string         `json:"workflowId"`
	WorkflowSnapshotID string         `json:"workflowSnapshotId,omitempty"`
	Status             string         `json:"status"`
	Context            map[string]any `json:"context,omitempty"`
	Revision           int64          `json:"revision"`
	Incident           *Incident      `json:"incident,omitempty"`
	ActiveExecutions   []Execution    `json:"activeExecutions,omitempty"`
}

// MessageReceipt is the durable inbox result returned by PublishMessage.
type MessageReceipt struct {
	MessageID  string           `json:"messageId"`
	Status     string           `json:"status"`
	ExpiresAt  time.Time        `json:"expiresAt"`
	ConsumedBy *MessageConsumer `json:"consumedBy,omitempty"`
}

// MessageConsumer identifies the execution that consumed a published message.
type MessageConsumer struct {
	RequestID   string `json:"requestId"`
	ExecutionID string `json:"executionId"`
}

// PublishMessageOptions describes durable message correlation and expiry.
type PublishMessageOptions struct {
	WorkflowID  string
	MessageID   string
	RequestID   string
	BusinessKey string
	TTL         time.Duration
}

type Execution struct {
	ExecutionID  string `json:"executionId"`
	BlockID      string `json:"blockId"`
	Status       string `json:"status"`
	WaitingTopic string `json:"waitingTopic,omitempty"`
}

type Incident struct {
	ExecutionID string    `json:"executionId"`
	BlockID     string    `json:"blockId"`
	Reason      string    `json:"reason"`
	CreatedAt   time.Time `json:"createdAt"`
}

// HTTPError describes a non-successful response from the OrqFlow API.
type HTTPError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *HTTPError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("orqclient: %s: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("orqclient: HTTP %d: %s", e.StatusCode, e.Message)
}

// Client is a reusable, configured client for workflow request APIs.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

func NewClient(config Config) *Client {
	httpClient := config.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{baseURL: strings.TrimRight(config.BaseURL, "/"), token: config.Token, http: httpClient}
}

func (c *Client) StartRequest(ctx context.Context, workflowID, businessKey string, input any) (Request, error) {
	path := "/api/v1/workflows/" + url.PathEscape(workflowID) + "/requests"
	var output Request
	err := c.request(ctx, http.MethodPost, path, input, &output, map[string]string{"X-OrqFlow-Business-Key": businessKey})
	return output, err
}

func (c *Client) SendMessage(ctx context.Context, topic, requestID, businessKey string, payload any) (Request, error) {
	input := map[string]any{"payload": payload}
	if requestID != "" {
		input["requestId"] = requestID
	}
	if businessKey != "" {
		input["businessKey"] = businessKey
	}
	var output Request
	err := c.request(ctx, http.MethodPost, "/api/v1/messages/"+url.PathEscape(topic), input, &output, nil)
	return output, err
}

// PublishMessage stores a durable inbox message and returns its receipt. Exactly one of
// RequestID and BusinessKey must be set. A non-positive TTL selects the server default.
func (c *Client) PublishMessage(ctx context.Context, topic string, options PublishMessageOptions, payload any) (MessageReceipt, error) {
	options.WorkflowID, options.MessageID = strings.TrimSpace(options.WorkflowID), strings.TrimSpace(options.MessageID)
	options.RequestID, options.BusinessKey, topic = strings.TrimSpace(options.RequestID), strings.TrimSpace(options.BusinessKey), strings.TrimSpace(topic)
	if options.WorkflowID == "" || options.MessageID == "" || topic == "" {
		return MessageReceipt{}, errors.New("orqclient: workflow ID, topic, and message ID are required")
	}
	if (options.RequestID == "") == (options.BusinessKey == "") {
		return MessageReceipt{}, errors.New("orqclient: exactly one of request ID and business key is required")
	}
	input := map[string]any{"workflowId": options.WorkflowID, "messageId": options.MessageID, "payload": payload}
	if options.RequestID != "" {
		input["requestId"] = options.RequestID
	}
	if options.BusinessKey != "" {
		input["businessKey"] = options.BusinessKey
	}
	if options.TTL > 0 {
		seconds := int64(options.TTL / time.Second)
		if options.TTL%time.Second != 0 {
			seconds++
		}
		input["ttlSeconds"] = seconds
	}
	var output MessageReceipt
	err := c.request(ctx, http.MethodPost, "/api/v1/messages/"+url.PathEscape(topic), input, &output, nil)
	return output, err
}

func (c *Client) GetRequest(ctx context.Context, requestID string) (Request, error) {
	var output Request
	err := c.request(ctx, http.MethodGet, "/api/v1/requests/"+url.PathEscape(requestID), nil, &output, nil)
	return output, err
}

// StartRequest uses the default HTTP client and no authorization token.
func StartRequest(ctx context.Context, baseURL, workflowID, businessKey string, input any) (Request, error) {
	return NewClient(Config{BaseURL: baseURL}).StartRequest(ctx, workflowID, businessKey, input)
}

func SendMessage(ctx context.Context, baseURL, topic, requestID, businessKey string, payload any) (Request, error) {
	return NewClient(Config{BaseURL: baseURL}).SendMessage(ctx, topic, requestID, businessKey, payload)
}

type Handler func(context.Context, Job) (map[string]any, error)

type jobContextKey struct{}

// JobFromContext returns the leased job currently being processed by a worker.
// Handlers can use its idempotency key when calling downstream services.
func JobFromContext(ctx context.Context) (Job, bool) {
	job, ok := ctx.Value(jobContextKey{}).(Job)
	return job, ok
}

type BusinessError struct {
	Code    string
	Message string
}

func (e BusinessError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return e.Code
}

type Worker struct {
	config   Config
	client   *http.Client
	baseURL  string
	mu       sync.RWMutex
	handlers map[string]Handler
}

func New(config Config) *Worker {
	if config.Concurrency < 1 {
		config.Concurrency = 1
	}
	if config.LeaseDuration <= 0 {
		config.LeaseDuration = 30 * time.Second
	}
	if config.RequestTimeout <= 0 {
		config.RequestTimeout = 20 * time.Second
	}
	client := config.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	return &Worker{config: config, client: client, baseURL: strings.TrimRight(config.BaseURL, "/"), handlers: make(map[string]Handler)}
}

func (w *Worker) Handle(topic string, handler Handler) {
	if strings.TrimSpace(topic) == "" || handler == nil {
		panic("orqclient: topic and handler are required")
	}
	w.mu.Lock()
	w.handlers[topic] = handler
	w.mu.Unlock()
}

func (w *Worker) Complete(ctx context.Context, job Job, output map[string]any) error {
	return w.complete(ctx, job, output)
}

func (w *Worker) Fail(ctx context.Context, job Job, err error) error {
	if err == nil {
		err = errors.New("job failed")
	}
	return w.fail(ctx, job, err)
}

func (w *Worker) Extend(ctx context.Context, job Job, duration time.Duration) error {
	return w.extend(ctx, job, duration)
}

func (w *Worker) Release(ctx context.Context, job Job) error { return w.release(ctx, job) }

func (w *Worker) Run(ctx context.Context) error {
	if w.baseURL == "" || strings.TrimSpace(w.config.WorkerID) == "" {
		return errors.New("orqclient: BaseURL and WorkerID are required")
	}
	type workerResult struct{ err error }
	type activationResult struct {
		jobs []Job
		err  error
	}
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	parentDone := ctx.Done()

	done := make(chan workerResult, w.config.Concurrency)
	var activateResult <-chan activationResult
	var cancelActivation context.CancelFunc
	outstanding := 0
	stopping := false
	var runErr error
	stop := func(err error) {
		if stopping {
			return
		}
		stopping = true
		parentDone = nil
		runErr = err
		cancelRun()
		if cancelActivation != nil {
			cancelActivation()
		}
	}
	startActivation := func(topics []string, maxJobs int) {
		activateCtx, cancel := context.WithCancel(runCtx)
		cancelActivation = cancel
		result := make(chan activationResult, 1)
		activateResult = result
		go func() {
			jobs, err := w.activate(activateCtx, topics, maxJobs)
			result <- activationResult{jobs: jobs, err: err}
		}()
	}

	for {
		if ctx.Err() != nil && !stopping {
			stop(nil)
		}
		if !stopping && activateResult == nil && outstanding < w.config.Concurrency {
			topics := w.topics()
			if len(topics) == 0 {
				stop(errors.New("orqclient: no topic handlers registered"))
			} else {
				startActivation(topics, w.config.Concurrency-outstanding)
			}
		}
		if stopping && outstanding == 0 && activateResult == nil {
			return runErr
		}

		select {
		case <-parentDone:
			stop(nil)
		case activated := <-activateResult:
			activateResult = nil
			cancelActivation()
			cancelActivation = nil
			if activated.err != nil {
				if !stopping && ctx.Err() == nil {
					stop(activated.err)
				}
				continue
			}
			if stopping || ctx.Err() != nil {
				for _, job := range activated.jobs {
					finalCtx, finalCancel := finalJobContext()
					_ = w.release(finalCtx, job)
					finalCancel()
				}
				continue
			}
			available := w.config.Concurrency - outstanding
			for i, job := range activated.jobs {
				if i >= available {
					finalCtx, finalCancel := finalJobContext()
					_ = w.release(finalCtx, job)
					finalCancel()
					continue
				}
				outstanding++
				go func(job Job) { done <- workerResult{err: w.process(runCtx, job)} }(job)
			}
		case finished := <-done:
			outstanding--
			if finished.err != nil && !stopping {
				stop(finished.err)
			}
		}
	}
}

func (w *Worker) topics() []string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	topics := make([]string, 0, len(w.handlers))
	for topic := range w.handlers {
		topics = append(topics, topic)
	}
	return topics
}

func (w *Worker) handler(topic string) Handler {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.handlers[topic]
}

func (w *Worker) activate(ctx context.Context, topics []string, maxJobs int) ([]Job, error) {
	request := struct {
		WorkerID       string   `json:"workerId"`
		Topics         []string `json:"topics"`
		MaxJobs        int      `json:"maxJobs"`
		LeaseDuration  int64    `json:"leaseDurationMs"`
		RequestTimeout int64    `json:"requestTimeoutMs"`
	}{w.config.WorkerID, topics, maxJobs, w.config.LeaseDuration.Milliseconds(), w.config.RequestTimeout.Milliseconds()}
	var jobs []Job
	if err := w.request(ctx, http.MethodPost, "/api/v1/jobs/activate", request, &jobs); err != nil {
		return nil, err
	}
	return jobs, nil
}

func (w *Worker) process(parent context.Context, job Job) error {
	started := time.Now()
	w.observe(LifecycleEvent{Type: "job_started", Topic: job.Topic, IdempotencyKey: job.IdempotencyKey, Attempt: job.Attempt})
	handler := w.handler(job.Topic)
	if handler == nil {
		ctx, cancel := finalJobContext()
		defer cancel()
		err := w.release(ctx, job)
		w.observe(w.event("job_released", job, started, err))
		return err
	}
	ctx, cancel := context.WithCancel(parent)
	ctx = context.WithValue(ctx, jobContextKey{}, job)
	renewDone := make(chan error, 1)
	go w.renew(ctx, job, cancel, renewDone)
	output, handlerErr := handler(ctx, job)
	cancel()
	renewErr := <-renewDone
	if parent.Err() != nil || errors.Is(handlerErr, context.Canceled) || renewErr != nil {
		finalCtx, finalCancel := finalJobContext()
		defer finalCancel()
		err := w.release(finalCtx, job)
		w.observe(w.event("job_released", job, started, err))
		return err
	}
	finalCtx, finalCancel := finalJobContext()
	defer finalCancel()
	if handlerErr != nil {
		err := w.fail(finalCtx, job, handlerErr)
		w.observe(w.event("job_failed", job, started, err))
		return err
	}
	err := w.complete(finalCtx, job, output)
	w.observe(w.event("job_completed", job, started, err))
	return err
}

func (w *Worker) event(kind string, job Job, started time.Time, err error) LifecycleEvent {
	e := LifecycleEvent{Type: kind, WorkerID: w.config.WorkerID, Topic: job.Topic, IdempotencyKey: job.IdempotencyKey, Attempt: job.Attempt, Duration: time.Since(started)}
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		e.HTTPStatus = httpErr.StatusCode
		e.ErrorCode = httpErr.Code
	}
	return e
}

func (w *Worker) observe(event LifecycleEvent) {
	if w.config.Observer != nil {
		event.WorkerID = w.config.WorkerID
		w.config.Observer(event)
	}
}

func finalJobContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func (w *Worker) renew(ctx context.Context, job Job, cancel context.CancelFunc, result chan<- error) {
	leaseExpiresAt := job.LeaseExpiresAt
	if leaseExpiresAt == nil {
		expires := time.Now().Add(w.config.LeaseDuration)
		leaseExpiresAt = &expires
	}
	timer := time.NewTimer(renewalInterval(time.Until(*leaseExpiresAt)))
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			result <- nil
			return
		case <-timer.C:
			renewalStarted := time.Now()
			requestTimeout := renewalRequestTimeout(w.config.RequestTimeout, time.Until(*leaseExpiresAt))
			if requestTimeout <= 0 {
				err := errors.New("orqclient: lease expired before renewal could start")
				cancel()
				w.observe(w.event("lease_renewal_failed", job, renewalStarted, err))
				result <- err
				return
			}
			renewCtx, renewCancel := context.WithTimeout(ctx, requestTimeout)
			newExpiry, err := w.extendLease(renewCtx, job, w.config.LeaseDuration)
			renewCancel()
			if err != nil {
				cancel()
				w.observe(w.event("lease_renewal_failed", job, time.Now(), err))
				result <- err
				return
			}
			if newExpiry == nil {
				// The request start is a conservative baseline: network and server
				// time spent renewing already consume the new lease budget.
				expires := renewalStarted.Add(w.config.LeaseDuration)
				newExpiry = &expires
			}
			if !newExpiry.After(time.Now()) {
				err := errors.New("orqclient: renewed lease is already expired")
				cancel()
				w.observe(w.event("lease_renewal_failed", job, renewalStarted, err))
				result <- err
				return
			}
			leaseExpiresAt = newExpiry
			w.observe(w.event("lease_renewed", job, time.Now(), nil))
			timer.Reset(renewalInterval(time.Until(*leaseExpiresAt)))
		}
	}
}

func renewalInterval(remaining time.Duration) time.Duration {
	interval := remaining / 3
	if interval <= 0 {
		return time.Millisecond
	}
	return interval
}

func renewalRequestTimeout(requestTimeout, remaining time.Duration) time.Duration {
	if remaining <= 0 {
		return 0
	}
	margin := remaining / 10
	if margin <= 0 {
		margin = time.Nanosecond
	}
	leaseBudget := remaining - margin
	if requestTimeout <= 0 || requestTimeout > leaseBudget {
		return leaseBudget
	}
	return requestTimeout
}

func (w *Worker) complete(ctx context.Context, job Job, output map[string]any) error {
	if output == nil {
		output = map[string]any{}
	}
	return w.request(ctx, http.MethodPost, "/api/v1/jobs/"+job.IdempotencyKey+"/complete", map[string]any{"leaseToken": job.LeaseToken, "output": output}, nil)
}

func (w *Worker) fail(ctx context.Context, job Job, err error) error {
	var pointerBusinessErr *BusinessError
	if errors.As(err, &pointerBusinessErr) && pointerBusinessErr == nil {
		err = errors.New("job failed")
	}
	payload := map[string]any{"leaseToken": job.LeaseToken, "error": err.Error()}
	var businessErr *BusinessError
	if errors.As(err, &businessErr) && businessErr != nil {
		payload["errorCode"] = businessErr.Code
	} else {
		var value BusinessError
		if errors.As(err, &value) {
			payload["errorCode"] = value.Code
		}
	}
	return w.request(ctx, http.MethodPost, "/api/v1/jobs/"+job.IdempotencyKey+"/fail", payload, nil)
}

func (w *Worker) extend(ctx context.Context, job Job, duration time.Duration) error {
	_, err := w.extendLease(ctx, job, duration)
	return err
}

func (w *Worker) extendLease(ctx context.Context, job Job, duration time.Duration) (*time.Time, error) {
	var result Job
	err := w.request(ctx, http.MethodPost, "/api/v1/jobs/"+job.IdempotencyKey+"/extend", map[string]any{"leaseToken": job.LeaseToken, "leaseDurationMs": duration.Milliseconds()}, &result)
	return result.LeaseExpiresAt, err
}

func (w *Worker) release(ctx context.Context, job Job) error {
	return w.request(ctx, http.MethodPost, "/api/v1/jobs/"+job.IdempotencyKey+"/release", map[string]any{"leaseToken": job.LeaseToken}, nil)
}

func (w *Worker) request(ctx context.Context, method, path string, input, output any) error {
	return w.requestWithHeaders(ctx, method, path, input, output, nil)
}

func (w *Worker) requestWithHeaders(ctx context.Context, method, path string, input, output any, headers map[string]string) error {
	return (&Client{baseURL: w.baseURL, token: w.config.Token, http: w.client}).request(ctx, method, path, input, output, headers)
}

func (c *Client) request(ctx context.Context, method, path string, input, output any, headers map[string]string) error {
	if c.baseURL == "" {
		return errors.New("orqclient: BaseURL is required")
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for name, value := range headers {
		if value != "" {
			req.Header.Set(name, value)
		}
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	response, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4<<10))
		var apiError struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		message := strings.TrimSpace(string(body))
		if json.Unmarshal(body, &apiError) == nil && (apiError.Error.Code != "" || apiError.Error.Message != "") {
			return &HTTPError{StatusCode: response.StatusCode, Code: apiError.Error.Code, Message: apiError.Error.Message}
		}
		return &HTTPError{StatusCode: response.StatusCode, Message: message}
	}
	if output == nil {
		return nil
	}
	return json.NewDecoder(response.Body).Decode(output)
}

func Adapt[Input, Output any](handler func(context.Context, Input) (Output, error)) Handler {
	return func(ctx context.Context, job Job) (map[string]any, error) {
		raw, err := json.Marshal(job.Input)
		if err != nil {
			return nil, err
		}
		var input Input
		if err := json.Unmarshal(raw, &input); err != nil {
			return nil, fmt.Errorf("decode job input: %w", err)
		}
		output, err := handler(ctx, input)
		if err != nil {
			return nil, err
		}
		raw, err = json.Marshal(output)
		if err != nil {
			return nil, err
		}
		var result map[string]any
		if err := json.Unmarshal(raw, &result); err != nil {
			return nil, fmt.Errorf("encode job output: %w", err)
		}
		return result, nil
	}
}

func AdaptVoid[Input any](handler func(context.Context, Input) error) Handler {
	return func(ctx context.Context, job Job) (map[string]any, error) {
		raw, err := json.Marshal(job.Input)
		if err != nil {
			return nil, err
		}
		var input Input
		if err := json.Unmarshal(raw, &input); err != nil {
			return nil, fmt.Errorf("decode job input: %w", err)
		}
		return map[string]any{}, handler(ctx, input)
	}
}
