package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestValidateRejectsMissingDatabaseURL(t *testing.T) {
	cfg := Config{HTTPAddr: ":17400"}
	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !strings.Contains(err.Error(), "ORQFLOW_DATABASE_URL") {
		t.Fatalf("expected database URL error, got %v", err)
	}
}

func TestLoadUsesEnvironmentAndDefaults(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	t.Setenv("ORQFLOW_HTTP_ADDR", ":19000")
	t.Setenv("ORQFLOW_DATABASE_URL", "postgres://postgres:postgres@localhost:5432/orqflow_test?sslmode=disable")
	t.Setenv("ORQFLOW_BACKEND_URL", "https://backend.example.com")
	t.Setenv("ORQFLOW_BACKENDS", `{"orders":"https://orders.example.com","pricing":"https://pricing.example.com"}`)
	t.Setenv("ORQFLOW_DEPLOY_TOKEN", "secret")
	t.Setenv("ORQFLOW_LOG_LEVEL", "debug")
	t.Setenv("ORQFLOW_ROLE", "worker")
	t.Setenv("ORQFLOW_RUNTIME_INTERVAL", "25ms")
	t.Setenv("ORQFLOW_WORKER_ID", "worker-a")
	t.Setenv("ORQFLOW_WORKER_BATCH_SIZE", "64")
	t.Setenv("ORQFLOW_WORKER_CONCURRENCY", "8")
	t.Setenv("ORQFLOW_WORKER_LEASE_TTL", "45s")
	t.Setenv("ORQFLOW_WORKER_IDLE_POLL_INTERVAL", "750ms")
	t.Setenv("ORQFLOW_WORKER_BUSY_POLL_INTERVAL", "50ms")
	t.Setenv("ORQFLOW_DB_MAX_CONNS", "12")
	t.Setenv("ORQFLOW_OPERATOR_CREATE_REQUESTS", "true")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ProjectRoot != dir {
		t.Fatalf("unexpected paths: %+v", cfg)
	}
	if cfg.HTTPAddr != ":19000" || cfg.DatabaseURL == "" || cfg.BackendURL != "https://backend.example.com" || cfg.DeployToken != "secret" || cfg.Role != "worker" || cfg.RuntimeInterval != 25*time.Millisecond || !cfg.OperatorCreateRequestsEnabled {
		t.Fatalf("unexpected loaded config: %+v", cfg)
	}
	if cfg.Backends["default"] != "https://backend.example.com" || cfg.Backends["orders"] != "https://orders.example.com" || cfg.Backends["pricing"] != "https://pricing.example.com" {
		t.Fatalf("unexpected backend registry: %+v", cfg.Backends)
	}
	if cfg.WorkerID != "worker-a" || cfg.WorkerBatchSize != 64 || cfg.WorkerConcurrency != 8 || cfg.WorkerLeaseTTL != 45*time.Second || cfg.WorkerIdlePollInterval != 750*time.Millisecond || cfg.WorkerBusyPollInterval != 50*time.Millisecond || cfg.DBMaxConns != 12 {
		t.Fatalf("unexpected loaded config: %+v", cfg)
	}
}

func TestLoadRejectsInvalidBackendsJSON(t *testing.T) {
	chdir(t, t.TempDir())
	t.Setenv("ORQFLOW_BACKENDS", "{")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "ORQFLOW_BACKENDS") {
		t.Fatalf("expected backend registry error, got %v", err)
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
		"database_url": {HTTPAddr: ":17400", BackendURL: "https://backend.example.com"},
		"http":         {DatabaseURL: "postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable", BackendURL: "https://backend.example.com"},
		"backend_url":  {DatabaseURL: "postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable", HTTPAddr: ":17400"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := cfg.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestValidateRejectsInvalidRoleAndWorkerSettings(t *testing.T) {
	base := Config{DatabaseURL: "postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable", HTTPAddr: ":17400", BackendURL: "https://backend.example.com", Backends: map[string]string{"default": "https://backend.example.com"}, Role: "all", WorkerBatchSize: 1, WorkerConcurrency: 1}
	for name, mutate := range map[string]func(*Config){
		"role":        func(cfg *Config) { cfg.Role = "bad" },
		"batch":       func(cfg *Config) { cfg.WorkerBatchSize = 0 },
		"concurrency": func(cfg *Config) { cfg.WorkerConcurrency = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := base
			mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestValidateRejectsInvalidBackendRegistry(t *testing.T) {
	base := Config{DatabaseURL: "postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable", HTTPAddr: ":17400", BackendURL: "https://backend.example.com", Role: "all", WorkerBatchSize: 1, WorkerConcurrency: 1}
	for name, backends := range map[string]map[string]string{
		"empty_name":      {"": "https://backend.example.com", "default": "https://backend.example.com"},
		"empty_url":       {"default": ""},
		"missing_default": {"orders": "https://orders.example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := base
			cfg.Backends = backends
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
