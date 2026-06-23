package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestLoadUsesEnvironmentAndDefaults(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	t.Setenv("ORQFLOW_HTTP_ADDR", ":19000")
	t.Setenv("ORQFLOW_DATABASE_URL", "postgres://postgres:postgres@localhost:5432/orqflow_test?sslmode=disable")
	t.Setenv("ORQFLOW_BACKEND_URL", "https://backend.example.com")
	t.Setenv("ORQFLOW_BACKENDS", `{"orders":"https://orders.example.com","pricing":"https://pricing.example.com"}`)
	t.Setenv("ORQFLOW_CONTROL_TOKEN", "control-secret")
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

	cfg, err := LoadRuntime()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ProjectRoot != dir {
		t.Fatalf("unexpected paths: %+v", cfg)
	}
	if cfg.HTTPAddr != ":19000" || cfg.DatabaseURL == "" || cfg.BackendURL != "https://backend.example.com" || cfg.ControlToken != "control-secret" || cfg.DeployToken != "secret" || cfg.Role != "worker" || cfg.RuntimeInterval != 25*time.Millisecond || !cfg.OperatorCreateRequestsEnabled {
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

	_, err := LoadRuntime()
	if err == nil || !strings.Contains(err.Error(), "ORQFLOW_BACKENDS") {
		t.Fatalf("expected backend registry error, got %v", err)
	}
}

func TestLoadRejectsInvalidRuntimeInterval(t *testing.T) {
	chdir(t, t.TempDir())
	t.Setenv("ORQFLOW_RUNTIME_INTERVAL", "bad")

	_, err := LoadRuntime()
	if err == nil || !strings.Contains(err.Error(), "RuntimeInterval") {
		t.Fatalf("expected runtime interval error, got %v", err)
	}
}

func TestLoadUsesDefaultsWhenConfiguredValuesAreEmpty(t *testing.T) {
	for name, value := range map[string]string{
		"ORQFLOW_DATABASE_URL": "",
		"ORQFLOW_HTTP_ADDR":    "",
		"ORQFLOW_BACKEND_URL":  "",
	} {
		t.Run(name, func(t *testing.T) {
			chdir(t, t.TempDir())
			t.Setenv(name, value)
			cfg, err := LoadRuntime()
			if err != nil {
				t.Fatalf("expected %s empty value to fall back to default, got %v", name, err)
			}
			switch name {
			case "ORQFLOW_DATABASE_URL":
				if cfg.DatabaseURL == "" {
					t.Fatal("expected default database URL")
				}
			case "ORQFLOW_HTTP_ADDR":
				if cfg.HTTPAddr != ":17400" {
					t.Fatalf("expected default HTTP addr, got %q", cfg.HTTPAddr)
				}
			case "ORQFLOW_BACKEND_URL":
				if cfg.BackendURL != "http://127.0.0.1:18080" {
					t.Fatalf("expected default backend URL, got %q", cfg.BackendURL)
				}
			}
		})
	}
}

func TestValidateRuntimeConfigRejectsInvalidRoleAndWorkerSettings(t *testing.T) {
	base := RuntimeConfig{DatabaseURL: "postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable", HTTPAddr: ":17400", BackendURL: "https://backend.example.com", Backends: map[string]string{"default": "https://backend.example.com"}, Role: "all", WorkerBatchSize: 1, WorkerConcurrency: 1}
	for name, mutate := range map[string]func(*RuntimeConfig){
		"role":        func(cfg *RuntimeConfig) { cfg.Role = "bad" },
		"batch":       func(cfg *RuntimeConfig) { cfg.WorkerBatchSize = 0 },
		"concurrency": func(cfg *RuntimeConfig) { cfg.WorkerConcurrency = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := base
			mutate(&cfg)
			if err := validateRuntimeConfig(cfg); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestValidateRuntimeConfigRejectsInvalidBackendRegistry(t *testing.T) {
	base := RuntimeConfig{DatabaseURL: "postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable", HTTPAddr: ":17400", BackendURL: "https://backend.example.com", Role: "all", WorkerBatchSize: 1, WorkerConcurrency: 1}
	for name, backends := range map[string]map[string]string{
		"empty_name":      {"": "https://backend.example.com", "default": "https://backend.example.com"},
		"empty_url":       {"default": ""},
		"missing_default": {"orders": "https://orders.example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := base
			cfg.Backends = backends
			if err := validateRuntimeConfig(cfg); err == nil {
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
