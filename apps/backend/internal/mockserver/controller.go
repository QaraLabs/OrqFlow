package mockserver

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

type Controller struct {
	mu      sync.Mutex
	enabled bool
	server  *Server
}

func NewController(server *Server, enabled bool) *Controller {
	return &Controller{server: server, enabled: enabled}
}

func (c *Controller) Enabled() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.enabled
}

func (c *Controller) Start() error {
	c.mu.Lock()
	c.enabled = true
	c.mu.Unlock()
	if c.server == nil {
		return nil
	}
	return c.server.Start()
}

func (c *Controller) Stop(ctx context.Context) error {
	c.mu.Lock()
	c.enabled = false
	c.mu.Unlock()
	if c.server == nil {
		return nil
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = ctx
	return c.server.Shutdown(shutdownCtx)
}

func (c *Controller) Status() workflow.MockState {
	state := workflow.MockState{}
	if c.server != nil {
		state = c.server.Status()
	}
	state.Enabled = c.Enabled()
	if state.Enabled {
		client := http.Client{Timeout: 500 * time.Millisecond}
		if resp, err := client.Get("http://127.0.0.1" + state.Addr + "/healthz"); err == nil {
			state.Reachable = resp.StatusCode < 300
			_ = resp.Body.Close()
		} else {
			state.LastError = err.Error()
		}
	}
	return state
}
