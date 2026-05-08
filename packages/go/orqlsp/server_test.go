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
option sdk = "go";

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
option sdk = "go";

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
option sdk = "go";

wat CreateOrderReceiver;
`)
	if len(diagnostics) == 0 {
		t.Fatalf("expected parse diagnostics, got %+v", diagnostics)
	}
	last := diagnostics[len(diagnostics)-1]
	if last.Range.Start.Line != 4 {
		t.Fatalf("expected parse error on invalid statement line, got %+v", last.Range)
	}
}

func TestAnalyzeReportsDeprecatedWarning(t *testing.T) {
	diagnostics := Analyze(`syntax = "orq/v1";
package demo.orders.v1;
option sdk = "go";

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

func TestServerPublishesDiagnostics(t *testing.T) {
	input := lspMessage(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`) +
		lspMessage(`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"file:///tmp/workflow.orq","text":"syntax = \"orq/v1\";\npackage demo.orders.v1;\noption sdk = \"go\";\nreciever Bad {\n}\n"}}}`) +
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

func lspMessage(payload string) string {
	return "Content-Length: " + strconv.Itoa(len(payload)) + "\r\n\r\n" + payload
}
