package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestRootCommandNoArgsPrintsHelp(t *testing.T) {
	cmd := newRootCommand()
	cmd.SilenceUsage = true
	var output bytes.Buffer
	cmd.SetOut(&output)
	cmd.SetErr(&bytes.Buffer{})

	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if got := output.String(); !strings.Contains(got, "Compile Orq Contract files") || !strings.Contains(got, "check") {
		t.Fatalf("expected root help output, got:\n%s", got)
	}
}

func TestCheckCommandAcceptsPositionalAndLegacyFlagInput(t *testing.T) {
	workflowPath := writeContract(t)

	for _, tt := range []struct {
		name string
		args []string
	}{
		{name: "positional", args: []string{workflowPath}},
		{name: "legacy flag", args: []string{"--in", workflowPath}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cmd := newCheckCommand()
			cmd.SilenceUsage = true
			var output bytes.Buffer
			cmd.SetOut(&output)
			cmd.SetErr(&bytes.Buffer{})
			cmd.SetArgs(tt.args)

			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(output.String(), "contract demo.orders.v1 is valid") {
				t.Fatalf("unexpected check output:\n%s", output.String())
			}
		})
	}
}

func TestCheckCommandRejectsPositionalAndLegacyFlagConflict(t *testing.T) {
	cmd := newCheckCommand()
	cmd.SilenceUsage = true
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"workflow.orq", "--in", "other.orq"})

	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "positional workflow.orq or --in") {
		t.Fatalf("expected input conflict error, got %v", err)
	}
}

func TestGenerateInputResolutionSupportsDefaultsFlagsAndConflicts(t *testing.T) {
	workflowPath := filepath.Join("examples", "orders-mini", "workflow.orq")

	input, out, err := resolveOrqcGenerateInputs(testOrqcCommandWithFlags(t), []string{workflowPath}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if input != workflowPath || out != filepath.Join("examples", "orders-mini", "gen") {
		t.Fatalf("unexpected positional generate resolution: input=%q out=%q", input, out)
	}

	flagOnly := testOrqcCommandWithFlags(t)
	if err := flagOnly.Flags().Set("in", workflowPath); err != nil {
		t.Fatal(err)
	}
	if err := flagOnly.Flags().Set("out", "custom-gen"); err != nil {
		t.Fatal(err)
	}
	input, out, err = resolveOrqcGenerateInputs(flagOnly, nil, workflowPath, "custom-gen")
	if err != nil {
		t.Fatal(err)
	}
	if input != workflowPath || out != "custom-gen" {
		t.Fatalf("unexpected flag generate resolution: input=%q out=%q", input, out)
	}

	conflict := testOrqcCommandWithFlags(t)
	if err := conflict.Flags().Set("out", "flag-gen"); err != nil {
		t.Fatal(err)
	}
	_, _, err = resolveOrqcGenerateInputs(conflict, []string{workflowPath, "pos-gen"}, "", "flag-gen")
	if err == nil || !strings.Contains(err.Error(), "positional outdir or --out") {
		t.Fatalf("expected output conflict error, got %v", err)
	}
}

func TestCompatibilityCommandAcceptsPositionalAndLegacyFlags(t *testing.T) {
	oldPath := writeContract(t)
	newPath := writeContract(t)

	for _, tt := range []struct {
		name string
		args []string
	}{
		{name: "positional", args: []string{oldPath, newPath}},
		{name: "legacy flags", args: []string{"--old", oldPath, "--new", newPath}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cmd := newCompatibilityCommand()
			cmd.SilenceUsage = true
			var output bytes.Buffer
			cmd.SetOut(&output)
			cmd.SetErr(&bytes.Buffer{})
			cmd.SetArgs(tt.args)

			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(output.String(), "is backward compatible") {
				t.Fatalf("unexpected compatibility output:\n%s", output.String())
			}
		})
	}
}

func TestCompatibilityCommandRejectsPositionalAndLegacyFlagConflict(t *testing.T) {
	cmd := newCompatibilityCommand()
	cmd.SilenceUsage = true
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"old.orq", "new.orq", "--new", "other.orq"})

	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "positional new.orq or --new") {
		t.Fatalf("expected new workflow conflict error, got %v", err)
	}
}

func testOrqcCommandWithFlags(t *testing.T) *cobra.Command {
	t.Helper()
	cmd := &cobra.Command{}
	cmd.Flags().String("in", "", "")
	cmd.Flags().String("out", "", "")
	return cmd
}

func writeContract(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "workflow.orq")
	if err := os.WriteFile(path, []byte(`syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo/ordersv1;ordersv1";

command CreateOrder {
  customer_id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
