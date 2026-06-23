package orqlsp

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

func TestAnalyzeReportsKeywordTypo(t *testing.T) {
	diagnostics := Analyze(`syntax = "orq/v1";
package demo.orders.v1;

reciever CreateOrderReceiver {
  accepts CreateOrder;
}
`)
	if len(diagnostics) == 0 {
		t.Fatal("expected diagnostics")
	}
	if !strings.Contains(diagnostics[0].Message, `did you mean "receiver"`) {
		t.Fatalf("unexpected diagnostic: %+v", diagnostics[0])
	}
}

func TestAnalyzeDoesNotReportShortFieldNamesAsTypos(t *testing.T) {
	diagnostics := Analyze(`syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  id: string = 1;
}
`)
	if len(diagnostics) != 0 {
		t.Fatalf("expected no diagnostics, got %+v", diagnostics)
	}
}

func TestAnalyzeReportsParserErrorLine(t *testing.T) {
	diagnostics := Analyze(`syntax = "orq/v1";
package demo.orders.v1;

wat CreateOrderReceiver;
`)
	if len(diagnostics) == 0 {
		t.Fatalf("expected parse diagnostics, got %+v", diagnostics)
	}
	last := diagnostics[len(diagnostics)-1]
	if last.Range.Start.Line != 3 {
		t.Fatalf("expected parse error on invalid statement line, got %+v", last.Range)
	}
}

func TestAnalyzeReportsDeprecatedWarning(t *testing.T) {
	diagnostics := Analyze(`syntax = "orq/v1";
package demo.orders.v1;

receiver OldReceiver {
  @deprecated(reason="Use NewReceiver")
  accepts CreateOrder;
}
`)
	found := false
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity == 2 && strings.Contains(diagnostic.Message, "Use NewReceiver") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected deprecated warning, got %+v", diagnostics)
	}
}

func TestAnalyzeDocumentUsesImportingContractContext(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "remote", "add", "origin", "git@github.com:QaraLabs/OrqFlow.git")
	cubesPath := filepath.Join(dir, "cubes.orq")
	cubesText := `syntax = "orq/v1";
package demo.orders.steps.v1;

backends {
  order @default;
}

cube ValidateOrderV2 {
  backend = order;
  input CreateOrder;
  output CreateOrder;
}
`
	if err := os.WriteFile(cubesPath, []byte(cubesText), 0o644); err != nil {
		t.Fatal(err)
	}
	workflowText := `syntax = "orq/v1";
package demo.orders.v1;

import "github.com/QaraLabs/OrqFlow/cubes.orq" steps;

backends {
  order @default;
}

command CreateOrder {
  id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate;
  call validate steps.ValidateOrderV2;
}
`
	if err := os.WriteFile(filepath.Join(dir, "workflow.orq"), []byte(workflowText), 0o644); err != nil {
		t.Fatal(err)
	}
	standalone := Analyze(cubesText)
	if len(standalone) == 0 || !strings.Contains(standalone[len(standalone)-1].Message, "unknown type CreateOrder") {
		t.Fatalf("expected standalone unknown type diagnostic, got %+v", standalone)
	}
	diagnostics := AnalyzeDocument(FileURI(cubesPath), cubesText)
	if len(diagnostics) != 0 {
		t.Fatalf("expected importer context to satisfy cube input/output types, got %+v", diagnostics)
	}
	badText := strings.Replace(cubesText, "cube ValidateOrderV2", "wat ValidateOrderV2", 1)
	diagnostics = AnalyzeDocument(FileURI(cubesPath), badText)
	if len(diagnostics) == 0 {
		t.Fatal("expected parser diagnostics to remain local to the open document")
	}
}

func TestDefinitionResolvesOnErrorToCubeErrorDeclaration(t *testing.T) {
	text := `syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;

  error CustomerNotFound;
  on_error CustomerNotFound -> reject_order;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate;
  call validate ValidateOrder;
}
`
	location := Definition("file:///tmp/workflow.orq", text, positionOf(t, text, "on_error CustomerNotFound", "CustomerNotFound"))
	if location == nil {
		t.Fatal("expected definition location")
	}
	if location.Range.Start.Line != 15 {
		t.Fatalf("expected definition on error declaration line, got %+v", location.Range)
	}
}

func TestDefinitionResolvesTopLevelAndFlowBlockReferences(t *testing.T) {
	text := `syntax = "orq/v1";
package demo.orders.v1;

type UUID = string;

command CreateOrder {
  id: UUID = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

cube ValidateOrderV2 {
  input CreateOrder;
  output CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate;
  call validate ValidateOrderV2 -> done;
  end ok done;
}
`
	for _, tt := range []struct {
		name        string
		linePattern string
		word        string
		wantLine    int
	}{
		{name: "cube", linePattern: "ValidateOrderV2 ->", word: "ValidateOrderV2", wantLine: 13},
		{name: "receiver", linePattern: "start CreateOrderReceiver", word: "CreateOrderReceiver", wantLine: 9},
		{name: "command", linePattern: "input CreateOrder", word: "CreateOrder", wantLine: 5},
		{name: "type", linePattern: "id: UUID", word: "UUID", wantLine: 3},
		{name: "block", linePattern: "-> done", word: "done", wantLine: 21},
	} {
		t.Run(tt.name, func(t *testing.T) {
			location := Definition("file:///tmp/workflow.orq", text, positionOf(t, text, tt.linePattern, tt.word))
			if location == nil {
				t.Fatal("expected definition location")
			}
			if location.Range.Start.Line != tt.wantLine {
				t.Fatalf("unexpected definition for %s: %+v", tt.word, location.Range)
			}
		})
	}
}

func TestDefinitionOnTypeAliasDeclarationReturnsUsages(t *testing.T) {
	text := `syntax = "orq/v1";
package demo.orders.v1;

type UUID = uuid;

entity Customer {
  id: UUID = 1;
}

command CreateOrder {
  customer_id: UUID = 1;
}
`
	result := DefinitionResult("file:///tmp/workflow.orq", text, positionOf(t, text, "type UUID", "UUID"))
	locations, ok := result.([]Location)
	if !ok {
		t.Fatalf("expected definition result to list usages, got %#v", result)
	}
	if got, want := len(locations), 2; got != want {
		t.Fatalf("expected %d usages without the declaration, got %d: %+v", want, got, locations)
	}
	if locations[0].Range.Start.Line != 6 || locations[1].Range.Start.Line != 10 {
		t.Fatalf("unexpected usage locations: %+v", locations)
	}
}

func TestReferencesReturnsTypeAliasDeclarationAndUsages(t *testing.T) {
	text := `syntax = "orq/v1";
package demo.orders.v1;

type UUID = uuid;

entity Customer {
  id: UUID = 1;
}

command CreateOrder {
  customer_id: UUID = 1;
}
`
	locations := References("file:///tmp/workflow.orq", text, positionOf(t, text, "id: UUID", "UUID"), true)
	if got, want := len(locations), 3; got != want {
		t.Fatalf("expected %d references including declaration, got %d: %+v", want, got, locations)
	}
	if locations[0].Range.Start.Line != 3 || locations[1].Range.Start.Line != 6 || locations[2].Range.Start.Line != 10 {
		t.Fatalf("unexpected reference locations: %+v", locations)
	}
}

func TestDefinitionResolvesBackendReferencesAndAliases(t *testing.T) {
	text := `syntax = "orq/v1";
package demo.orders.v1;

backends {
  orders = order, legacy_order @default;
  pricing;
}

command CreateOrder {
  id: string = 1;
}

cube ValidateOrder {
  backend = order;
  input CreateOrder;
  output CreateOrder;
}

cube PriceOrder {
  backend = pricing;
  input CreateOrder;
  output CreateOrder;
}
`
	for _, tt := range []struct {
		name        string
		linePattern string
		word        string
		wantLine    int
	}{
		{name: "source alias", linePattern: "backend = order", word: "order", wantLine: 4},
		{name: "local backend", linePattern: "backend = pricing", word: "pricing", wantLine: 5},
	} {
		t.Run(tt.name, func(t *testing.T) {
			location := Definition("file:///tmp/workflow.orq", text, positionOf(t, text, tt.linePattern, tt.word))
			if location == nil {
				t.Fatal("expected definition location")
			}
			if location.Range.Start.Line != tt.wantLine {
				t.Fatalf("unexpected definition for %s: %+v", tt.word, location.Range)
			}
		})
	}
}

func TestDefinitionResolvesEverySupportedReferenceKind(t *testing.T) {
	text := `syntax = "orq/v1";
package demo.orders.v1;

type UUID = string;

entity Customer {
  id: UUID = 1;
}

enum OrderStatus {
  ORDER_STATUS_PENDING = 1;
}

event OrderCreated {
  customer: Customer = 1;
}

command CreateOrder {
  id: UUID = 1;
  customer: Customer = 2;
  status: OrderStatus = 3;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
  emits OrderCreated;
}

receiver ApproveOrderReceiver {
  accepts CreateOrder;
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
  call validate ValidateOrder -> approval;
  wait approval ApproveOrderReceiver timeout 24h -> review;
  task review ReviewOrder -> route_order;
  choose route_order {
    when status == "retry" -> fan_out;
    default -> reject;
  }
  fork fan_out {
    -> audit;
    -> race_approval;
  }
  join joined wait all {
    audit;
    race_approval;
  } -> poll;
  race race_approval {
    on wait ApproveOrderReceiver -> joined;
    on time 24h -> reject;
  }
  repeat poll timeout 10m -> reject {
    again when status == "pending" after 1m -> validate;
    exit default -> done;
  }
  end failure reject rollback;
  end ok done;
}

layout CreateOrderFlow {
  block start at 0,0;
}
`
	for _, tt := range []struct {
		name        string
		linePattern string
		word        string
		wantLine    int
	}{
		{name: "type alias", linePattern: "id: UUID", word: "UUID", wantLine: 3},
		{name: "entity", linePattern: "customer: Customer", word: "Customer", wantLine: 5},
		{name: "enum", linePattern: "status: OrderStatus", word: "OrderStatus", wantLine: 9},
		{name: "event", linePattern: "emits OrderCreated", word: "OrderCreated", wantLine: 13},
		{name: "command", linePattern: "accepts CreateOrder", word: "CreateOrder", wantLine: 17},
		{name: "receiver entry", linePattern: "start CreateOrderReceiver", word: "CreateOrderReceiver", wantLine: 23},
		{name: "receiver wait", linePattern: "ApproveOrderReceiver timeout", word: "ApproveOrderReceiver", wantLine: 28},
		{name: "cube", linePattern: "ValidateOrder ->", word: "ValidateOrder", wantLine: 32},
		{name: "flow from layout", linePattern: "layout CreateOrderFlow", word: "CreateOrderFlow", wantLine: 42},
		{name: "start block", linePattern: "block start", word: "start", wantLine: 43},
		{name: "call block", linePattern: "-> validate", word: "validate", wantLine: 44},
		{name: "wait block", linePattern: "-> approval", word: "approval", wantLine: 45},
		{name: "task block", linePattern: "-> review", word: "review", wantLine: 46},
		{name: "choose block", linePattern: "-> route_order", word: "route_order", wantLine: 47},
		{name: "fork block", linePattern: "-> fan_out", word: "fan_out", wantLine: 51},
		{name: "join block", linePattern: "-> joined", word: "joined", wantLine: 55},
		{name: "race block", linePattern: "-> race_approval", word: "race_approval", wantLine: 59},
		{name: "repeat block", linePattern: "-> poll", word: "poll", wantLine: 63},
		{name: "end failure block", linePattern: "-> reject", word: "reject", wantLine: 67},
		{name: "end ok block", linePattern: "-> done", word: "done", wantLine: 68},
	} {
		t.Run(tt.name, func(t *testing.T) {
			location := Definition("file:///tmp/workflow.orq", text, positionOf(t, text, tt.linePattern, tt.word))
			if location == nil {
				t.Fatal("expected definition location")
			}
			if location.Range.Start.Line != tt.wantLine {
				t.Fatalf("unexpected definition for %s: %+v", tt.word, location.Range)
			}
		})
	}
}

func TestDefinitionResolvesChooseGatewayBlock(t *testing.T) {
	text := `syntax = "orq/v1"
package demo.orders.v1

command CreateOrder {
  customer_id: string = 1
}

receiver CreateOrderReceiver {
  accepts CreateOrder
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> review
  task review -> finish_route
  choose finish_route {
    when customer_id != "" -> done
    default -> failed
  }
  end ok done
  end failure failed
}
`
	location := Definition("file:///tmp/workflow.orq", text, positionOf(t, text, "-> finish_route", "finish_route"))
	if location == nil {
		t.Fatal("expected definition location")
	}
	if location.Range.Start.Line != 14 {
		t.Fatalf("expected choose gateway definition, got %+v", location.Range)
	}
}

func TestDefinitionAndReferencesResolveLayoutKebabBlockAliases(t *testing.T) {
	text := `syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate_v2;
  call validate_v2 ValidateOrder -> done;
  end ok done;
}

layout CreateOrderFlow {
  block validate-v2 at 120,0;
}
`
	position := positionOf(t, text, "block validate-v2", "validate-v2")
	location := Definition("file:///tmp/workflow.orq", text, position)
	if location == nil {
		t.Fatal("expected definition location")
	}
	if location.Range.Start.Line != 18 {
		t.Fatalf("expected layout alias to resolve to call block declaration, got %+v", location.Range)
	}
	locations := References("file:///tmp/workflow.orq", text, position, true)
	if got, want := len(locations), 3; got != want {
		t.Fatalf("expected %d references for raw and kebab block names, got %d: %+v", want, got, locations)
	}
	if locations[0].Range.Start.Line != 17 || locations[1].Range.Start.Line != 18 || locations[2].Range.Start.Line != 23 {
		t.Fatalf("unexpected layout alias reference locations: %+v", locations)
	}
}

func TestDocumentSymbolsUseContractMetadataKinds(t *testing.T) {
	text := `syntax = "orq/v1";
package demo.orders.v1;

backends {
  orders @default;
  pricing;
}

command CreateOrder {
  id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> validate;
  call validate ValidateOrder -> done;
  end ok done;
}
`
	symbols := DocumentSymbols(text)
	backendsSymbol := findDocumentSymbol(symbols, "backends")
	if backendsSymbol == nil {
		t.Fatalf("expected backends document symbol, got %+v", symbols)
	}
	if backendsSymbol.Kind != int(symbolKindForTopLevel(t, orqcontract.KeywordBackends)) {
		t.Fatalf("backends symbol kind = %d, want %d", backendsSymbol.Kind, symbolKindForTopLevel(t, orqcontract.KeywordBackends))
	}
	flowSymbol := findDocumentSymbol(symbols, "CreateOrderFlow")
	if flowSymbol == nil {
		t.Fatalf("expected flow document symbol, got %+v", symbols)
	}
	if flowSymbol.Kind != int(symbolKindForTopLevel(t, orqcontract.KeywordFlow)) {
		t.Fatalf("flow symbol kind = %d, want %d", flowSymbol.Kind, symbolKindForTopLevel(t, orqcontract.KeywordFlow))
	}
	validateSymbol := findDocumentSymbol(flowSymbol.Children, "validate")
	if validateSymbol == nil {
		t.Fatalf("expected validate child symbol, got %+v", flowSymbol.Children)
	}
	serviceMetadata, ok := orqcontract.FlowStepMetadata(orqcontract.FlowStepKindService)
	if !ok {
		t.Fatal("expected service step metadata")
	}
	if validateSymbol.Kind != int(serviceMetadata.LSPSymbolKind) {
		t.Fatalf("validate symbol kind = %d, want %d", validateSymbol.Kind, serviceMetadata.LSPSymbolKind)
	}
}

func TestDefinitionIgnoresBracesInCommentsWhenIndexingCubeErrors(t *testing.T) {
	text := `syntax = "orq/v1";
package demo.orders.v1;

command CreateOrder {
  id: string = 1;
}

cube ValidateOrder {
  input CreateOrder;
  output CreateOrder;
  // } comment brace must not close the cube
  error CustomerNotFound;
  // { comment brace must not reopen the cube
  on_error CustomerNotFound -> reject_order;
}
`
	location := Definition("file:///tmp/workflow.orq", text, positionOf(t, text, "on_error CustomerNotFound", "CustomerNotFound"))
	if location == nil {
		t.Fatal("expected definition location")
	}
	if location.Range.Start.Line != 11 {
		t.Fatalf("expected definition on error declaration line, got %+v", location.Range)
	}
}

func TestDefinitionUsesUTF16PositionWithNonASCIIBeforeTarget(t *testing.T) {
	text := `syntax = "orq/v1"
package demo.orders.v1

receiver CreateOrderReceiver {
  accepts CreateOrder
}

command CreateOrder {
  id: string = 1
}

flow CreateOrderFlow {
  start CreateOrderReceiver -> finish_route
  choose finish_route {
    when label == "Заказ принят" -> done
    default -> failed
  }
  end ok done
  end failure failed
}
`
	location := Definition("file:///tmp/workflow.orq", text, positionOf(t, text, `label == "Заказ принят"`, "done"))
	if location == nil {
		t.Fatal("expected definition location")
	}
	if location.Range.Start.Line != 17 || location.Range.Start.Character != 9 {
		t.Fatalf("expected end block range in UTF-16 coordinates, got %+v", location.Range)
	}
}

func TestAnalyzeReportsUTF16DiagnosticRanges(t *testing.T) {
	text := "syntax = \"orq/v1\";\npackage demo.orders.v1;\n\n  Привет reciever Bad {\n}\n"
	diagnostics := Analyze(text)
	if len(diagnostics) == 0 {
		t.Fatal("expected diagnostics")
	}
	last := diagnostics[len(diagnostics)-1]
	if last.Range.Start.Line != 3 || last.Range.End.Character != len([]rune("  Привет reciever Bad {")) {
		t.Fatalf("expected parser diagnostic range in UTF-16 coordinates, got %+v", last.Range)
	}
}

func TestTextMateGrammarKeywordsMatchContractMetadata(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "editors", "vscode", "orqflow-syntax", "syntaxes", "orq.tmLanguage.json"))
	if err != nil {
		t.Fatal(err)
	}
	var grammar any
	if err := json.Unmarshal(raw, &grammar); err != nil {
		t.Fatal(err)
	}
	var matches []string
	collectTextMateMatches(grammar, &matches)
	for _, keyword := range orqcontract.DSLKeywords() {
		if !textMateMatchesKeyword(matches, keyword) {
			t.Fatalf("TextMate grammar is missing DSL keyword %q", keyword)
		}
	}
	if textMateMatchesKeyword(matches, "uses") {
		t.Fatal("TextMate grammar should not include removed keyword uses")
	}
}

func TestServerPublishesDiagnostics(t *testing.T) {
	input := lspMessage(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`) +
		lspMessage(`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"file:///tmp/workflow.orq","text":"syntax = \"orq/v1\";\npackage demo.orders.v1;\nreciever Bad {\n}\n"}}}`) +
		lspMessage(`{"jsonrpc":"2.0","id":2,"method":"shutdown","params":null}`) +
		lspMessage(`{"jsonrpc":"2.0","method":"exit"}`)
	var output bytes.Buffer
	server := NewServer(strings.NewReader(input), &output)
	if err := server.Run(); err != nil {
		t.Fatal(err)
	}
	messages, err := DecodeMessages(output.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	foundDiagnostics := false
	for _, raw := range messages {
		var msg struct {
			Method string `json:"method"`
			Params struct {
				Diagnostics []Diagnostic `json:"diagnostics"`
			} `json:"params"`
		}
		if err := json.Unmarshal(raw, &msg); err != nil {
			t.Fatal(err)
		}
		if msg.Method == "textDocument/publishDiagnostics" {
			foundDiagnostics = true
			if len(msg.Params.Diagnostics) == 0 {
				t.Fatal("expected published diagnostics")
			}
		}
	}
	if !foundDiagnostics {
		t.Fatalf("expected diagnostics notification in %s", output.String())
	}
}

func TestServerRespondsToDefinitionRequest(t *testing.T) {
	text := "syntax = \"orq/v1\";\npackage demo.orders.v1;\n\ncommand CreateOrder {\n  id: string = 1;\n}\n\nreceiver CreateOrderReceiver {\n  accepts CreateOrder;\n}\n\ncube ValidateOrder {\n  input CreateOrder;\n  output CreateOrder;\n\n  error CustomerNotFound;\n  on_error CustomerNotFound -> reject_order;\n}\n"
	input := lspMessage(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`) +
		lspMessage(`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"file:///tmp/workflow.orq","text":`+strconv.Quote(text)+`}}}`) +
		lspMessage(`{"jsonrpc":"2.0","id":2,"method":"textDocument/definition","params":{"textDocument":{"uri":"file:///tmp/workflow.orq"},"position":{"line":16,"character":13}}}`) +
		lspMessage(`{"jsonrpc":"2.0","id":3,"method":"shutdown","params":null}`) +
		lspMessage(`{"jsonrpc":"2.0","method":"exit"}`)
	var output bytes.Buffer
	server := NewServer(strings.NewReader(input), &output)
	if err := server.Run(); err != nil {
		t.Fatal(err)
	}
	messages, err := DecodeMessages(output.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range messages {
		var msg struct {
			ID     int      `json:"id"`
			Result Location `json:"result"`
		}
		if err := json.Unmarshal(raw, &msg); err != nil {
			t.Fatal(err)
		}
		if msg.ID == 2 {
			if msg.Result.Range.Start.Line != 15 {
				t.Fatalf("unexpected definition response: %+v", msg.Result)
			}
			return
		}
	}
	t.Fatalf("expected definition response in %s", output.String())
}

func TestServerRespondsToReferencesRequest(t *testing.T) {
	text := "syntax = \"orq/v1\";\npackage demo.orders.v1;\n\ntype UUID = uuid;\n\ncommand CreateOrder {\n  id: UUID = 1;\n}\n"
	input := lspMessage(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`) +
		lspMessage(`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"file:///tmp/workflow.orq","text":`+strconv.Quote(text)+`}}}`) +
		lspMessage(`{"jsonrpc":"2.0","id":2,"method":"textDocument/references","params":{"textDocument":{"uri":"file:///tmp/workflow.orq"},"position":{"line":6,"character":7},"context":{"includeDeclaration":true}}}`) +
		lspMessage(`{"jsonrpc":"2.0","id":3,"method":"shutdown","params":null}`) +
		lspMessage(`{"jsonrpc":"2.0","method":"exit"}`)
	var output bytes.Buffer
	server := NewServer(strings.NewReader(input), &output)
	if err := server.Run(); err != nil {
		t.Fatal(err)
	}
	messages, err := DecodeMessages(output.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range messages {
		var envelope struct {
			ID int `json:"id"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatal(err)
		}
		if envelope.ID == 2 {
			var msg struct {
				Result []Location `json:"result"`
			}
			if err := json.Unmarshal(raw, &msg); err != nil {
				t.Fatal(err)
			}
			if got, want := len(msg.Result), 2; got != want {
				t.Fatalf("expected %d references, got %d: %+v", want, got, msg.Result)
			}
			if msg.Result[0].Range.Start.Line != 3 || msg.Result[1].Range.Start.Line != 6 {
				t.Fatalf("unexpected references response: %+v", msg.Result)
			}
			return
		}
	}
	t.Fatalf("expected references response in %s", output.String())
}

func findDocumentSymbol(symbols []DocumentSymbol, name string) *DocumentSymbol {
	for index := range symbols {
		if symbols[index].Name == name {
			return &symbols[index]
		}
	}
	return nil
}

func symbolKindForTopLevel(t *testing.T, keyword string) orqcontract.DSLSymbolKind {
	t.Helper()
	for _, metadata := range orqcontract.TopLevelBlockMetadata() {
		if metadata.Keyword == keyword {
			return metadata.LSPSymbolKind
		}
	}
	t.Fatalf("missing metadata for top-level keyword %s", keyword)
	return 0
}

func lspMessage(payload string) string {
	return "Content-Length: " + strconv.Itoa(len(payload)) + "\r\n\r\n" + payload
}

func positionOf(t *testing.T, text string, linePattern string, word string) Position {
	t.Helper()
	index := newDocumentIndex(text)
	for line, raw := range strings.Split(text, "\n") {
		if !strings.Contains(raw, linePattern) {
			continue
		}
		character := strings.Index(raw, word)
		if character < 0 {
			t.Fatalf("word %q not found in line %q", word, raw)
		}
		return Position{Line: line, Character: index.Lines[line].utf16Offset(character)}
	}
	t.Fatalf("line pattern %q not found", linePattern)
	return Position{}
}

func collectTextMateMatches(node any, matches *[]string) {
	switch value := node.(type) {
	case map[string]any:
		if match, ok := value["match"].(string); ok {
			*matches = append(*matches, match)
		}
		for _, child := range value {
			collectTextMateMatches(child, matches)
		}
	case []any:
		for _, child := range value {
			collectTextMateMatches(child, matches)
		}
	}
}

func textMateMatchesKeyword(matches []string, keyword string) bool {
	pattern := regexp.MustCompile(`(^|[^A-Za-z0-9_])` + regexp.QuoteMeta(keyword) + `([^A-Za-z0-9_]|$)`)
	for _, match := range matches {
		if pattern.MatchString(match) {
			return true
		}
	}
	return false
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
	}
}
