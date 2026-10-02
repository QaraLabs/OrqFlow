package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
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

func TestGenerateGraphAcceptsBindingsAndRejectsUnknownJSONFields(t *testing.T) {
	graphPath := filepath.Join("..", "..", "examples", "migration", "order.orq.json")
	bindingsPath := filepath.Join(t.TempDir(), "bindings.json")
	if err := os.WriteFile(bindingsPath, []byte(`{"imports":[{"path":"net/http","alias":"http"}],"services":{"charge-payment":{"input":"http.Request","output":"http.Response"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := run([]string{"generate", graphPath, out, "--bindings", bindingsPath}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(out, "workflow", "workflow.gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "Run(context.Context, http.Request) (http.Response, error)") {
		t.Fatalf("typed service missing:\n%s", raw)
	}
	if err := os.WriteFile(bindingsPath, []byte(`{"surprise":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"generate", graphPath, t.TempDir(), "--bindings", bindingsPath}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("unknown binding field error=%v", err)
	}
	contract := writeContract(t)
	if err := run([]string{"generate", contract, t.TempDir(), "--bindings", bindingsPath}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "only for native graph") {
		t.Fatalf("contract bindings error=%v", err)
	}
}

func TestDiffCommandReportsExecutableAndPresentationChanges(t *testing.T) {
	before, err := readGraph(filepath.Join("..", "..", "examples", "migration", "order.orq.json"))
	if err != nil {
		t.Fatal(err)
	}
	after := before
	after.Blocks = append([]orqgraph.BlockSpec(nil), before.Blocks...)
	for i := range after.Blocks {
		if after.Blocks[i].Position != nil {
			position := *after.Blocks[i].Position
			position.X += 10
			after.Blocks[i].Position = &position
			after.Blocks[i].Title += " moved"
			break
		}
	}
	for i := range after.Blocks {
		if after.Blocks[i].Kind == orqgraph.BlockKindExclusiveGateway && len(after.Blocks[i].Outgoing) > 0 {
			after.Blocks[i].Outgoing = append([]orqgraph.FlowEdgeSpec(nil), after.Blocks[i].Outgoing...)
			after.Blocks[i].Outgoing[0].Condition = "amount > 1"
			after.Blocks[i].Outgoing[0], after.Blocks[i].Outgoing[1] = after.Blocks[i].Outgoing[1], after.Blocks[i].Outgoing[0]
			break
		}
	}
	paths := []string{filepath.Join(t.TempDir(), "before.orq.json"), filepath.Join(t.TempDir(), "after.orq.json")}
	for i, graph := range []orqgraph.WorkflowDefinition{before, after} {
		raw, e := json.Marshal(graph)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(paths[i], raw, 0o644); e != nil {
			t.Fatal(e)
		}
	}
	var output bytes.Buffer
	if err := run([]string{"diff", paths[0], paths[1]}, &output, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	var diff orqgraph.Diff
	if err := json.Unmarshal(output.Bytes(), &diff); err != nil {
		t.Fatal(err)
	}
	if !diff.ExecutableChanged || !diff.PresentationChanged {
		t.Fatalf("diff=%+v", diff)
	}
	for _, test := range []struct {
		args []string
		want string
	}{{[]string{"diff"}, "accepts 2 arg(s)"}, {[]string{"diff", writeContract(t), writeContract(t)}, "native .orq.json"}} {
		if err := run(test.args, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("args %v error=%v", test.args, err)
		}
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

func TestCLIAdditionalInputResolutionBranches(t *testing.T) {
	if _, err := resolveOrqcCheckInput(nil, "", false); err == nil {
		t.Fatal("check accepted missing path")
	}
	if _, err := resolveOrqcCheckInput([]string{"a"}, "b", true); err == nil {
		t.Fatal("check accepted two inputs")
	}
	if _, _, err := resolveOrqcGenerateInputs(nil, "", "", false, false); err == nil {
		t.Fatal("generate accepted missing path")
	}
	if _, _, err := resolveOrqcGenerateInputs([]string{"a"}, "b", "", true, false); err == nil {
		t.Fatal("generate accepted conflicting input")
	}
	if _, _, err := resolveOrqcCompatibilityInputs(nil, "", "", false, false); err == nil || !strings.Contains(err.Error(), "old workflow path is required") {
		t.Fatalf("old path error=%v", err)
	}
	if _, _, err := resolveOrqcCompatibilityInputs([]string{"old"}, "", "", false, false); err == nil || !strings.Contains(err.Error(), "new workflow path is required") {
		t.Fatalf("new path error=%v", err)
	}
	if _, _, err := resolveOrqcCompatibilityInputs([]string{"old", "new"}, "", "other", false, true); err == nil {
		t.Fatal("compatibility accepted conflicting new path")
	}
}

func TestGenerateCommandReportsBindingInputErrorsAndGeneratesContracts(t *testing.T) {
	graphPath := filepath.Join("..", "..", "examples", "migration", "order.orq.json")
	missing := filepath.Join(t.TempDir(), "missing.json")
	if err := run([]string{"generate", graphPath, t.TempDir(), "--bindings", missing}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "read bindings") {
		t.Fatalf("missing bindings error=%v", err)
	}
	for _, tc := range []struct{ name, contents, want string }{{"bad JSON", "{", "decode bindings"}, {"trailing JSON", `{} {}`, "expected one JSON value"}} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bindings.json")
			if err := os.WriteFile(path, []byte(tc.contents), 0o600); err != nil {
				t.Fatal(err)
			}
			err := run([]string{"generate", graphPath, t.TempDir(), "--bindings", path}, &bytes.Buffer{}, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error=%v", err)
			}
		})
	}
	blank := filepath.Join(t.TempDir(), "empty.json")
	if err := os.WriteFile(blank, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"generate", graphPath, t.TempDir(), "--bindings="}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "requires a JSON file") {
		t.Fatalf("empty binding flag error=%v", err)
	}
	if err := run([]string{"generate", "examples/migration/order.bpmn", t.TempDir(), "--bindings", blank}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "native .orq.json") {
		t.Fatalf("BPMN binding error=%v", err)
	}
	out := t.TempDir()
	if err := run([]string{"generate", writeContract(t), out}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "ordersv1", "contract.gen.go")); err != nil {
		t.Fatal(err)
	}
}

func TestReadGraphAndOutputHelpersCoverErrors(t *testing.T) {
	if _, err := readGraph(filepath.Join(t.TempDir(), "missing.orq.json")); err == nil {
		t.Fatal("readGraph accepted missing file")
	}
	invalid := filepath.Join(t.TempDir(), "invalid.orq.json")
	if err := os.WriteFile(invalid, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readGraph(invalid); err == nil {
		t.Fatal("readGraph accepted invalid graph")
	}
	if err := distinctPaths("", ""); err != nil {
		t.Fatal(err)
	}
	same := filepath.Join(t.TempDir(), "same")
	if err := distinctPaths(same, filepath.Join(filepath.Dir(same), ".", filepath.Base(same))); err == nil {
		t.Fatal("accepted duplicate paths")
	}
	parent := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(parent, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeOutput(filepath.Join(parent, "child"), nil); err == nil {
		t.Fatal("writeOutput accepted file parent")
	}
}

func TestCheckAndDiffCommandErrorPaths(t *testing.T) {
	invalidGraph := filepath.Join(t.TempDir(), "invalid.orq.json")
	if err := os.WriteFile(invalidGraph, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"check", invalidGraph}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("check accepted invalid graph")
	}
	if err := run([]string{"check", filepath.Join(t.TempDir(), "missing.orq")}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("check accepted missing contract")
	}
	invalidContract := writeContractContent(t, `syntax = "orq/v1";
package broken;
type Value {
  id: Missing = 1;
}
`)
	if err := run([]string{"check", invalidContract}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("check accepted unresolved contract type")
	}
	validGraph := filepath.Join("..", "..", "examples", "migration", "order.orq.json")
	if err := run([]string{"diff", filepath.Join(t.TempDir(), "missing.orq.json"), validGraph}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "read before graph") {
		t.Fatalf("diff before graph error=%v", err)
	}
	if err := run([]string{"diff", validGraph, invalidGraph}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "read after graph") {
		t.Fatalf("diff after graph error=%v", err)
	}
	if err := run([]string{"diff", writeContract(t), writeContract(t)}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "native .orq.json") {
		t.Fatalf("diff DSL error=%v", err)
	}
}

func TestCompatibilityCommandParseAndValidationErrors(t *testing.T) {
	valid := writeContract(t)
	invalidSyntax := writeContractContent(t, "this is not an Orq contract")
	invalidContract := writeContractContent(t, `syntax = "orq/v1";
package broken;
option go_package = "example.com/pkg;pkg";
command Bad {
  value: Missing = 1;
}
`)
	missing := filepath.Join(t.TempDir(), "missing.orq")
	for _, tc := range []struct{ old, new, want string }{{missing, valid, "parse old contract"}, {invalidSyntax, valid, "parse old contract"}, {valid, missing, "parse new contract"}, {valid, invalidSyntax, "parse new contract"}, {invalidContract, valid, "validate old contract"}, {valid, invalidContract, "validate new contract"}} {
		if err := runCompatibility([]string{tc.old, tc.new}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("compat %q -> %q err=%v", tc.old, tc.new, err)
		}
	}
}

func TestImportBPMNDefaultOutputAndReportsOnFailure(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "demo.bpmn")
	if err := os.WriteFile(input, []byte(simpleBPMN), 0o600); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := run([]string{"import-bpmn", input, "--report", filepath.Join(dir, "default.report.json")}, &output, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"import-bpmn", input, filepath.Join(dir, "writer.orq.json")}, failedWriter{}, &bytes.Buffer{}); err == nil {
		t.Fatal("import swallowed stdout error")
	}
	if _, err := os.Stat(filepath.Join(dir, "demo.orq.json")); err != nil {
		t.Fatal(err)
	}
	if err := distinctPaths(input, filepath.Join(dir, "x"), filepath.Join(dir, "x")); err == nil {
		t.Fatal("accepted output/report collision")
	}
	if err := run([]string{"import-bpmn", filepath.Join(dir, "missing.bpmn")}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("accepted missing BPMN")
	}
	if err := run([]string{"import-bpmn", input, "--out", filepath.Join(dir, "blocked", "graph.orq.json"), "--report", filepath.Join(dir, "blocked")}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("accepted report path that blocks graph output")
	}
}

func TestMainEntrypointHelpInSubprocess(t *testing.T) {
	if os.Getenv("ORQC_TEST_MAIN") == "1" {
		os.Args = []string{"orqc"}
		main()
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=TestMainEntrypointHelpInSubprocess")
	cmd.Env = append(os.Environ(), "ORQC_TEST_MAIN=1")
	if output, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(output), "Compile Orq Contract files") {
		t.Fatalf("main help: err=%v output=%s", err, output)
	}
}

type failedWriter struct{}

func (failedWriter) Write([]byte) (int, error) { return 0, os.ErrPermission }

func TestCLIPropagatesOutputAndGraphValidationErrors(t *testing.T) {
	before := filepath.Join("..", "..", "examples", "migration", "order.orq.json")
	if err := run([]string{"diff", before, before}, failedWriter{}, &bytes.Buffer{}); err == nil {
		t.Fatal("diff swallowed output error")
	}
	if err := runCheck([]string{before}, failedWriter{}, &bytes.Buffer{}); err == nil {
		t.Fatal("check swallowed output error")
	}
	brokenGraph := filepath.Join(t.TempDir(), "broken.orq.json")
	if err := os.WriteFile(brokenGraph, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"generate", brokenGraph, t.TempDir()}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("generate accepted malformed graph")
	}
	bindings := filepath.Join(t.TempDir(), "bindings.json")
	if err := os.WriteFile(bindings, []byte(`{"services":{"not-a-topic":{"input":"x.T","output":"x.O"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"generate", before, t.TempDir(), "--bindings", bindings}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("generate accepted unknown topic")
	}
	if err := run([]string{"generate", writeContractContent(t, "not a contract"), t.TempDir()}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("generate accepted invalid contract")
	}
	if err := run([]string{"generate", before, t.TempDir()}, failedWriter{}, &bytes.Buffer{}); err == nil {
		t.Fatal("generate swallowed output error")
	}
}

func TestMainEntrypointDirectHelp(t *testing.T) {
	previous := os.Args
	defer func() { os.Args = previous }()
	os.Args = []string{"orqc"}
	main()
}

func TestRunAndExitReportsFailureWithoutExitingTestProcess(t *testing.T) {
	var stderr bytes.Buffer
	called := 0
	runAndExit([]string{"unknown-command"}, &bytes.Buffer{}, &stderr, func(code int) {
		if code != 1 {
			t.Errorf("exit code=%d", code)
		}
		called++
	})
	if called != 1 || stderr.Len() == 0 {
		t.Fatalf("exit called %d times, stderr=%q", called, stderr.String())
	}
	called = 0
	runAndExit(nil, &bytes.Buffer{}, &stderr, func(int) { called++ })
	if called != 0 {
		t.Fatalf("successful invocation called exit %d times", called)
	}
}

func TestBPMNReadAndImportErrorOutputs(t *testing.T) {
	dir := t.TempDir()
	invalid := filepath.Join(dir, "invalid.bpmn")
	if err := os.WriteFile(invalid, []byte("<bad xml"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readGraph(invalid); err == nil {
		t.Fatal("readGraph accepted malformed BPMN")
	}
	input := filepath.Join(dir, "valid.bpmn")
	if err := os.WriteFile(input, []byte(simpleBPMN), 0o600); err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(dir, "file")
	if err := os.WriteFile(parent, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"import-bpmn", input, "--out", filepath.Join(parent, "graph.orq.json")}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("import swallowed output write error")
	}
	reportParent := filepath.Join(dir, "report-file")
	if err := os.WriteFile(reportParent, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"import-bpmn", input, "--report", filepath.Join(reportParent, "report.json")}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("import swallowed report write error")
	}
	unsupported := filepath.Join(dir, "unsupported.bpmn")
	unsupportedXML := strings.Replace(simpleBPMN, `<serviceTask id="work" camunda:type="external" camunda:topic="demo-work"/>`, `<scriptTask id="work" scriptFormat="javascript"><script>sideEffect()</script></scriptTask>`, 1)
	if err := os.WriteFile(unsupported, []byte(unsupportedXML), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"import-bpmn", unsupported, "--report", filepath.Join(dir, "unsupported.report.json")}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("import accepted unsupported script")
	}
}

func TestCompatibilityRejectsConflictingOldInput(t *testing.T) {
	if _, _, err := resolveOrqcCompatibilityInputs([]string{"old", "new"}, "other", "", true, false); err == nil || !strings.Contains(err.Error(), "positional old.orq or --old") {
		t.Fatalf("old conflict=%v", err)
	}
}
