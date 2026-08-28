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
}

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
	RequestID  string `json:"requestId"`
	WorkflowID string `json:"workflowId"`
	Status     string `json:"status"`
}

func StartRequest(ctx context.Context, baseURL, workflowID, businessKey string, input any) (Request, error) {
	w := New(Config{BaseURL: baseURL})
	var output Request
	path := "/api/v1/workflows/" + url.PathEscape(workflowID) + "/requests"
	err := w.requestWithHeaders(ctx, http.MethodPost, path, input, &output, map[string]string{"X-OrqFlow-Business-Key": businessKey})
	return output, err
}

func SendMessage(ctx context.Context, baseURL, topic, requestID, businessKey string, payload any) (Request, error) {
	w := New(Config{BaseURL: baseURL})
	input := map[string]any{"payload": payload}
	if requestID != "" {
		input["requestId"] = requestID
	}
	if businessKey != "" {
		input["businessKey"] = businessKey
	}
	var output Request
	err := w.request(ctx, http.MethodPost, "/api/v1/messages/"+url.PathEscape(topic), input, &output)
	return output, err
}

type Handler func(context.Context, Job) (map[string]any, error)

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
	type result struct{ err error }
	sem := make(chan struct{}, w.config.Concurrency)
	done := make(chan result, w.config.Concurrency)
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		available := cap(sem) - len(sem)
		if available == 0 {
			select {
			case <-ctx.Done():
				return nil
			case r := <-done:
				if r.err != nil {
					return r.err
				}
			}
			continue
		}
		topics := w.topics()
		if len(topics) == 0 {
			return errors.New("orqclient: no topic handlers registered")
		}
		jobs, err := w.activate(ctx, topics, available)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		for _, job := range jobs {
			sem <- struct{}{}
			wg.Add(1)
			go func(job Job) {
				defer wg.Done()
				defer func() { <-sem }()
				done <- result{err: w.process(ctx, job)}
			}(job)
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
	handler := w.handler(job.Topic)
	if handler == nil {
		ctx, cancel := finalJobContext()
		defer cancel()
		return w.release(ctx, job)
	}
	ctx, cancel := context.WithCancel(parent)
	renewDone := make(chan error, 1)
	go w.renew(ctx, job, cancel, renewDone)
	output, handlerErr := handler(ctx, job)
	cancel()
	renewErr := <-renewDone
	if parent.Err() != nil || errors.Is(handlerErr, context.Canceled) || renewErr != nil {
		finalCtx, finalCancel := finalJobContext()
		defer finalCancel()
		return w.release(finalCtx, job)
	}
	finalCtx, finalCancel := finalJobContext()
	defer finalCancel()
	if handlerErr != nil {
		return w.fail(finalCtx, job, handlerErr)
	}
	return w.complete(finalCtx, job, output)
}

func finalJobContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func (w *Worker) renew(ctx context.Context, job Job, cancel context.CancelFunc, result chan<- error) {
	duration := w.config.LeaseDuration
	if job.LeaseExpiresAt != nil {
		if remaining := time.Until(*job.LeaseExpiresAt); remaining > 0 {
			duration = remaining
		}
	}
	interval := duration / 3
	if interval <= 0 {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			result <- nil
			return
		case <-ticker.C:
			if err := w.extend(context.Background(), job, w.config.LeaseDuration); err != nil {
				cancel()
				result <- err
				return
			}
		}
	}
}

func (w *Worker) complete(ctx context.Context, job Job, output map[string]any) error {
	if output == nil {
		output = map[string]any{}
	}
	return w.request(ctx, http.MethodPost, "/api/v1/jobs/"+job.IdempotencyKey+"/complete", map[string]any{"leaseToken": job.LeaseToken, "output": output}, nil)
}

func (w *Worker) fail(ctx context.Context, job Job, err error) error {
	payload := map[string]any{"leaseToken": job.LeaseToken, "error": err.Error()}
	var businessErr BusinessError
	if errors.As(err, &businessErr) {
		payload["errorCode"] = businessErr.Code
	}
	return w.request(ctx, http.MethodPost, "/api/v1/jobs/"+job.IdempotencyKey+"/fail", payload, nil)
}

func (w *Worker) extend(ctx context.Context, job Job, duration time.Duration) error {
	return w.request(ctx, http.MethodPost, "/api/v1/jobs/"+job.IdempotencyKey+"/extend", map[string]any{"leaseToken": job.LeaseToken, "leaseDurationMs": duration.Milliseconds()}, nil)
}

func (w *Worker) release(ctx context.Context, job Job) error {
	return w.request(ctx, http.MethodPost, "/api/v1/jobs/"+job.IdempotencyKey+"/release", map[string]any{"leaseToken": job.LeaseToken}, nil)
}

func (w *Worker) request(ctx context.Context, method, path string, input, output any) error {
	return w.requestWithHeaders(ctx, method, path, input, output, nil)
}

func (w *Worker) requestWithHeaders(ctx context.Context, method, path string, input, output any, headers map[string]string) error {
	raw, err := json.Marshal(input)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, w.baseURL+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for name, value := range headers {
		if value != "" {
			req.Header.Set(name, value)
		}
	}
	if w.config.Token != "" {
		req.Header.Set("Authorization", "Bearer "+w.config.Token)
	}
	response, err := w.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4<<10))
		return fmt.Errorf("orqclient: %s: %s", response.Status, strings.TrimSpace(string(body)))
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
