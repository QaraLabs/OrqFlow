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
	t.Setenv("ORQFLOW_CONTROL_TOKEN", "control-secret")
	t.Setenv("ORQFLOW_DEPLOY_TOKEN", "secret")
	t.Setenv("ORQFLOW_WORKER_TOKEN", "worker-secret")
	t.Setenv("ORQFLOW_LOG_LEVEL", "debug")
	t.Setenv("ORQFLOW_ROLE", "engine")
	t.Setenv("ORQFLOW_ENGINE_ID", "engine-a")
	t.Setenv("ORQFLOW_ENGINE_BATCH_SIZE", "64")
	t.Setenv("ORQFLOW_ENGINE_CONCURRENCY", "8")
	t.Setenv("ORQFLOW_ENGINE_LEASE_TTL", "45s")
	t.Setenv("ORQFLOW_ENGINE_IDLE_POLL_INTERVAL", "750ms")
	t.Setenv("ORQFLOW_ENGINE_BUSY_POLL_INTERVAL", "50ms")
	t.Setenv("ORQFLOW_DB_MAX_CONNS", "12")
	t.Setenv("ORQFLOW_OPERATOR_CREATE_REQUESTS", "true")

	cfg, err := LoadRuntime()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ProjectRoot != dir {
		t.Fatalf("unexpected paths: %+v", cfg)
	}
	if cfg.HTTPAddr != ":19000" || cfg.DatabaseURL == "" || cfg.ControlToken != "control-secret" || cfg.DeployToken != "secret" || cfg.WorkerToken != "worker-secret" || cfg.Role != "engine" || !cfg.OperatorCreateRequestsEnabled {
		t.Fatalf("unexpected loaded config: %+v", cfg)
	}
	if cfg.WorkerID != "engine-a" || cfg.WorkerBatchSize != 64 || cfg.WorkerConcurrency != 8 || cfg.WorkerLeaseTTL != 45*time.Second || cfg.WorkerIdlePollInterval != 750*time.Millisecond || cfg.WorkerBusyPollInterval != 50*time.Millisecond || cfg.DBMaxConns != 12 {
		t.Fatalf("unexpected loaded config: %+v", cfg)
	}
}

func TestLoadUsesDefaultsWhenConfiguredValuesAreEmpty(t *testing.T) {
	for name, value := range map[string]string{
		"ORQFLOW_DATABASE_URL": "",
		"ORQFLOW_HTTP_ADDR":    "",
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
			}
		})
	}
}

func TestLoadRuntimeLoadsDotenvWithoutOverridingEnvironment(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	for _, name := range []string{
		"ORQFLOW_DATABASE_URL",
		"ORQFLOW_CONTROL_TOKEN",
		"ORQFLOW_ENGINE_BATCH_SIZE",
		"ORQFLOW_ENGINE_LEASE_TTL",
		"ORQFLOW_OPERATOR_CREATE_REQUESTS",
	} {
		unsetenv(t, name)
	}
	if err := os.WriteFile(".env", []byte("ORQFLOW_HTTP_ADDR=:18000\nORQFLOW_DATABASE_URL=postgres://dotenv\nORQFLOW_CONTROL_TOKEN='dotenv token'\nORQFLOW_ENGINE_BATCH_SIZE=9\nORQFLOW_ENGINE_LEASE_TTL=42s\nORQFLOW_OPERATOR_CREATE_REQUESTS=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORQFLOW_HTTP_ADDR", ":19000")

	cfg, err := LoadRuntime()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":19000" || cfg.DatabaseURL != "postgres://dotenv" || cfg.ControlToken != "dotenv token" || cfg.WorkerBatchSize != 9 || cfg.WorkerLeaseTTL != 42*time.Second || !cfg.OperatorCreateRequestsEnabled {
		t.Fatalf("unexpected dotenv config: %+v", cfg)
	}
}

func TestLoadRuntimeReportsInvalidTypedEnvironment(t *testing.T) {
	chdir(t, t.TempDir())
	for name, value := range map[string]string{
		"ORQFLOW_ENGINE_BATCH_SIZE":        "nope",
		"ORQFLOW_ENGINE_LEASE_TTL":         "soon",
		"ORQFLOW_DB_MAX_CONNS":             "many",
		"ORQFLOW_OPERATOR_CREATE_REQUESTS": "perhaps",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, value)
			if _, err := LoadRuntime(); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("expected error naming %s, got %v", name, err)
			}
		})
	}
}

func TestValidateRuntimeConfigRejectsInvalidRoleAndWorkerSettings(t *testing.T) {
	base := RuntimeConfig{DatabaseURL: "postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable", HTTPAddr: ":17400", Role: "all", WorkerBatchSize: 1, WorkerConcurrency: 1}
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

func unsetenv(t *testing.T, name string) {
	t.Helper()
	previous, exists := os.LookupEnv(name)
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		var err error
		if exists {
			err = os.Setenv(name, previous)
		} else {
			err = os.Unsetenv(name)
		}
		if err != nil {
			t.Fatal(err)
		}
	})
}
