package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestBuildRejectsInvalidDatabaseConfiguration(t *testing.T) {
	rt, err := Build(t.Context(), config.RuntimeConfig{DatabaseURL: "postgres://[invalid", ProjectRoot: t.TempDir()})
	if err == nil || rt != nil {
		t.Fatalf("invalid database configuration accepted: %v", err)
	}
}

func TestWebDistOptionalAndDetected(t *testing.T) {
	root := t.TempDir()
	if got := webDistDir(root); got != "" {
		t.Fatalf("missing bundle: %s", got)
	}
	dir := filepath.Join(root, "apps", "web", "dist")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := webDistDir(root); got != dir {
		t.Fatalf("web directory=%s", got)
	}
}

func TestEngineAndRunnerStopOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	runner(ctx, nil, 0, 0)
	rt := &Runtime{Config: config.RuntimeConfig{Role: "engine"}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if err := rt.Serve(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestServeRunsWorkflowAndShutsDownHTTP(t *testing.T) {
	rt, _, _ := newPostgresRuntime(t)
	rt.Config.Role = "all"
	rt.Config.WorkerBusyPollInterval = time.Millisecond
	rt.Config.WorkerIdlePollInterval = 5 * time.Millisecond
	rt.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	rt.HTTPServer.Addr = "127.0.0.1:0"
	address := make(chan string, 1)
	rt.HTTPServer.BaseContext = func(listener net.Listener) context.Context { address <- listener.Addr().String(); return t.Context() }
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- rt.Serve(ctx) }()
	t.Cleanup(cancel)
	var base string
	select {
	case addr := <-address:
		base = "http://" + addr
	case <-time.After(3 * time.Second):
		t.Fatal("HTTP server did not listen")
	}
	response, err := http.Get(base + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("health status %d", response.StatusCode)
	}
	source := `{"schemaVersion":"orqflow/v1","semantics":"bpmn","name":"Lifecycle","entry":{},"blocks":[{"id":"start","kind":"start","title":"Start","input":{},"outgoing":[{"id":"edge","from":"start","to":"end"}]},{"id":"end","kind":"end","title":"Done","input":{},"endStatus":"token"}]}`
	deployTestSource(t, rt, workflow.DeploymentSource{Type: "local", Path: "lifecycle.orq.json", Content: source})
	created := createTestRequest(t, rt, "Lifecycle", map[string]any{})
	// The production runner must advance the workflow without a manual test tick.
	timeout := time.NewTimer(3 * time.Second)
	defer timeout.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	running := true
	for running {
		select {
		case <-timeout.C:
			t.Fatal("background engine did not complete request")
		case <-tick.C:
			current := getTestRequest(t, rt, created.RequestID)
			if current.Incident != nil {
				t.Fatalf("runner incident: %+v", current.Incident)
			}
			running = current.Status != workflow.RequestStatusCompleted
		}
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			t.Fatalf("shutdown error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not shut down")
	}
}
