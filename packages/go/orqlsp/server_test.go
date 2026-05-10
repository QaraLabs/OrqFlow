package orqlsp

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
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
  receive CreateOrderReceiver;
  step validate = ValidateOrder;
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
  receive CreateOrderReceiver;
  step validate = ValidateOrderV2 -> done;
  finish done;
}
`
	for _, tt := range []struct {
		name        string
		linePattern string
		word        string
		wantLine    int
	}{
		{name: "cube", linePattern: "ValidateOrderV2 ->", word: "ValidateOrderV2", wantLine: 13},
		{name: "receiver", linePattern: "receive CreateOrderReceiver", word: "CreateOrderReceiver", wantLine: 9},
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

func TestDefinitionResolvesIfGatewayBlock(t *testing.T) {
	text := `syntax = "orq/v1"
package demo.orders.v1

command CreateOrder {
  customer_id: string = 1
}

receiver CreateOrderReceiver {
  accepts CreateOrder
}

flow CreateOrderFlow {
  receive CreateOrderReceiver
  if finish_route when customer_id != "" {
    -> done
    default -> reject
  }
  task review -> finish_route
  finish done
  kill reject
}
`
	location := Definition("file:///tmp/workflow.orq", text, positionOf(t, text, "-> finish_route", "finish_route"))
	if location == nil {
		t.Fatal("expected definition location")
	}
	if location.Range.Start.Line != 13 {
		t.Fatalf("expected if gateway definition, got %+v", location.Range)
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

func lspMessage(payload string) string {
	return "Content-Length: " + strconv.Itoa(len(payload)) + "\r\n\r\n" + payload
}

func positionOf(t *testing.T, text string, linePattern string, word string) Position {
	t.Helper()
	for line, raw := range strings.Split(text, "\n") {
		if !strings.Contains(raw, linePattern) {
			continue
		}
		character := strings.Index(raw, word)
		if character < 0 {
			t.Fatalf("word %q not found in line %q", word, raw)
		}
		return Position{Line: line, Character: character}
	}
	t.Fatalf("line pattern %q not found", linePattern)
	return Position{}
}
