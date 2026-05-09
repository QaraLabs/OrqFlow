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
	t.Setenv("ORQFLOW_DEPLOY_TOKEN", "secret")
	t.Setenv("ORQFLOW_LOG_LEVEL", "debug")
	t.Setenv("ORQFLOW_RUNTIME_INTERVAL", "25ms")
	t.Setenv("ORQFLOW_OPERATOR_CREATE_REQUESTS", "true")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ProjectRoot != dir {
		t.Fatalf("unexpected paths: %+v", cfg)
	}
	if cfg.HTTPAddr != ":19000" || cfg.DatabaseURL == "" || cfg.BackendURL != "https://backend.example.com" || cfg.DeployToken != "secret" || cfg.RuntimeInterval != 25*time.Millisecond || !cfg.OperatorCreateRequestsEnabled {
		t.Fatalf("unexpected loaded config: %+v", cfg)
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
