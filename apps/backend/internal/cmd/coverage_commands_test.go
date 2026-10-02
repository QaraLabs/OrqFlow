package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/app"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

type failedWriter struct{}

func (failedWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestValidateCommandAdditionalFailureAndFilePaths(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte(validWorkflowSource()), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("missing payload file", func(t *testing.T) {
		err := runValidate([]string{"--workflow", workflowPath, "--payload-file", filepath.Join(dir, "missing.json")}, &bytes.Buffer{}, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), "missing.json") {
			t.Fatalf("expected payload file read error, got %v", err)
		}
	})

	t.Run("invalid payload schema", func(t *testing.T) {
		var stderr bytes.Buffer
		err := runValidate([]string{"--workflow", workflowPath, "--payload-json", `{"unexpected":true}`}, &bytes.Buffer{}, &stderr)
		if err == nil || !strings.Contains(stderr.String(), "customer_id") {
			t.Fatalf("expected schema diagnostic, err=%v stderr=%q", err, stderr.String())
		}
	})

	t.Run("unreadable workflow diagnostics", func(t *testing.T) {
		invalid := filepath.Join(dir, "invalid.orq")
		if err := os.WriteFile(invalid, []byte("not a workflow"), 0o600); err != nil {
			t.Fatal(err)
		}
		var stderr bytes.Buffer
		if err := runValidate([]string{invalid}, &bytes.Buffer{}, &stderr); err == nil || stderr.Len() == 0 {
			t.Fatalf("expected validation error and diagnostic, stderr=%q", stderr.String())
		}
	})

	t.Run("runtime environment validation", func(t *testing.T) {
		chdir(t, dir)
		t.Setenv("ORQFLOW_ROLE", "all")
		var stdout bytes.Buffer
		if err := runValidate([]string{"--workflow", workflowPath, "--runtime-env"}, &stdout, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(stdout.String(), "runtime environment is valid") {
			t.Fatalf("missing runtime validation result: %q", stdout.String())
		}
	})

	t.Run("writer failure", func(t *testing.T) {
		if err := runValidate([]string{"--workflow", workflowPath}, failedWriter{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "write failed") {
			t.Fatalf("expected output write error, got %v", err)
		}
	})
}

func TestInitReconciliationKeepsAndRejectsFiles(t *testing.T) {
	dir := t.TempDir()
	managed := filepath.Join(dir, "workflow.orq")
	content := initManagedMarker + "\ncontent"
	if err := os.WriteFile(managed, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := reconcileManagedFile(managed, content)
	if err != nil || result.Status != "kept" {
		t.Fatalf("expected unchanged managed file to be kept, result=%+v err=%v", result, err)
	}
	custom := filepath.Join(dir, "custom.orq")
	if err := os.WriteFile(custom, []byte("user-owned"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err = reconcileManagedFile(custom, content)
	if err != nil || result.Status != "skipped" || !strings.Contains(result.Reason, "custom file") {
		t.Fatalf("expected custom file to be preserved, result=%+v err=%v", result, err)
	}
	if got, err := os.ReadFile(custom); err != nil || string(got) != "user-owned" {
		t.Fatalf("custom file was changed: content=%q err=%v", got, err)
	}

	if err := os.Mkdir(filepath.Join(dir, "blocked"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := reconcileManagedFile(filepath.Join(dir, "blocked"), content); err == nil {
		t.Fatal("expected writing to a directory path to fail")
	}
	if _, err := reconcileManagedFile(filepath.Join(dir, "absent", "new.orq"), content); err == nil {
		t.Fatal("expected managed-file write in a missing parent directory to fail")
	}
	if _, err := reconcileEnvFile(filepath.Join(dir, "blocked"), "A=1\n"); err == nil {
		t.Fatal("expected writing env data to a directory path to fail")
	}
	if _, err := reconcileEnvFile(filepath.Join(dir, "absent", ".env"), "A=1\n"); err == nil {
		t.Fatal("expected env write in a missing parent directory to fail")
	}
	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(envPath, []byte("A=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err = reconcileEnvFile(envPath, "A=1\n")
	if err != nil || result.Status != "kept" {
		t.Fatalf("expected unchanged env file to be kept, result=%+v err=%v", result, err)
	}

	if err := os.Mkdir(filepath.Join(dir, "gitignore-dir"), 0o700); err != nil {
		t.Fatal(err)
	}
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	chdir(t, dir)
	if err := os.Rename(filepath.Join(dir, "gitignore-dir"), filepath.Join(dir, ".gitignore")); err != nil {
		t.Fatal(err)
	}
	if err := ensureGitIgnore(); err == nil {
		t.Fatal("expected non-file .gitignore to return a read error")
	}
	if err := os.Chdir(previous); err != nil {
		t.Fatal(err)
	}
}

func TestServeRoleAndWaitCancellation(t *testing.T) {
	t.Setenv("ORQFLOW_DATABASE_URL", "postgres://invalid:invalid@127.0.0.1:1/not-used")
	t.Setenv("ORQFLOW_ROLE", "all")
	err := runServe(context.Background(), []string{"--role", "invalid"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "ORQFLOW_ROLE") {
		t.Fatalf("expected role validation after applying flag, got %v", err)
	}
	if got := os.Getenv("ORQFLOW_ROLE"); got != "invalid" {
		t.Fatalf("role flag was not applied: %q", got)
	}

	ctx, cancel := context.WithCancel(context.Background())
	var calls atomic.Int32
	done := make(chan error, 1)
	go func() {
		_, err := waitForRuntime(ctx, config.RuntimeConfig{}, func(context.Context, config.RuntimeConfig) (*app.Runtime, error) {
			calls.Add(1)
			return nil, errors.New("database is not ready")
		}, time.Hour, time.Millisecond)
		done <- err
	}()
	deadline := time.Now().Add(time.Second)
	for calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "database is not ready") {
			t.Fatalf("expected last build error after cancellation, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("waitForRuntime did not observe cancellation")
	}
}

func TestServeLocalPostgresFailureIsReported(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	dockerDir := filepath.Join(dir, "bin")
	if err := os.Mkdir(dockerDir, 0o700); err != nil {
		t.Fatal(err)
	}
	docker := filepath.Join(dockerDir, "docker")
	if err := os.WriteFile(docker, []byte("#!/bin/sh\nprintf 'compose unavailable'\nexit 19\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dockerDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("ORQFLOW_DATABASE_URL", "not-a-postgres-url localhost:5432")
	t.Setenv("ORQFLOW_ROLE", "api")
	err := runServe(context.Background(), nil, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "start local postgres") || !strings.Contains(err.Error(), "compose unavailable") {
		t.Fatalf("expected local database startup failure to include command output, got %v", err)
	}
}

func TestServeComposeSuccessThenCanceledDatabaseRetry(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	dockerDir := filepath.Join(dir, "bin")
	if err := os.Mkdir(dockerDir, 0o700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "compose-ran")
	docker := filepath.Join(dockerDir, "docker")
	if err := os.WriteFile(docker, []byte("#!/bin/sh\nprintf ran > '"+marker+"'\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dockerDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("ORQFLOW_DATABASE_URL", "invalid-dsn localhost:5432")
	t.Setenv("ORQFLOW_ROLE", "api")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runServe(ctx, nil, &bytes.Buffer{}) }()
	deadline := time.Now().Add(time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("Compose command was not invoked")
		}
		time.Sleep(time.Millisecond)
	}
	// Give the short-lived stub process time to return successfully before
	// canceling the context used by the subsequent readiness retry.
	time.Sleep(100 * time.Millisecond)
	cancel()
	err := <-done
	if err == nil || !strings.Contains(err.Error(), "wait for local postgres readiness") {
		t.Fatalf("expected canceled readiness retry error, got %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("expected successful Compose invocation before retry: %v", err)
	}
}

func TestServeReturnsNonLocalDatabaseBuildError(t *testing.T) {
	t.Setenv("ORQFLOW_DATABASE_URL", "not-a-postgres-url")
	t.Setenv("ORQFLOW_ROLE", "api")
	err := runServe(context.Background(), nil, &bytes.Buffer{})
	if err == nil {
		t.Fatal("expected invalid database URL to fail runtime construction")
	}
	if strings.Contains(err.Error(), "start local postgres") {
		t.Fatalf("non-local database errors must not invoke local Compose fallback: %v", err)
	}
}

func TestServeRuntimeWaitTimesOutAndUsesDefaultInterval(t *testing.T) {
	calls := 0
	_, err := waitForRuntime(context.Background(), config.RuntimeConfig{}, func(context.Context, config.RuntimeConfig) (*app.Runtime, error) {
		calls++
		return nil, errors.New("postgres still starting")
	}, 4*time.Millisecond, 0)
	if err == nil || !strings.Contains(err.Error(), "postgres still starting") || calls == 0 {
		t.Fatalf("expected timeout to return last readiness error, calls=%d err=%v", calls, err)
	}
	_, err = waitForRuntime(context.Background(), config.RuntimeConfig{}, func(context.Context, config.RuntimeConfig) (*app.Runtime, error) {
		return &app.Runtime{}, nil
	}, time.Second, 0)
	if err != nil {
		t.Fatalf("expected immediate build success with default interval, got %v", err)
	}
}

func TestGitDeploymentDiscoversCommittedWorkflow(t *testing.T) {
	dir := initGitRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "workflow.orq"), []byte(validWorkflowSource()), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "workflow.orq")
	runGit(t, dir, "commit", "-m", "add workflow")
	chdir(t, dir)
	request, err := deploymentRequestFromGit(context.Background(), nil, deployContext{SourceRemote: "https://example.test/repo.git"})
	if err != nil {
		t.Fatal(err)
	}
	if request.Source.Path != "workflow.orq" || request.Source.CommitHash == "" {
		t.Fatalf("unexpected discovered deployment source: %+v", request.Source)
	}
}

func TestDeployCommandUsesCommittedGitSource(t *testing.T) {
	dir := initGitRepo(t)
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte(validWorkflowSource()), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "workflow.orq")
	runGit(t, dir, "commit", "-m", "deploy source")
	chdir(t, dir)
	var received workflow.CreateDeploymentInput
	server := newDeployTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Errorf("decode deployment request: %v", err)
		}
		_ = json.NewEncoder(w).Encode(workflow.WorkflowDeployment{Snapshot: workflow.WorkflowSnapshot{ShortCommitHash: "deadbeef"}})
	})
	if err := runDeploy(context.Background(), []string{"workflow.orq", "--url", server, "--source", "https://example.test/repo.git"}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if received.Source.Type != "git" || received.Source.Remote != "https://example.test/repo.git" || received.Source.CommitHash == "" {
		t.Fatalf("expected committed Git provenance: %+v", received.Source)
	}
}

func TestResolveWorkflowPathArgumentAndEmptyGitignore(t *testing.T) {
	if got, err := resolveWorkflowPathArg(nil, "selected.orq", false, "default.orq"); err != nil || got != "selected.orq" {
		t.Fatalf("resolve explicit flag default: got=%q err=%v", got, err)
	}
	if got, err := resolveWorkflowPathArg(nil, "", false, "default.orq"); err != nil || got != "default.orq" {
		t.Fatalf("resolve command default: got=%q err=%v", got, err)
	}
	if got, err := resolveWorkflowPathArg([]string{"one.orq", "two.orq"}, "", false, "default.orq"); err != nil || got != "one.orq" {
		t.Fatalf("resolver should choose positional value; Cobra handles excess args: got=%q err=%v", got, err)
	}

	dir := t.TempDir()
	chdir(t, dir)
	if err := ensureGitIgnore(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(".gitignore")
	if err != nil || !strings.Contains(string(content), ".env") {
		t.Fatalf("expected gitignore defaults, content=%q err=%v", content, err)
	}
}

func TestParseEnvironmentLineRejectsUnterminatedQuote(t *testing.T) {
	if _, _, ok := parseEnvLine("TOKEN='unterminated"); ok {
		t.Fatal("expected unterminated quoted value to be ignored")
	}
}

func TestInitReportsPreservationAndReturnsGitignoreFailure(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	if err := runInit(nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := runInit(nil, &output, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "already up to date") {
		t.Fatalf("expected init to report preserved files: %q", output.String())
	}
	if err := os.Remove(".gitignore"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(".gitignore", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := runInit(nil, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("expected init to fail when .gitignore cannot be read")
	}
}

func TestDeployConfigurationAndDefinitionErrorPaths(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	if err := os.WriteFile(".env", []byte("BROKEN_LINE\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadDeployContext("", "", "origin", "", false); err == nil || !strings.Contains(err.Error(), "parse .env") {
		t.Fatalf("expected malformed dotenv error, got %v", err)
	}
	if err := runDeploy(context.Background(), []string{"anything.orq", "--local"}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "parse .env") {
		t.Fatalf("expected CLI to fail fast on malformed dotenv, got %v", err)
	}
	if _, err := prevalidateDeploymentFile(filepath.Join(dir, "missing.orq")); err == nil {
		t.Fatal("expected missing source file to fail prevalidation")
	}
	if _, err := deploymentRequestFromLocal(context.Background(), []string{filepath.Join(dir, "missing.orq")}, ""); err == nil {
		t.Fatal("expected missing local source file to fail")
	}
	if _, err := deploymentRequestFromGit(context.Background(), []string{filepath.Join(dir, "outside.orq")}, deployContext{}); err == nil {
		t.Fatal("expected git deployment outside a repository to fail")
	}
	if _, err := deploymentRequestFromLocal(context.Background(), nil, ""); err == nil {
		t.Fatal("expected local source discovery outside a Git repository to fail")
	}
}

func TestDeployContextUsesConfiguredDefaults(t *testing.T) {
	chdir(t, t.TempDir())
	t.Setenv("ORQFLOW_URL", "https://runtime.example.test///")
	t.Setenv("ORQFLOW_TOKEN", "runtime-token")
	cfg, err := loadDeployContext("", "", "origin", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "https://runtime.example.test" || cfg.Token != "runtime-token" {
		t.Fatalf("unexpected configured deploy defaults: %+v", cfg)
	}
	cfg, err = loadDeployContext("https://override.test/", "override-token", "origin", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "https://override.test" || cfg.Token != "override-token" {
		t.Fatalf("explicit flags should override environment: %+v", cfg)
	}
}

func TestValidateReportsGraphDiagnostics(t *testing.T) {
	graph, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "examples", "migration", "order.orq.json"))
	if err != nil {
		t.Fatal(err)
	}
	invalid := bytes.Replace(graph, []byte(`"to": "dispatch"`), []byte(`"to": "missing-target"`), 1)
	if bytes.Equal(invalid, graph) {
		t.Fatal("fixture route was not found for invalidation")
	}
	path := filepath.Join(t.TempDir(), "invalid.orq.json")
	if err := os.WriteFile(path, invalid, 0o600); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if err := runValidate([]string{path}, &bytes.Buffer{}, &stderr); err == nil || !strings.Contains(stderr.String(), "blocks.approval.outgoing") {
		t.Fatalf("expected graph validation issue details, err=%v stderr=%q", err, stderr.String())
	}
}

func TestValidatePrintsContractValidationIssues(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "invalid-contract.orq")
	invalid := strings.Replace(validWorkflowSource(), "start CreateOrderReceiver -> done;", "start CreateOrderReceiver -> missing;", 1)
	if err := os.WriteFile(path, []byte(invalid), 0o600); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	err := runValidate([]string{path}, &bytes.Buffer{}, &stderr)
	if err == nil || !strings.Contains(stderr.String(), "missing") {
		t.Fatalf("expected contract validation diagnostics, err=%v stderr=%q", err, stderr.String())
	}
}

func TestLocalGitDeploymentRejectsInvalidPathsAndDirtyState(t *testing.T) {
	dir := initGitRepo(t)
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte(validWorkflowSource()), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "workflow.orq")
	runGit(t, dir, "commit", "-m", "add workflow")
	chdir(t, dir)

	if _, err := deploymentRequestFromGit(context.Background(), []string{"../outside.orq"}, deployContext{}); err == nil || !strings.Contains(err.Error(), "outside git repository") {
		t.Fatalf("expected out-of-repository path error, got %v", err)
	}
	if _, err := deploymentRequestFromGit(context.Background(), []string{"workflow.txt"}, deployContext{}); err == nil || !strings.Contains(err.Error(), "must point to a .orq") {
		t.Fatalf("expected source extension error, got %v", err)
	}
	if _, err := deploymentRequestFromGit(context.Background(), []string{"workflow.orq"}, deployContext{RemoteName: "missing"}); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected remote lookup error, got %v", err)
	}
	if err := os.WriteFile(workflowPath, []byte(validWorkflowSource()+"\n// local edit\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := deploymentRequestFromGit(context.Background(), []string{"workflow.orq"}, deployContext{SourceRemote: "https://example.test/repo.git"}); err == nil || !strings.Contains(err.Error(), "uncommitted changes") {
		t.Fatalf("expected dirty source rejection, got %v", err)
	}
}

func TestGitDeploymentUsesRepositoryBranchWhenNotSupplied(t *testing.T) {
	dir := initGitRepo(t)
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte(validWorkflowSource()), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "workflow.orq")
	runGit(t, dir, "commit", "-m", "add workflow")
	runGit(t, dir, "branch", "-M", "docs-test")
	runGit(t, dir, "remote", "add", "origin", "https://example.test/repo.git")
	chdir(t, dir)
	request, err := deploymentRequestFromGit(context.Background(), []string{"workflow.orq"}, deployContext{RemoteName: "origin"})
	if err != nil {
		t.Fatal(err)
	}
	if request.Source.Branch != "docs-test" || request.Source.Remote != "https://example.test/repo.git" {
		t.Fatalf("git provenance did not use repository defaults: %+v", request.Source)
	}
}

func TestGitDeploymentDiscoveryRequiresTrackedWorkflow(t *testing.T) {
	dir := initGitRepo(t)
	chdir(t, dir)
	if _, err := deploymentRequestFromGit(context.Background(), nil, deployContext{}); err == nil || !strings.Contains(err.Error(), "no tracked .orq") {
		t.Fatalf("expected tracked source discovery error, got %v", err)
	}
}

func TestDeployOutputAndResponseErrorPaths(t *testing.T) {
	dir := t.TempDir()
	path := writeDeployWorkflow(t, dir, "flow.orq", "OutputFlow")
	server := newDeployTestServer(t, httpResponseJSON)
	err := runDeploy(context.Background(), []string{path, "--local", "--url", server}, failedWriter{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "write failed") {
		t.Fatalf("expected successful POST followed by output error, got %v", err)
	}
	if _, err := postDeployment(context.Background(), "://bad-url", "", workflowDeploymentInput()); err == nil {
		t.Fatal("expected malformed URL to fail request construction")
	}
	if _, err := postDeployment(context.Background(), "http://127.0.0.1:1", "", workflowDeploymentInput()); err == nil {
		t.Fatal("expected connection failure to be returned")
	}
	malformed := newDeployTestServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{")) })
	if _, err := postDeployment(context.Background(), malformed, "", workflowDeploymentInput()); err == nil {
		t.Fatal("expected malformed deployment JSON response to fail")
	}
}

func TestDeployRejectsDuplicateWorkflowIDsBeforePosting(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	first := writeDeployWorkflow(t, dir, "first.orq", "DuplicateFlow")
	second := writeDeployWorkflow(t, dir, "second.orq", "DuplicateFlow")
	err := runDeploy(context.Background(), []string{first, second, "--local"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), `duplicate workflow ID "DuplicateFlow"`) {
		t.Fatalf("expected duplicate workflow ID to be rejected, got %v", err)
	}
}

func TestInitAndValidateWriterErrors(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	if err := executeCommand(newInitCommand(), context.Background(), nil, failedWriter{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "write failed") {
		t.Fatalf("expected init output failure, got %v", err)
	}
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte(validWorkflowSource()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runValidate([]string{"--workflow", workflowPath, "--payload-json", `{"customer_id":"x"}`}, failedWriter{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "write failed") {
		t.Fatalf("expected payload result write failure, got %v", err)
	}
	t.Setenv("ORQFLOW_ROLE", "all")
	if err := runValidate([]string{"--workflow", workflowPath, "--runtime-env"}, failedWriter{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "write failed") {
		t.Fatalf("expected runtime result write failure, got %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("BROKEN_LINE\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runValidate([]string{"--workflow", workflowPath, "--runtime-env"}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "parse .env") {
		t.Fatalf("expected invalid runtime configuration to fail validation, got %v", err)
	}

	if err := os.RemoveAll(filepath.Join(dir, ".orqflow")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".orqflow"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runInit(nil, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("expected init to fail when its state directory is a file")
	}
}

func httpResponseJSON(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"snapshot":{"shortCommitHash":"abc12345"}}`))
}

func newDeployTestServer(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server.URL
}

func workflowDeploymentInput() workflow.CreateDeploymentInput {
	return workflow.CreateDeploymentInput{Activate: true}
}
