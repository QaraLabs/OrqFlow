package mockserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

type Server struct {
	addr      string
	server    *http.Server
	handler   http.Handler
	loader    func() (workflow.WorkflowSnapshot, error)
	mu        sync.Mutex
	running   bool
	lastError string
}

func New(addr string, loader func() (workflow.WorkflowSnapshot, error)) *Server {
	mux := http.NewServeMux()
	s := &Server{addr: addr, loader: loader}
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/topics/", s.handleTopic)
	s.handler = mux
	s.server = &http.Server{Addr: addr, Handler: mux}
	return s
}

func (s *Server) Start() error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil
	}
	s.running = true
	s.lastError = ""
	s.server = &http.Server{Addr: s.addr, Handler: s.handler}
	s.mu.Unlock()
	var (
		listener net.Listener
		err      error
	)
	for range 10 {
		listener, err = net.Listen("tcp", s.addr)
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		s.mu.Lock()
		s.running = false
		s.lastError = err.Error()
		s.mu.Unlock()
		return err
	}
	go func() {
		err := s.server.Serve(listener)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.running = false
		if err != nil && err != http.ErrServerClosed {
			s.lastError = err.Error()
		}
	}()
	return nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()
	return s.server.Shutdown(ctx)
}

func (s *Server) Status() workflow.MockState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return workflow.MockState{Addr: s.addr, Running: s.running, LastError: s.lastError}
}

func (s *Server) handleTopic(w http.ResponseWriter, r *http.Request) {
	version, err := s.loader()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	topic := strings.TrimPrefix(r.URL.Path, "/topics/")
	allowed := false
	for _, block := range version.Definition.Blocks {
		if block.Kind == "service" && block.Topic == topic {
			allowed = true
			break
		}
	}
	if !allowed {
		http.Error(w, "unknown topic", http.StatusNotFound)
		return
	}
	response := map[string]any{"mutations": map[string]any{"service.lastTopic": topic, "service.lastHandledAt": r.Header.Get("X-Request-ID")}}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

type HTTPExecutor struct {
	addr    string
	enabled func() bool
}

func NewHTTPExecutor(addr string, enabled func() bool) HTTPExecutor {
	return HTTPExecutor{addr: addr, enabled: enabled}
}

func (e HTTPExecutor) Execute(ctx context.Context, _ workflow.WorkflowSnapshot, request workflow.Request, execution workflow.ExecutionState, block workflow.BlockSpec) (map[string]any, error) {
	if e.enabled != nil && !e.enabled() {
		return nil, fmt.Errorf("mock integration is disabled")
	}
	payload := map[string]any{
		"requestId":   request.RequestID,
		"executionId": execution.ExecutionID,
		"blockId":     block.ID,
		"topic":       block.Topic,
		"context":     request.Context,
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://127.0.0.1%s/topics/%s", e.addr, block.Topic), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-ID", request.RequestID)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("mock server returned %s", resp.Status)
	}
	var result struct {
		Mutations map[string]any `json:"mutations"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return result.Mutations, nil
}

func (e HTTPExecutor) Topics(definition workflow.WorkflowDefinition) []string {
	topics := make([]string, 0)
	for _, block := range definition.Blocks {
		if block.Kind == "service" {
			topics = append(topics, block.Topic)
		}
	}
	return topics
}
