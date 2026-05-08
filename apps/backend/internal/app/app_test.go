package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBuildCreatesRuntimeFromLocalConfig(t *testing.T) {
	runtime := buildTestRuntime(t)
	defer func() {
		if err := runtime.Store.Close(); err != nil {
			t.Fatal(err)
		}
	}()
	if runtime.Service == nil || runtime.HTTPServer == nil {
		t.Fatalf("unexpected runtime: %+v", runtime)
	}
	version, err := runtime.Service.ActiveWorkflow(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if version.Version != "v1.0.0" {
		t.Fatalf("unexpected active workflow version: %+v", version)
	}
}

func TestServeStopsOnContextCancellation(t *testing.T) {
	runtime := buildTestRuntime(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runtime.Serve(ctx)
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			t.Fatalf("unexpected serve error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("serve did not stop after context cancellation")
	}
	if err := runtime.Store.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRefreshWorkflowSourcePublishesChangedContract(t *testing.T) {
	runtime := buildTestRuntime(t)
	defer func() {
		if err := runtime.Store.Close(); err != nil {
			t.Fatal(err)
		}
	}()

	raw, err := os.ReadFile(runtime.Config.WorkflowSource)
	if err != nil {
		t.Fatal(err)
	}
	updated := append([]byte("// version demo source update\n"), raw...)
	if err := os.WriteFile(runtime.Config.WorkflowSource, updated, 0o644); err != nil {
		t.Fatal(err)
	}

	refreshWorkflowSource(context.Background(), runtime.Service, runtime.Config.WorkflowSource, runtime.Logger)
	version, err := runtime.Service.ActiveWorkflow(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if version.Version != "v1.0.0-2" {
		t.Fatalf("expected refreshed workflow revision, got %q", version.Version)
	}
}

func buildTestRuntime(t *testing.T) *Runtime {
	t.Helper()
	dir := t.TempDir()
	prepareMigrations(t, dir)
	writeWorkflow(t, filepath.Join(dir, "workflow.orq"))
	chdir(t, dir)
	t.Setenv("ORQFLOW_STORAGE_DRIVER", "sqlite")
	t.Setenv("ORQFLOW_SQLITE_PATH", filepath.Join(dir, ".orqflow", "test.sqlite"))
	t.Setenv("ORQFLOW_HTTP_ADDR", "127.0.0.1:0")
	t.Setenv("ORQFLOW_MOCK_ENABLED", "false")
	t.Setenv("ORQFLOW_WATCH_INTERVAL", "10ms")
	t.Setenv("ORQFLOW_RUNTIME_INTERVAL", "10ms")

	runtime, err := Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if runtime.Config.ProjectRoot != dir {
		t.Fatalf("unexpected runtime: %+v", runtime)
	}
	return runtime
}

func TestParseLogLevel(t *testing.T) {
	if got := parseLogLevel("debug"); got != slog.LevelDebug {
		t.Fatalf("unexpected debug level: %v", got)
	}
	if got := parseLogLevel("not-a-level"); got != slog.LevelInfo {
		t.Fatalf("invalid level should default to info, got %v", got)
	}
}

func prepareMigrations(t *testing.T, dir string) {
	t.Helper()
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "apps", "backend", "db", "migrations", "sqlite", "001_init.sql"))
	if err != nil {
		t.Fatal(err)
	}
	targetDir := filepath.Join(dir, "apps", "backend", "db", "migrations", "sqlite")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(targetDir, "001_init.sql"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeWorkflow(t *testing.T, path string) {
	t.Helper()
	raw := []byte(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo/ordersv1;ordersv1";
option sdk = "go";

command CreateOrder {
  customer_id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
  returns CreateOrder;
}

flow CreateOrderFlow {
  receive CreateOrderReceiver;
  returns start.output;
}
`)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(previous); err != nil {
			t.Fatal(err)
		}
	})
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		next := filepath.Dir(dir)
		if next == dir {
			t.Fatal("could not find repo root")
		}
		dir = next
	}
}
