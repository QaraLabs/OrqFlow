package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

func TestDeploymentRequestFromLocal(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte("syntax = \"orq/v1\";\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("USER", "deploy-user")

	request, err := deploymentRequestFromLocal(context.Background(), []string{workflowPath}, "deploy-user")
	if err != nil {
		t.Fatal(err)
	}
	if !request.Activate || request.Actor != "deploy-user" {
		t.Fatalf("unexpected local deployment request: %+v", request)
	}
	if request.Source.Type != "local" || request.Source.Path != filepath.ToSlash(workflowPath) || !strings.Contains(request.Source.Content, "orq/v1") {
		t.Fatalf("unexpected local source: %+v", request.Source)
	}
	if got := deploymentSourceLabel(request.Source); got != workflow.SourcePrefixLocal+filepath.ToSlash(workflowPath) {
		t.Fatalf("unexpected local label %q", got)
	}

	if _, err := deploymentRequestFromLocal(context.Background(), []string{filepath.Join(dir, "workflow.txt")}, "deploy-user"); err == nil {
		t.Fatal("expected non-.orq local deployment to fail")
	}
}

func TestDeploymentRequestFromLocalDiscoversWorkflowFromSubdirectory(t *testing.T) {
	dir := initGitRepo(t)
	workflowRel := filepath.Join("examples", "orders-mini", "workflow.orq")
	workflowPath := filepath.Join(dir, workflowRel)
	if err := os.MkdirAll(filepath.Dir(workflowPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workflowPath, []byte("syntax = \"orq/v1\";\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", filepath.ToSlash(workflowRel))
	runGit(t, dir, "commit", "-m", "add workflow")
	chdir(t, filepath.Join(dir, "examples"))

	request, err := deploymentRequestFromLocal(context.Background(), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if request.Source.Path != filepath.ToSlash(workflowRel) || !strings.Contains(request.Source.Content, "orq/v1") {
		t.Fatalf("unexpected discovered local source: %+v", request.Source)
	}
}

func TestDeploymentRequestFromGitUsesCommittedWorkflow(t *testing.T) {
	dir := initGitRepo(t)
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte("syntax = \"orq/v1\";\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "workflow.orq")
	runGit(t, dir, "commit", "-m", "add workflow")
	chdir(t, dir)
	t.Setenv("GITHUB_HEAD_REF", "feature/deploy")
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_RUN_ID", "run-1")
	t.Setenv("GITHUB_JOB", "deploy")

	request, err := deploymentRequestFromGit(context.Background(), []string{"workflow.orq"}, deployContext{
		RemoteName:   "origin",
		SourceRemote: "https://github.com/QaraLabs/OrqFlow.git",
		Branch:       "feature/deploy",
		CI:           workflow.DeploymentCI{Provider: "github-actions", RunID: "run-1", Job: "deploy"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !request.Activate || request.Source.Type != "git" {
		t.Fatalf("unexpected git deployment request: %+v", request)
	}
	if request.Source.Path != "workflow.orq" || request.Source.Remote != "https://github.com/QaraLabs/OrqFlow.git" || request.Source.Branch != "feature/deploy" {
		t.Fatalf("unexpected git source: %+v", request.Source)
	}
	if len(request.Source.CommitHash) < 8 || request.Source.ShortCommitHash != request.Source.CommitHash[:8] {
		t.Fatalf("unexpected commit metadata: %+v", request.Source)
	}
	if request.CI.Provider != "github-actions" || request.CI.RunID != "run-1" || request.CI.Job != "deploy" {
		t.Fatalf("unexpected ci metadata: %+v", request.CI)
	}
}

func TestDiscoverSingleOrqFileAndCleanChecks(t *testing.T) {
	dir := initGitRepo(t)
	if _, err := discoverSingleOrqFile(context.Background(), dir); err == nil || !strings.Contains(err.Error(), "no tracked .orq") {
		t.Fatalf("expected missing workflow error, got %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "workflow.orq"), []byte("syntax = \"orq/v1\";\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "other.orq"), []byte("syntax = \"orq/v1\";\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "workflow.orq", "other.orq")
	runGit(t, dir, "commit", "-m", "add workflows")
	if _, err := discoverSingleOrqFile(context.Background(), dir); err == nil || !strings.Contains(err.Error(), "multiple tracked .orq") {
		t.Fatalf("expected multiple workflow error, got %v", err)
	}

	if err := ensureTrackedClean(context.Background(), dir, "workflow.orq"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "workflow.orq"), []byte("syntax = \"orq/v1\";\n// dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ensureTrackedClean(context.Background(), dir, "workflow.orq"); err == nil || !strings.Contains(err.Error(), "uncommitted changes") {
		t.Fatalf("expected dirty workflow error, got %v", err)
	}
	if err := ensureTrackedClean(context.Background(), dir, "missing.orq"); err == nil || !strings.Contains(err.Error(), "not tracked") {
		t.Fatalf("expected untracked workflow error, got %v", err)
	}
}

func TestDeployCommandPostsLocalWorkflow(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte("syntax = \"orq/v1\";\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var input workflow.CreateDeploymentInput
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer token-1" {
			t.Fatalf("unexpected authorization %q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Fatal(err)
		}
		_ = json.NewEncoder(w).Encode(workflow.WorkflowDeployment{
			Snapshot: workflow.WorkflowSnapshot{ShortCommitHash: "abc12345"},
		})
	}))
	defer server.Close()

	cmd := newDeployCommand()
	cmd.SilenceUsage = true
	var output bytes.Buffer
	cmd.SetOut(&output)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--local", "--url", server.URL, "--token", "token-1", workflowPath})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if input.Source.Type != "local" || input.Source.Content == "" {
		t.Fatalf("unexpected posted deployment: %+v", input)
	}
	if !strings.Contains(output.String(), "Deployed local:") || !strings.Contains(output.String(), "abc12345") {
		t.Fatalf("unexpected deploy output %q", output.String())
	}
}

func TestLoadDeployConfigUsesCIAndActorEnvironment(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_RUN_ID", "123")
	t.Setenv("GITHUB_JOB", "test")
	t.Setenv("GITHUB_SERVER_URL", "https://github.com")
	t.Setenv("GITHUB_REPOSITORY", "QaraLabs/OrqFlow")
	t.Setenv("GITHUB_HEAD_REF", "feature/test")
	t.Setenv("GITHUB_ACTOR", "romanv")

	cfg, err := config.LoadDeploy()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Branch != "feature/test" {
		t.Fatalf("unexpected ci branch %q", cfg.Branch)
	}
	if cfg.CIProvider != "github-actions" || cfg.CIRunID != "123" || cfg.CIJob != "test" || !strings.Contains(cfg.CIRunURL, "/actions/runs/123") {
		t.Fatalf("unexpected github ci metadata: %+v", cfg)
	}
	if cfg.Actor != "romanv" {
		t.Fatalf("unexpected deploy actor %q", cfg.Actor)
	}
	if got := workflow.ShortCommit(workflow.SourcePrefixGraph + "1234567890abcdef"); got != workflow.SourcePrefixGraph+"12345678" {
		t.Fatalf("unexpected graph short commit %q", got)
	}
}

func TestSplitLinesAndDeploymentSourceLabel(t *testing.T) {
	if got := splitLines(" a\n\n b \n"); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("unexpected split lines: %#v", got)
	}
	source := workflow.DeploymentSource{Type: "git", Remote: "origin", ShortCommitHash: "abcdef12", Path: "workflow.orq"}
	if got := deploymentSourceLabel(source); got != "origin@abcdef12:workflow.orq" {
		t.Fatalf("unexpected git source label %q", got)
	}
}

func TestPostDeploymentSendsBearerTokenAndDecodesResponse(t *testing.T) {
	var raw bytes.Buffer
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/deployments" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer token-1" {
			t.Fatalf("unexpected authorization %q", got)
		}
		if _, err := raw.ReadFrom(r.Body); err != nil {
			t.Fatal(err)
		}
		_ = json.NewEncoder(w).Encode(workflow.WorkflowDeployment{
			Snapshot: workflow.WorkflowSnapshot{ShortCommitHash: "abc12345"},
		})
	}))
	defer server.Close()

	deployment, err := postDeployment(context.Background(), server.URL, "token-1", workflow.CreateDeploymentInput{
		Source: workflow.DeploymentSource{Type: "local", Path: "workflow.orq"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if deployment.Snapshot.ShortCommitHash != "abc12345" || !strings.Contains(raw.String(), `"path":"workflow.orq"`) {
		t.Fatalf("unexpected deployment=%+v body=%s", deployment, raw.String())
	}
}

func TestPostDeploymentReportsHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	defer server.Close()

	_, err := postDeployment(context.Background(), server.URL, "", workflow.CreateDeploymentInput{})
	if err == nil || !strings.Contains(err.Error(), "401 Unauthorized") {
		t.Fatalf("expected HTTP deploy error, got %v", err)
	}
}

func initGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test User")
	return dir
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, string(output))
	}
}
