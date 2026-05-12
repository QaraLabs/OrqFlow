// Package main drives the orders mini example workflow.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const approvalTopic = "approve-order-receiver-v2"

type config struct {
	API     string
	Poll    time.Duration
	Timeout time.Duration
}

type apiClient struct {
	baseURL string
	client  *http.Client
}

type httpError struct {
	Method string
	Path   string
	Status int
	Body   string
}

func (e httpError) Error() string {
	return fmt.Sprintf("%s %s failed with %d: %s", e.Method, e.Path, e.Status, e.Body)
}

type workflowCommitHash struct {
	CommitHash      string `json:"commitHash"`
	ShortCommitHash string `json:"shortCommitHash"`
}

type requestState struct {
	RequestID        string           `json:"requestId"`
	Status           string           `json:"status"`
	Revision         int64            `json:"revision"`
	ActiveExecutions []executionState `json:"activeExecutions"`
}

type executionState struct {
	ExecutionID  string `json:"executionId"`
	Status       string `json:"status"`
	WaitingTopic string `json:"waitingTopic"`
}

type topicUsage struct {
	Topic           string `json:"topic"`
	Kind            string `json:"kind"`
	Backend         string `json:"backend"`
	Deprecated      string `json:"deprecated"`
	ActiveRequests  int    `json:"activeRequests"`
	WaitingRequests int    `json:"waitingRequests"`
	SafeToRemove    bool   `json:"safeToRemove"`
}

func main() {
	if err := run(context.Background(), os.Stdout, loadConfigFromEnv()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func loadConfigFromEnv() config {
	return config{
		API:     firstEnv("http://127.0.0.1:17400", "ORQFLOW_URL", "ORQFLOW_API"),
		Poll:    secondsEnv("ORQFLOW_DEMO_POLL_SECONDS", 0.5),
		Timeout: secondsEnv("ORQFLOW_DEMO_TIMEOUT_SECONDS", 30),
	}
}

func firstEnv(fallback string, keys ...string) string {
	for _, key := range keys {
		if value := os.Getenv(key); value != "" {
			return value
		}
	}
	return fallback
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func secondsEnv(key string, fallback float64) time.Duration {
	raw := os.Getenv(key)
	if raw == "" {
		return durationFromSeconds(fallback)
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value <= 0 {
		return durationFromSeconds(fallback)
	}
	return durationFromSeconds(value)
}

func durationFromSeconds(value float64) time.Duration {
	return time.Duration(value * float64(time.Second))
}

func run(ctx context.Context, out io.Writer, cfg config) error {
	client := apiClient{
		baseURL: strings.TrimRight(cfg.API, "/"),
		client:  &http.Client{Timeout: 10 * time.Second},
	}
	fmt.Fprintf(out, "Using OrqFlow API: %s\n", client.baseURL)

	if err := client.request(ctx, http.MethodGet, "/healthz", nil, nil); err != nil {
		return err
	}
	var ready map[string]any
	if err := client.request(ctx, http.MethodGet, "/readyz", nil, &ready); err != nil {
		return err
	}
	if ready["status"] != "ready" && ready["status"] != "degraded" {
		return fmt.Errorf("runtime is not ready: %v", ready["status"])
	}
	var workflow workflowCommitHash
	if err := client.request(ctx, http.MethodGet, "/api/v1/workflow", nil, &workflow); err != nil {
		return err
	}
	fmt.Fprintf(out, "Active workflow commit: %s\n", workflow.ShortCommitHash)

	var openapi map[string]any
	if err := client.request(ctx, http.MethodGet, "/api/v1/openapi.json", nil, &openapi); err != nil {
		return err
	}
	if _, ok := openapi["paths"]; !ok {
		return errors.New("openapi document has no paths")
	}
	if err := expectValidationFailure(ctx, client); err != nil {
		return err
	}

	manual, err := createOrder(ctx, client, "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Manual request: %s\n", manual.RequestID)
	manualWaiting, err := waitFor(ctx, client, cfg, manual.RequestID, func(state requestState) bool {
		return waitingExecution(state, approvalTopic) != nil
	}, "approval receive")
	if err != nil {
		return err
	}
	approval := waitingExecution(manualWaiting, approvalTopic)
	fmt.Fprintf(out, "Approving execution: %s\n", approval.ExecutionID)
	if err := approve(ctx, client, manual.RequestID, approval.ExecutionID); err != nil {
		return err
	}
	manualDone, err := waitFor(ctx, client, cfg, manual.RequestID, func(state requestState) bool {
		return state.Status == "completed"
	}, "manual completion")
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Manual request completed at revision %d\n", manualDone.Revision)

	auto, err := createOrder(ctx, client, "")
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Auto request: %s\n", auto.RequestID)
	autoDone, err := waitFor(ctx, client, cfg, auto.RequestID, func(state requestState) bool {
		return state.Status == "completed"
	}, "auto completion")
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Auto request completed at revision %d\n", autoDone.Revision)

	cancelled, err := createOrder(ctx, client, "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	if err != nil {
		return err
	}
	var cancelResult requestState
	if err := client.request(ctx, http.MethodPost, "/api/v1/operator/requests/"+cancelled.RequestID+"/actions", map[string]any{
		"action":           "cancel",
		"expectedRevision": cancelled.Revision,
	}, &cancelResult); err != nil {
		return err
	}
	if cancelResult.Status != "cancelled" {
		return fmt.Errorf("cancel scenario returned status %q", cancelResult.Status)
	}
	fmt.Fprintf(out, "Cancelled request at revision %d\n", cancelResult.Revision)

	var search map[string]any
	if err := client.request(ctx, http.MethodGet, "/api/v1/operator/requests/search?requestSearch=aaaaaaaa&pageSize=5", nil, &search); err != nil {
		return err
	}
	if total, ok := search["total"].(float64); !ok || total < 1 {
		return fmt.Errorf("operator search did not find the manual request: %v", search["total"])
	}
	if err := client.request(ctx, http.MethodGet, "/api/v1/operator/runtime", nil, &map[string]any{}); err != nil {
		return err
	}
	if err := client.request(ctx, http.MethodGet, "/api/v1/operator/logs", nil, &[]map[string]any{}); err != nil {
		return err
	}

	var topics []topicUsage
	if err := client.request(ctx, http.MethodGet, "/api/v1/operator/topics", nil, &topics); err != nil {
		return err
	}
	fmt.Fprintln(out, "Topic usage and deprecation state:")
	foundApprovalTopic := false
	for _, topic := range topics {
		if topic.Topic == approvalTopic {
			foundApprovalTopic = true
		}
		deprecated := ""
		if topic.Deprecated != "" {
			deprecated = " deprecated=" + strconv.Quote(topic.Deprecated)
		}
		backend := ""
		if topic.Backend != "" {
			backend = " backend=" + topic.Backend
		}
		fmt.Fprintf(out, "- %s kind=%s%s active=%d waiting=%d safeToRemove=%t%s\n", topic.Topic, topic.Kind, backend, topic.ActiveRequests, topic.WaitingRequests, topic.SafeToRemove, deprecated)
	}
	if !foundApprovalTopic {
		return fmt.Errorf("topic %q was not reported by operator API", approvalTopic)
	}

	fmt.Fprintln(out, "Demo completed.")
	return nil
}

func (c apiClient) request(ctx context.Context, method, path string, payload any, target any) error {
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return httpError{Method: method, Path: path, Status: resp.StatusCode, Body: strings.TrimSpace(string(raw))}
	}
	if target == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("decode %s %s: %w", method, path, err)
	}
	return nil
}

func expectValidationFailure(ctx context.Context, client apiClient) error {
	err := client.request(ctx, http.MethodPost, "/api/v1/requests", map[string]any{
		"_reserved": true,
	}, &requestState{})
	var httpErr httpError
	if errors.As(err, &httpErr) && httpErr.Status >= 400 && httpErr.Status < 500 {
		return nil
	}
	if err == nil {
		return errors.New("reserved payload key was unexpectedly accepted")
	}
	return err
}

func createOrder(ctx context.Context, client apiClient, customerID string) (requestState, error) {
	if customerID == "" {
		customerID = "cccccccc-cccc-cccc-cccc-cccccccccccc"
	}
	var state requestState
	err := client.request(ctx, http.MethodPost, "/api/v1/requests", map[string]any{
		"customer_id": customerID,
		"items": []map[string]any{{
			"product_id": "11111111-1111-1111-1111-111111111111",
			"quantity":   2,
		}},
	}, &state)
	return state, err
}

func waitFor(ctx context.Context, client apiClient, cfg config, requestID string, predicate func(requestState) bool, label string) (requestState, error) {
	deadline := time.NewTimer(cfg.Timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(cfg.Poll)
	defer ticker.Stop()
	for {
		state, err := getRequest(ctx, client, requestID)
		if err != nil {
			return requestState{}, err
		}
		if predicate(state) {
			return state, nil
		}
		select {
		case <-ctx.Done():
			return requestState{}, ctx.Err()
		case <-deadline.C:
			return requestState{}, fmt.Errorf("timed out waiting for %s on request %s", label, requestID)
		case <-ticker.C:
		}
	}
}

func getRequest(ctx context.Context, client apiClient, requestID string) (requestState, error) {
	var state requestState
	err := client.request(ctx, http.MethodGet, "/api/v1/requests/"+requestID, nil, &state)
	return state, err
}

func waitingExecution(state requestState, topic string) *executionState {
	for index := range state.ActiveExecutions {
		execution := &state.ActiveExecutions[index]
		if execution.Status == "waiting" && execution.WaitingTopic == topic {
			return execution
		}
	}
	return nil
}

func approve(ctx context.Context, client apiClient, requestID, executionID string) error {
	return client.request(ctx, http.MethodPost, "/api/v1/requests/"+requestID+"/executions/"+executionID+"/messages/"+approvalTopic, map[string]any{
		"payload": map[string]any{
			"approved_by": "22222222-2222-2222-2222-222222222222",
			"approved":    true,
			"comment":     "approved by Go run-demo",
		},
	}, &requestState{})
}
