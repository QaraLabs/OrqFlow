package app

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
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
	snapshot, err := runtime.Service.ActiveWorkflow(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.CommitHash == "" || snapshot.ShortCommitHash == "" {
		t.Fatalf("unexpected active workflow snapshot: %+v", snapshot)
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
	updated := append([]byte("// commit demo source update\n"), raw...)
	if err := os.WriteFile(runtime.Config.WorkflowSource, updated, 0o644); err != nil {
		t.Fatal(err)
	}

	refreshWorkflowSource(context.Background(), runtime.Service, runtime.Config.WorkflowSource, runtime.Logger)
	snapshot, err := runtime.Service.ActiveWorkflow(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.SourceContract == string(raw) {
		t.Fatalf("expected refreshed workflow source to change")
	}
}

func buildTestRuntime(t *testing.T) *Runtime {
	t.Helper()
	dir := t.TempDir()
	prepareMigrations(t, dir)
	writeWorkflow(t, filepath.Join(dir, "workflow.orq"))
	chdir(t, dir)
	t.Setenv("ORQFLOW_DATABASE_URL", postgresTestDatabaseURL(t))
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
	raw, err := os.ReadFile(filepath.Join(root, "apps", "backend", "db", "migrations", "001_init.sql"))
	if err != nil {
		t.Fatal(err)
	}
	targetDir := filepath.Join(dir, "apps", "backend", "db", "migrations")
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

func postgresTestDatabaseURL(t *testing.T) string {
	t.Helper()
	raw := os.Getenv("ORQFLOW_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("ORQFLOW_TEST_DATABASE_URL is not set")
	}
	db, err := sql.Open("pgx", raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	})
	reset, err := os.ReadFile(filepath.Join(repoRoot(t), "apps", "backend", "db", "testschemas", "app_reset.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(reset)); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	query.Set("search_path", "orqflow_app_test")
	parsed.RawQuery = query.Encode()
	return parsed.String()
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
