package config

import (
	"strings"
	"testing"
)

func TestLoadDeployUsesEnvironmentAndDefaults(t *testing.T) {
	t.Setenv("ORQFLOW_URL", "http://127.0.0.1:19000/")
	t.Setenv("ORQFLOW_TOKEN", "token-1")
	t.Setenv("GITHUB_HEAD_REF", "feature/deploy")
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_RUN_ID", "123")
	t.Setenv("GITHUB_JOB", "deploy")
	t.Setenv("GITHUB_SERVER_URL", "https://github.com")
	t.Setenv("GITHUB_REPOSITORY", "QaraLabs/OrqFlow")
	t.Setenv("GITHUB_ACTOR", "romanv")

	cfg, err := LoadDeploy()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "http://127.0.0.1:19000" || cfg.Token != "token-1" || cfg.Actor != "romanv" || cfg.Branch != "feature/deploy" {
		t.Fatalf("unexpected deploy config: %+v", cfg)
	}
	if cfg.CIProvider != "github-actions" || cfg.CIRunID != "123" || cfg.CIJob != "deploy" || !strings.Contains(cfg.CIRunURL, "/actions/runs/123") {
		t.Fatalf("unexpected deploy CI config: %+v", cfg)
	}
}

func TestLoadDeployFallsBackToDefaults(t *testing.T) {
	cfg, err := LoadDeploy()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "http://127.0.0.1:17400" {
		t.Fatalf("unexpected default deploy base URL %q", cfg.BaseURL)
	}
}

func TestLoadDeployUsesControlTokenBeforeLegacyDeployToken(t *testing.T) {
	t.Setenv("ORQFLOW_CONTROL_TOKEN", "control-token")
	t.Setenv("ORQFLOW_DEPLOY_TOKEN", "deploy-token")

	cfg, err := LoadDeploy()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Token != "control-token" {
		t.Fatalf("unexpected deploy token %q", cfg.Token)
	}
}
