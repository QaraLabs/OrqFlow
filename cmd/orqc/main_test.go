package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRootCommandNoArgsPrintsHelp(t *testing.T) {
	var output bytes.Buffer
	if err := run(nil, &output, &bytes.Buffer{}); err != nil {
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
			var output bytes.Buffer
			if err := runCheck(tt.args, &output, &bytes.Buffer{}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(output.String(), "contract demo.orders.v1 is valid") {
				t.Fatalf("unexpected check output:\n%s", output.String())
			}
		})
	}
}

func TestCheckCommandRejectsPositionalAndLegacyFlagConflict(t *testing.T) {
	err := runCheck([]string{"workflow.orq", "--in", "other.orq"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "positional workflow.orq or --in") {
		t.Fatalf("expected input conflict error, got %v", err)
	}
}

func TestGenerateInputResolutionSupportsDefaultsFlagsAndConflicts(t *testing.T) {
	workflowPath := filepath.Join("examples", "orders-mini", "workflow.orq")

	input, out, err := resolveOrqcGenerateInputs([]string{workflowPath}, "", "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	if input != workflowPath || out != filepath.Join("examples", "orders-mini", "gen") {
		t.Fatalf("unexpected positional generate resolution: input=%q out=%q", input, out)
	}

	input, out, err = resolveOrqcGenerateInputs(nil, workflowPath, "custom-gen", true, true)
	if err != nil {
		t.Fatal(err)
	}
	if input != workflowPath || out != "custom-gen" {
		t.Fatalf("unexpected flag generate resolution: input=%q out=%q", input, out)
	}

	_, _, err = resolveOrqcGenerateInputs([]string{workflowPath, "pos-gen"}, "", "flag-gen", false, true)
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
			var output bytes.Buffer
			if err := runCompatibility(tt.args, &output, &bytes.Buffer{}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(output.String(), "is backward compatible") {
				t.Fatalf("unexpected compatibility output:\n%s", output.String())
			}
		})
	}
}

func TestCompatibilityCommandRejectsPositionalAndLegacyFlagConflict(t *testing.T) {
	err := runCompatibility([]string{"old.orq", "new.orq", "--new", "other.orq"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "positional new.orq or --new") {
		t.Fatalf("expected new workflow conflict error, got %v", err)
	}
}

func TestCompatibilityCommandReportsTaskBreaks(t *testing.T) {
	baseline := compatibilityContract()
	tests := []struct {
		name    string
		next    string
		wantErr string
	}{
		{
			name: "task output change",
			next: strings.Replace(baseline, `task ReviewOrder {
  input CreateOrder;
  output CreateOrder;
}`, `task ReviewOrder {
  input CreateOrder;
  output OrderCreated;
}`, 1),
			wantErr: "task ReviewOrder output changed from CreateOrder to OrderCreated",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oldPath := writeContractContent(t, baseline)
			newPath := writeContractContent(t, tt.next)
			err := runCompatibility([]string{oldPath, newPath}, &bytes.Buffer{}, &bytes.Buffer{})
			if err == nil {
				t.Fatal("expected compatibility error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("expected error to contain %q, got %v", tt.wantErr, err)
			}
		})
	}
}

func writeContract(t *testing.T) string {
	t.Helper()
	return writeContractContent(t, `syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo/ordersv1;ordersv1";

command CreateOrder {
  customer_id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}
`)
}

func writeContractContent(t *testing.T, source string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "workflow.orq")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func compatibilityContract() string {
	return `syntax = "orq/v1";
package demo.orders.v1;
option go_package = "github.com/acme/demo/ordersv1;ordersv1";

command CreateOrder {
  customer_id: string = 1;
}

event OrderCreated {
  order_id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
  returns OrderCreated;
}

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;
}

task ReviewOrder {
  input CreateOrder;
  output CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate;
  call validate ValidateOrder -> done;
  end ok done returns validate.output;
}
`
}
