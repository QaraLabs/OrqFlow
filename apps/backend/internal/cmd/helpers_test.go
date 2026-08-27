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
)

func TestMergeEnvTemplatePreservesValuesAndAppendsExtras(t *testing.T) {
	template := "A=default\nB=default\n"
	existing := "A=custom\nexport C=extra\n"

	merged := mergeEnvTemplate(template, existing)

	if !strings.Contains(merged, "A=custom") || !strings.Contains(merged, "B=default") || !strings.Contains(merged, "C=extra") {
		t.Fatalf("unexpected merged env:\n%s", merged)
	}
}

func TestMergeEnvTemplateSupportsQuotesAndComments(t *testing.T) {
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

	var output bytes.Buffer
	if err := runInit(nil, &output, &bytes.Buffer{}); err != nil {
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

func TestRootAndValidateCommands(t *testing.T) {
	var help bytes.Buffer
	if err := Execute(context.Background(), nil, &help, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"init", "serve", "validate", "deploy"} {
		if !strings.Contains(help.String(), name) {
			t.Fatalf("root help missing %s", name)
		}
	}

	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte(validWorkflowSource()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runValidate([]string{"--workflow", workflowPath, "--payload-json", `{"customer_id":"customer-1"}`}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
}

func TestValidateCommandAcceptsPositionalWorkflowAndRejectsConflict(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte(validWorkflowSource()), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := runValidate([]string{workflowPath, "--payload-json", `{"customer_id":"customer-1"}`}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	if err := runValidate([]string{workflowPath, "--workflow", workflowPath}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "positional workflow.orq or --workflow") {
		t.Fatalf("expected workflow conflict error, got %v", err)
	}
}

func TestCommandArgValidators(t *testing.T) {
	tests := []struct {
		name string
		run  func() error
	}{
		{name: "init", run: func() error { return runInit([]string{"unexpected"}, &bytes.Buffer{}, &bytes.Buffer{}) }},
		{name: "serve", run: func() error { return runServe(context.Background(), []string{"unexpected"}, &bytes.Buffer{}) }},
		{name: "validate", run: func() error { return runValidate([]string{"unexpected"}, &bytes.Buffer{}, &bytes.Buffer{}) }},
		{name: "deploy", run: func() error {
			return runDeploy(context.Background(), []string{"one.orq", "two.orq"}, &bytes.Buffer{}, &bytes.Buffer{})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.run(); err == nil {
				t.Fatal("expected arg validation error")
			}
		})
	}
}

func TestValidateCommandRejectsInvalidPayload(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte(validWorkflowSource()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runValidate([]string{"--workflow", workflowPath, "--payload-json", `{`}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "parse payload json") {
		t.Fatalf("expected payload parse error, got %v", err)
	}
}

func TestCommandErrorPaths(t *testing.T) {
	dir := t.TempDir()
	workflowPath := filepath.Join(dir, "workflow.orq")
	if err := os.WriteFile(workflowPath, []byte(validWorkflowSource()), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ORQFLOW_ROLE", "invalid")
	if err := runServe(context.Background(), nil, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "ORQFLOW_ROLE") {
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
