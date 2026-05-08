package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateRejectsUnsupportedStorageDriver(t *testing.T) {
	cfg := Config{StorageDriver: "mysql", SQLitePath: ".orqflow/orqflow.sqlite", WorkflowFile: "workflow.orq", HTTPAddr: ":17400"}
	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !strings.Contains(err.Error(), "ORQFLOW_STORAGE_DRIVER") {
		t.Fatalf("expected storage driver error, got %v", err)
	}
}

func TestLoadUsesEnvironmentAndDefaults(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	t.Setenv("ORQFLOW_STORAGE_DRIVER", "sqlite")
	t.Setenv("ORQFLOW_HTTP_ADDR", ":19000")
	t.Setenv("ORQFLOW_SQLITE_PATH", "state/test.sqlite")
	t.Setenv("ORQFLOW_WORKFLOW_FILE", "flows/orders.orq")
	t.Setenv("ORQFLOW_LOG_LEVEL", "debug")
	t.Setenv("ORQFLOW_MOCK_ENABLED", "false")
	t.Setenv("ORQFLOW_MOCK_ADDR", ":19001")
	t.Setenv("ORQFLOW_WATCH_INTERVAL", "150ms")
	t.Setenv("ORQFLOW_RUNTIME_INTERVAL", "25ms")
	t.Setenv("ORQFLOW_OPERATOR_CREATE_REQUESTS", "true")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ProjectRoot != dir || cfg.WorkflowSource != filepath.Join(dir, "flows", "orders.orq") {
		t.Fatalf("unexpected paths: %+v", cfg)
	}
	if cfg.HTTPAddr != ":19000" || cfg.MockEnabled || cfg.WatchInterval != 150*time.Millisecond || cfg.RuntimeInterval != 25*time.Millisecond || !cfg.OperatorCreateRequestsEnabled {
		t.Fatalf("unexpected loaded config: %+v", cfg)
	}
}

func TestLoadRejectsInvalidWatchInterval(t *testing.T) {
	chdir(t, t.TempDir())
	t.Setenv("ORQFLOW_WATCH_INTERVAL", "bad")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "ORQFLOW_WATCH_INTERVAL") {
		t.Fatalf("expected watch interval error, got %v", err)
	}
}

func TestLoadRejectsInvalidRuntimeInterval(t *testing.T) {
	chdir(t, t.TempDir())
	t.Setenv("ORQFLOW_RUNTIME_INTERVAL", "bad")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "ORQFLOW_RUNTIME_INTERVAL") {
		t.Fatalf("expected runtime interval error, got %v", err)
	}
}

func TestValidateRejectsRequiredFields(t *testing.T) {
	for name, cfg := range map[string]Config{
		"workflow":       {StorageDriver: StorageDriverSQLite, SQLitePath: ".orqflow/orqflow.sqlite", HTTPAddr: ":17400"},
		"http":           {StorageDriver: StorageDriverSQLite, SQLitePath: ".orqflow/orqflow.sqlite", WorkflowFile: "workflow.orq"},
		"sqlite_path":    {StorageDriver: StorageDriverSQLite, WorkflowFile: "workflow.orq", HTTPAddr: ":17400"},
		"postgres_url":   {StorageDriver: StorageDriverPostgres, WorkflowFile: "workflow.orq", HTTPAddr: ":17400"},
		"mock_http_addr": {StorageDriver: StorageDriverSQLite, SQLitePath: ".orqflow/orqflow.sqlite", WorkflowFile: "workflow.orq", HTTPAddr: ":17400", MockEnabled: true},
	} {
		t.Run(name, func(t *testing.T) {
			if err := cfg.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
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
