package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type config struct {
	API      string
	Workflow string
	Poll     time.Duration
	Timeout  time.Duration
}

type workflowCommitHash struct {
	CommitHash      string `json:"commitHash"`
	ShortCommitHash string `json:"shortCommitHash"`
}

type requestState struct {
	RequestID        string           `json:"requestId"`
	WorkflowCommit   string           `json:"workflowCommitHash"`
	Status           string           `json:"status"`
	ActiveExecutions []executionState `json:"activeExecutions"`
}

type executionState struct {
	ExecutionID  string `json:"executionId"`
	BlockID      string `json:"blockId"`
	Status       string `json:"status"`
	WaitingTopic string `json:"waitingTopic"`
}

type client struct {
	base string
	http *http.Client
}

const markerPrefix = "// version-demo-source:"

func main() {
	cfg := config{}
	flag.StringVar(&cfg.API, "api", getenv("ORQFLOW_DEMO_API", "http://127.0.0.1:17400"), "OrqFlow API base URL")
	flag.StringVar(&cfg.Workflow, "workflow", getenv("ORQFLOW_DEMO_WORKFLOW", "workflow.orq"), "local workflow source file to update")
	flag.DurationVar(&cfg.Poll, "poll", 500*time.Millisecond, "poll interval")
	flag.DurationVar(&cfg.Timeout, "timeout", 20*time.Second, "demo timeout")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout)
	defer cancel()

	if err := run(ctx, os.Stdout, cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out io.Writer, cfg config) error {
	api := client{base: strings.TrimRight(cfg.API, "/"), http: http.DefaultClient}
	initial, err := api.workflow(ctx)
	if err != nil {
		return err
	}
	first, err := api.createRequest(ctx, demoPayload("cust_version_demo_old"))
	if err != nil {
		return err
	}
	first, waiting, err := waitForWaiting(ctx, api, first.RequestID, cfg.Poll)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "First request %s pinned to %s and waiting on %s at %s\n", first.RequestID, shortCommit(first.WorkflowCommit), waiting.WaitingTopic, waiting.BlockID)

	if err := updateWorkflowSource(cfg.Workflow, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	nextVersion, err := waitForCommitChange(ctx, api, initial.CommitHash, cfg.Poll)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Active workflow updated from %s to %s\n", shortCommit(initial.CommitHash), shortCommit(nextVersion.CommitHash))

	second, err := api.createRequest(ctx, demoPayload("cust_version_demo_new"))
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Second request %s pinned to %s\n", second.RequestID, shortCommit(second.WorkflowCommit))
	fmt.Fprintln(out, "Open http://localhost:5173 to compare both workflow commits.")
	return nil
}

func demoPayload(customerID string) map[string]any {
	return map[string]any{
		"customer_id": customerID,
		"items": []map[string]any{{
			"product_id": "prod_version_demo",
			"quantity":   1,
		}},
	}
}

func (c client) workflow(ctx context.Context) (workflowCommitHash, error) {
	var version workflowCommitHash
	if err := c.do(ctx, http.MethodGet, "/api/v1/workflow", nil, &version); err != nil {
		return workflowCommitHash{}, err
	}
	return version, nil
}

func (c client) createRequest(ctx context.Context, payload map[string]any) (requestState, error) {
	var request requestState
	if err := c.do(ctx, http.MethodPost, "/api/v1/requests", payload, &request); err != nil {
		return requestState{}, err
	}
	return request, nil
}

func (c client) request(ctx context.Context, requestID string) (requestState, error) {
	var request requestState
	if err := c.do(ctx, http.MethodGet, "/api/v1/requests/"+requestID, nil, &request); err != nil {
		return requestState{}, err
	}
	return request, nil
}

func (c client) do(ctx context.Context, method, path string, input any, output any) error {
	var body io.Reader
	if input != nil {
		raw, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("%s %s returned %s: %s", method, path, resp.Status, strings.TrimSpace(string(raw)))
	}
	return json.NewDecoder(resp.Body).Decode(output)
}

func waitForWaiting(ctx context.Context, api client, requestID string, poll time.Duration) (requestState, executionState, error) {
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		request, err := api.request(ctx, requestID)
		if err != nil {
			return requestState{}, executionState{}, err
		}
		for _, execution := range request.ActiveExecutions {
			if execution.Status == "waiting" && execution.WaitingTopic != "" {
				return request, execution, nil
			}
		}
		select {
		case <-ctx.Done():
			return requestState{}, executionState{}, ctx.Err()
		case <-ticker.C:
		}
	}
}

func waitForCommitChange(ctx context.Context, api client, previous string, poll time.Duration) (workflowCommitHash, error) {
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		version, err := api.workflow(ctx)
		if err != nil {
			return workflowCommitHash{}, err
		}
		if version.CommitHash != "" && version.CommitHash != previous {
			return version, nil
		}
		select {
		case <-ctx.Done():
			return workflowCommitHash{}, ctx.Err()
		case <-ticker.C:
		}
	}
}

func shortCommit(commitHash string) string {
	if strings.HasPrefix(commitHash, "local:") {
		return commitHash[:min(len(commitHash), len("local:")+8)]
	}
	if strings.HasPrefix(commitHash, "graph:") {
		return commitHash[:min(len(commitHash), len("graph:")+8)]
	}
	return commitHash[:min(len(commitHash), 8)]
}

func updateWorkflowSource(path string, stamp string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(raw), "\n")
	out := make([]string, 0, len(lines)+1)
	out = append(out, markerPrefix+" "+stamp)
	for _, line := range lines {
		if strings.HasPrefix(line, markerPrefix) {
			continue
		}
		out = append(out, line)
	}
	updated := strings.Join(out, "\n")
	if strings.TrimSpace(updated) == strings.TrimSpace(string(raw)) {
		return errors.New("workflow source marker did not change")
	}
	return os.WriteFile(path, []byte(updated), 0o644)
}

func getenv(key string, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
