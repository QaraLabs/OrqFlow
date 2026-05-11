package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

type HTTPServiceExecutor struct {
	baseURL    string
	httpClient *http.Client
}

func NewHTTPServiceExecutor(baseURL string) HTTPServiceExecutor {
	return HTTPServiceExecutor{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (e HTTPServiceExecutor) Execute(ctx context.Context, _ workflow.WorkflowSnapshot, request workflow.Request, execution workflow.ExecutionState, block workflow.BlockSpec) (map[string]any, error) {
	if e.baseURL == "" {
		return nil, fmt.Errorf("ORQFLOW_BACKEND_URL is required for service task execution")
	}
	payload := map[string]any{
		"requestId":   request.RequestID,
		"executionId": execution.ExecutionID,
		"blockId":     block.ID,
		"topic":       block.Topic,
		"context":     request.Context,
		"input":       request.Context,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.baseURL+"/services/"+block.Topic, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", request.RequestID+":"+execution.ExecutionID+":"+block.ID)
	req.Header.Set("X-Request-ID", request.RequestID)
	resp, err := e.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(resp.Body)
		body := strings.TrimSpace(string(raw))
		if declared, ok := workflow.MatchBlockError(block, body); ok {
			return nil, fmt.Errorf("%s.%s", block.Title, declared.Name)
		}
		return nil, fmt.Errorf("service %s returned %s", block.Topic, resp.Status)
	}
	if resp.StatusCode == http.StatusNoContent {
		return map[string]any{}, nil
	}
	var result struct {
		Output map[string]any `json:"output"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	if result.Output == nil {
		return map[string]any{}, nil
	}
	return result.Output, nil
}

func (e HTTPServiceExecutor) Topics(definition workflow.WorkflowDefinition) []string {
	topics := make([]string, 0)
	for _, block := range definition.Blocks {
		if block.Kind == workflow.BlockKindService {
			topics = append(topics, block.Topic)
		}
	}
	return topics
}
