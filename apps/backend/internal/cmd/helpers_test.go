package cmd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/app"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/spf13/cobra"
)

func TestMergeEnvTemplatePreservesValuesAndAppendsExtras(t *testing.T) {
	template := "A=default\nB=default\n"
	existing := "A=custom\nexport C=extra\n"

	merged := mergeEnvTemplate(template, existing)

	if !strings.Contains(merged, "A=custom") || !strings.Contains(merged, "B=default") || !strings.Contains(merged, "C=extra") {
		t.Fatalf("unexpected merged env:\n%s", merged)
	}
}

func TestMergeEnvTemplateUsesGodotenvSyntax(t *testing.T) {
	template := "A=default\nB=default\n"
	existing := "A='custom value'\nC=extra # comment\n"

	merged := mergeEnvTemplate(template, existing)

	if !strings.Contains(merged, "A=custom value") || !strings.Contains(merged, "C=extra") {
		t.Fatalf("unexpected merged env:\n%s", merged)
	}
}

func TestReconcileFilesAndGitignore(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)

	result, err := reconcileManagedFile("workflow.orq", initManagedMarker+"\nbody")
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "created" {
		t.Fatalf("expected created workflow, got %+v", result)
	}
	if result, err = reconcileManagedFile("workflow.orq", initManagedMarker+"\nupdated"); err != nil {
		t.Fatal(err)
	}
	if result.Status != "skipped" {
		t.Fatalf("expected managed edited workflow to be preserved, got %+v", result)
	}

	if result, err = reconcileEnvFile(".env", "A=default\nB=default\n"); err != nil {
		t.Fatal(err)
	}
	if result.Status != "created" {
		t.Fatalf("expected env creation, got %+v", result)
	}
	if err := os.WriteFile(".env", []byte("A=custom\nC=extra\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if result, err = reconcileEnvFile(".env", "A=default\nB=default\n"); err != nil {
		t.Fatal(err)
	}
	if result.Status != "updated" {
		t.Fatalf("expected env update, got %+v", result)
	}

	if err := ensureGitIgnore(); err != nil {
		t.Fatal(err)
	}
	gitignore, err := os.ReadFile(".gitignore")
	if err != nil {
		t.Fatal(err)
	}
	if !containsLine(string(gitignore), ".env") || containsLine(string(gitignore), "workflow.orq") {
		t.Fatalf("gitignore missing expected entries:\n%s", gitignore)
	}
}

func TestInitCommandCreatesWorkspaceFiles(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)

	cmd := newInitCommand()
	cmd.SilenceUsage = true
	var output bytes.Buffer
	cmd.SetOut(&output)
	cmd.SetErr(&bytes.Buffer{})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{".env", ".gitignore", ".orqflow"} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected %s to exist: %v", path, err)
		}
	}
	env, err := os.ReadFile(".env")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(env), "ORQFLOW_WORKFLOW_FILE") || strings.Contains(string(env), "ORQFLOW_ENV") {
		t.Fatalf("env template should not contain workflow file or env mode:\n%s", env)
	}
}

func TestModelerPathHelpers(t *testing.T) {
	if got := modelerURL(":17402"); got != "http://localhost:17402/modeler" {
		t.Fatalf("unexpected local url: %s", got)
	}
	if got := modelerURL("127.0.0.1:9999"); got != "http://127.0.0.1:9999/modeler" {
		t.Fatalf("unexpected host url: %s", got)
	}

	dir := t.TempDir()
	nested := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte("syntax = \"orq/v1\";\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ensureFile(workflowPath); err != nil {
		t.Fatal(err)
	}

	chdir(t, nested)
	resolved, root, err := resolveModelerWorkflow(workflowPath)
	if err != nil {
		t.Fatal(err)
	}
	if resolved != workflowPath || root != dir {
		t.Fatalf("unexpected resolved workflow=%q root=%q", resolved, root)
	}
}

func TestResolveModelerWorkflowUsesGitRootForExplicitWorkflow(t *testing.T) {
	dir := initGitRepo(t)
	workflowPath := filepath.Join(dir, "examples", "orders-mini", "workflow.orq")
	if err := os.MkdirAll(filepath.Dir(workflowPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workflowPath, []byte("syntax = \"orq/v1\";\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	chdir(t, dir)

	resolved, root, err := resolveModelerWorkflow(filepath.Join("examples", "orders-mini", "workflow.orq"))
	if err != nil {
		t.Fatal(err)
	}
	if resolved != workflowPath || root != dir {
		t.Fatalf("unexpected explicit modeler resolve: workflow=%q root=%q", resolved, root)
	}
}

func TestRootAndValidateCommands(t *testing.T) {
	root := NewRootCommand()
	if root.Context() == nil {
		t.Fatal("expected root command context")
	}
	names := map[string]bool{}
	for _, command := range root.Commands() {
		names[command.Name()] = true
	}
	for _, name := range []string{"init", "serve", "validate", "modeler", "deploy"} {
		if !names[name] {
			t.Fatalf("root command missing %s", name)
		}
	}

	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte(validWorkflowSource()), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := newValidateCommand()
	cmd.SilenceUsage = true
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--workflow", workflowPath, "--payload-json", `{"customer_id":"customer-1"}`})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateCommandAcceptsPositionalWorkflowAndRejectsConflict(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte(validWorkflowSource()), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := newValidateCommand()
	cmd.SilenceUsage = true
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{workflowPath, "--payload-json", `{"customer_id":"customer-1"}`})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}

	cmd = newValidateCommand()
	cmd.SilenceUsage = true
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{workflowPath, "--workflow", workflowPath})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "positional workflow.orq or --workflow") {
		t.Fatalf("expected workflow conflict error, got %v", err)
	}
}

func TestModelerCommandAcceptsPositionalWorkflowAndRejectsConflict(t *testing.T) {
	cmd := newModelerCommand()
	if err := cmd.Args(cmd, []string{"workflow.orq"}); err != nil {
		t.Fatalf("expected positional modeler workflow arg to pass validation: %v", err)
	}

	workflowPath, err := resolveWorkflowPathArg(cmd, []string{"workflow.orq"}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if workflowPath != "workflow.orq" {
		t.Fatalf("unexpected resolved workflow path: %q", workflowPath)
	}

	cmd = newModelerCommand()
	cmd.SilenceUsage = true
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"workflow.orq", "--workflow", "other.orq"})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "positional workflow.orq or --workflow") {
		t.Fatalf("expected workflow conflict error, got %v", err)
	}
}

func TestCommandArgValidators(t *testing.T) {
	tests := []struct {
		name string
		cmd  *cobra.Command
		args []string
	}{
		{name: "init", cmd: newInitCommand(), args: []string{"unexpected"}},
		{name: "serve", cmd: newServeCommand(), args: []string{"unexpected"}},
		{name: "validate", cmd: newValidateCommand(), args: []string{"unexpected"}},
		{name: "modeler", cmd: newModelerCommand(), args: []string{"unexpected"}},
		{name: "deploy", cmd: newDeployCommand(), args: []string{"one.orq", "two.orq"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.cmd.SilenceUsage = true
			tt.cmd.SetOut(&bytes.Buffer{})
			tt.cmd.SetErr(&bytes.Buffer{})
			tt.cmd.SetArgs(tt.args)
			if err := tt.cmd.Execute(); err == nil {
				t.Fatal("expected arg validation error")
			}
		})
	}
}

func TestTaskfileGenerationGuards(t *testing.T) {
	root := repoRootForTest(t)
	raw, err := os.ReadFile(filepath.Join(root, "Taskfile.yml"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(raw)
	for _, want := range []string{
		"cmd/orqc packages/go/orqcontract packages/go/orqgen go.mod go.sum",
		"cmd/orqlsp packages/go/orqcontract packages/go/orqlsp go.mod go.sum",
		"contract.gateway.yaml",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("Taskfile.yml missing generation guard fragment %q", want)
		}
	}
}

func TestValidateCommandRejectsInvalidPayload(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte(validWorkflowSource()), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := newValidateCommand()
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"--workflow", workflowPath, "--payload-json", `{`})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "parse payload json") {
		t.Fatalf("expected payload parse error, got %v", err)
	}
}

func TestValidateCommandChecksRuntimeEnvironmentBackends(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte(`syntax = "orq/v1";
package demo.orders.v1;

backends {
  orders @default;
  pricing;
}

command CreateOrder {
  customer_id: string = 1;
}

receiver CreateOrderReceiver {
  backend = orders;
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> done;
  end ok done;
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORQFLOW_DATABASE_URL", "postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable")
	t.Setenv("ORQFLOW_BACKEND_URL", "http://127.0.0.1:18080")
	t.Setenv("ORQFLOW_BACKENDS", `{"orders":"http://127.0.0.1:18080"}`)

	cmd := newValidateCommand()
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"--workflow", workflowPath, "--runtime-env"})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "missing backend(s) declared in backends: pricing") {
		t.Fatalf("expected missing runtime backend error, got %v", err)
	}

	t.Setenv("ORQFLOW_BACKENDS", `{"orders":"http://127.0.0.1:18080","pricing":"http://127.0.0.1:18081"}`)
	cmd = newValidateCommand()
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"--workflow", workflowPath, "--runtime-env"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
}

func repoRootForTest(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		candidate := filepath.Join(dir, "Taskfile.yml")
		if _, err := os.Stat(candidate); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not find repo root")
		}
		dir = parent
	}
}

func TestCommandErrorPaths(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte(validWorkflowSource()), 0o644); err != nil {
		t.Fatal(err)
	}
	resolved, root, err := resolveModelerWorkflow(workflowPath)
	if err != nil {
		t.Fatal(err)
	}
	if resolved != workflowPath || root != dir {
		t.Fatalf("unexpected explicit resolve: workflow=%q root=%q", resolved, root)
	}
	if err := ensureFile(dir); err == nil || !strings.Contains(err.Error(), "is a directory") {
		t.Fatalf("expected directory error, got %v", err)
	}
	if _, err := findUp(t.TempDir(), ".env"); err == nil {
		t.Fatal("expected findUp missing error")
	}

	chdir(t, t.TempDir())
	modelerRoot, err := resolveModelerRoot()
	if err != nil {
		t.Fatal(err)
	}
	if modelerRoot == "" {
		t.Fatal("expected modeler root fallback")
	}

	serveCmd := newServeCommand()
	serveCmd.SilenceUsage = true
	t.Setenv("ORQFLOW_RUNTIME_INTERVAL", "bad")
	if err := serveCmd.Execute(); err == nil || !strings.Contains(err.Error(), "RuntimeInterval") {
		t.Fatalf("expected serve config error, got %v", err)
	}
}

func TestWaitForRuntimeRetriesUntilBuildSucceeds(t *testing.T) {
	attempts := 0
	runtime, err := waitForRuntime(context.Background(), config.RuntimeConfig{}, func(context.Context, config.RuntimeConfig) (*app.Runtime, error) {
		attempts++
		if attempts < 3 {
			return nil, errors.New("database is not ready")
		}
		return &app.Runtime{}, nil
	}, time.Second, time.Nanosecond)
	if err != nil {
		t.Fatal(err)
	}
	if runtime == nil || attempts != 3 {
		t.Fatalf("expected third attempt to succeed, runtime=%v attempts=%d", runtime, attempts)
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

func validWorkflowSource() string {
	return `syntax = "orq/v1";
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
  start CreateOrderReceiver -> done;
  end ok done;
  returns start.output;
}
`
}
