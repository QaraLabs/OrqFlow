package orqlsp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

type failedWriter struct{}

func (failedWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestCoverageProtocolFailuresAndServerBranches(t *testing.T) {
	for _, input := range []string{"", "X: value\r\n\r\n", "Content-Length: nope\r\n\r\n", "Content-Length: 5\r\n\r\nabc"} {
		_, err := readMessage(bufio.NewReader(strings.NewReader(input)))
		if err == nil {
			t.Errorf("readMessage(%q) unexpectedly succeeded", input)
		}
	}
	if err := writeMessage(failedWriter{}, responseMessage{}); err == nil {
		t.Fatal("writer failure was swallowed")
	}
	if _, ok := filePathFromURI("http://example.com/x.orq"); ok {
		t.Fatal("non-file URI accepted")
	}
	if _, ok := filePathFromURI("file://"); ok {
		t.Fatal("empty file URI accepted")
	}
	if _, ok := filePathFromURI("file:///tmp/x.orq"); !ok {
		t.Fatal("valid file URI rejected")
	}
	if _, err := DecodeMessages([]byte("Content-Length: bad\r\n\r\n")); err == nil {
		t.Fatal("invalid frame should fail decode")
	}
	input := lspMessage("not json") + lspMessage(`{"jsonrpc":"2.0","id":1,"method":"unknown"}`) +
		lspMessage(`{"jsonrpc":"2.0","id":2,"method":"textDocument/didChange","params":{"textDocument":{"uri":"file:///tmp/x"},"contentChanges":[]}}`) +
		lspMessage(`{"jsonrpc":"2.0","id":3,"method":"textDocument/didChange","params":{"textDocument":{"uri":"file:///tmp/x"},"contentChanges":[{"text":""}]}}`) +
		lspMessage(`{"jsonrpc":"2.0","id":4,"method":"shutdown"}`) + lspMessage(`{"jsonrpc":"2.0","method":"exit"}`)
	var output bytes.Buffer
	if err := NewServer(strings.NewReader(input), &output).Run(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "method not found") {
		t.Fatalf("unknown request was not rejected: %s", output.String())
	}
	if err := NewServer(strings.NewReader("Content-Length: 2\r\n\r\n{"), io.Discard).Run(); err == nil {
		t.Fatal("malformed stream should fail")
	}
}

func TestCoveragePositionAndReferenceUtilities(t *testing.T) {
	line := indexedLine{Raw: "a😀z"}
	for _, tc := range []struct {
		n, want int
		ok      bool
	}{{-1, 0, false}, {0, 0, true}, {1, 1, true}, {2, 1, true}, {3, 5, true}, {4, 6, true}} {
		got, ok := line.byteOffset(tc.n)
		if got != tc.want || ok != tc.ok {
			t.Errorf("byteOffset(%d) = %d, %v", tc.n, got, ok)
		}
	}
	if got := line.utf16Offset(1); got != 1 {
		t.Fatalf("utf16Offset = %d", got)
	}
	if _, ok := (documentIndex{Lines: []indexedLine{{Raw: ""}}}).wordAtPosition(Position{Line: 0, Character: 0}); ok {
		t.Fatal("empty line has no identifier")
	}
	if _, ok := (documentIndex{Lines: []indexedLine{{Raw: "abc"}}}).wordAtPosition(Position{Line: 0, Character: 8}); ok {
		t.Fatal("out of range position accepted")
	}
	if _, ok := (documentIndex{Lines: []indexedLine{{Raw: "abc"}}}).wordAtPosition(Position{Line: -1, Character: 0}); ok {
		t.Fatal("negative line accepted")
	}
	if got := symbolKindOrDefault(0); got != 19 {
		t.Fatalf("default symbol kind = %d", got)
	}
	if got := symbolKindOrDefault(6); got != 6 {
		t.Fatalf("explicit symbol kind = %d", got)
	}
	if !insideString(`x "a\" b`) || insideString(`x "a" b`) {
		t.Fatal("insideString mishandled quotes")
	}
	if got := deprecatedReasonFromLine(`@deprecated(reason="use new")`); got != "use new" {
		t.Fatalf("reason = %q", got)
	}
	for _, input := range []string{"@deprecated", `@deprecated(reason=bad)`, `@deprecated(reason="unfinished`} {
		_ = deprecatedReasonFromLine(input)
	}
	if _, _, ok := blockHeader("package p {"); ok {
		t.Fatal("non-declaration matched block header")
	}
	if _, _, ok := blockHeader("flow {"); ok {
		t.Fatal("nameless declaration matched block header")
	}
	if _, _, ok := cubeErrorDeclaration("error Not-An-Identifier;"); ok {
		t.Fatal("invalid error declaration matched")
	}
	if _, _, ok := cubeErrorDeclaration("error E;"); !ok {
		t.Fatal("valid cube error declaration did not match")
	}
}

func TestCoverageImportCandidateUtilities(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "repo")
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	contracts := filepath.Join(root, "contracts")
	if err := os.MkdirAll(contracts, 0o755); err != nil {
		t.Fatal(err)
	}
	imported := filepath.Join(contracts, "types.orq")
	if err := os.WriteFile(imported, []byte("syntax = \"orq/v1\";\npackage p;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	consumer := filepath.Join(root, "flows", "main.orq")
	if err := os.MkdirAll(filepath.Dir(consumer), 0o755); err != nil {
		t.Fatal(err)
	}
	text := "syntax = \"orq/v1\";\npackage p;\nimport \"../contracts/types.orq\" types;\n"
	if err := os.WriteFile(consumer, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := orqcontract.ParseBytes([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	if !documentImportsPath(root, filepath.Dir(consumer), doc, imported) {
		t.Fatal("relative import not resolved")
	}
	if importMatchesPath(root, filepath.Dir(consumer), "", imported) {
		t.Fatal("empty import matched")
	}
	if !importMatchesPath(root, filepath.Dir(consumer), "https://host/contracts/types.orq@v1", imported) {
		t.Fatal("remote suffix path not resolved")
	}
	if importMatchesPath(root, filepath.Dir(consumer), "host/elsewhere.orq", imported) {
		t.Fatal("unrelated remote path matched")
	}
	if resolvedFilesContain([]orqcontract.ResolvedFile{}, imported) {
		t.Fatal("empty resolved set contains path")
	}
	if sameFilePath(imported, filepath.Join(filepath.Dir(imported), ".", "types.orq")) == false {
		t.Fatal("clean paths differ")
	}
	if workspaceRoot(filepath.Join(root, "flows")) != root {
		t.Fatal("workspace root not located")
	}
	if workspaceRoot(dir) != dir {
		t.Fatal("workspace without git should return input directory")
	}
}

func TestCoverageHandlerAndDefinitionResultVariants(t *testing.T) {
	var out bytes.Buffer
	s := NewServer(strings.NewReader(""), &out)
	id := json.RawMessage(`1`)
	for _, msg := range []requestMessage{
		{ID: id, Method: "initialize"},
		{ID: id, Method: "shutdown"},
		{ID: id, Method: "textDocument/didOpen", Params: json.RawMessage(`bad`)},
		{ID: id, Method: "textDocument/didChange", Params: json.RawMessage(`bad`)},
		{ID: id, Method: "textDocument/didSave", Params: json.RawMessage(`bad`)},
		{ID: id, Method: "textDocument/definition", Params: json.RawMessage(`bad`)},
		{ID: id, Method: "textDocument/references", Params: json.RawMessage(`bad`)},
		{ID: id, Method: "textDocument/documentSymbol", Params: json.RawMessage(`bad`)},
		{Method: "unknown-notification"},
	} {
		if err := s.handle(msg); err != nil {
			t.Fatalf("handle %s: %v", msg.Method, err)
		}
	}
	text := "syntax = \"orq/v1\";\npackage p;\ncommand Input {\n id: string = 1;\n}\nflow Flow {\n start R -> task;\n task task -> end;\n end ok end;\n}"
	if got := DefinitionResult("file:///tmp/x", text, Position{Line: 0, Character: 0}); got != nil {
		t.Fatalf("definition outside word = %#v", got)
	}
	if got := References("file:///tmp/x", text, Position{Line: 0, Character: 0}, false); got != nil {
		t.Fatalf("references outside word = %#v", got)
	}
	if got := DefinitionResult("file:///tmp/x", text, Position{Line: 2, Character: 8}); got == nil {
		t.Fatal("definition should resolve declaration references")
	}
	if !isLikelyIdentifier("Camel") || isLikelyIdentifier("lower") || isLikelyIdentifier("") {
		t.Fatal("identifier heuristic mismatch")
	}
	if got := firstWord(" \t"); got != "" {
		t.Fatalf("first word = %q", got)
	}
	if got := topLevelSymbolKind("unknown X {"); got != 19 {
		t.Fatalf("default symbol kind = %d", got)
	}
	if got := (documentIndex{Lines: []indexedLine{{Raw: "abc"}}}).fullLineRange(-4); got.Start.Line != 0 {
		t.Fatalf("fallback range = %+v", got)
	}
	if got := (documentIndex{Lines: []indexedLine{{Raw: "abc"}}}).blockEndLine(0); got != 0 {
		t.Fatalf("nonblock end = %d", got)
	}
	if got := (documentIndex{Lines: []indexedLine{{Raw: "{ ", Stripped: "{"}, {Raw: "  }", Stripped: "}"}}}).blockEndLine(0); got != 1 {
		t.Fatalf("block end = %d", got)
	}
	if got := (documentIndex{Lines: []indexedLine{{Raw: "abc"}}}).referenceWords("alias"); len(got) != 1 || got[0] != "alias" {
		t.Fatalf("reference words = %v", got)
	}
	if got := (documentIndex{ReferenceAliases: map[string][]string{"alias": {"A", "B"}}}).referenceWords("alias"); len(got) != 2 {
		t.Fatalf("alias words = %v", got)
	}
	if got := FileURI("/tmp/a b.orq"); !strings.HasPrefix(got, "file://") {
		t.Fatalf("file uri = %q", got)
	}
	if err := writeMessage(io.Discard, make(chan int)); err == nil {
		t.Fatal("marshal error was swallowed")
	}

	index := documentIndex{
		Cubes:    []indexedCube{{StartLine: 1, EndLine: 2, Errors: map[string]indexedDeclaration{"E": {Name: "E"}}}},
		Flows:    []indexedFlow{{StartLine: 3, EndLine: 4, Blocks: map[string]indexedDeclaration{"B": {Name: "B"}}}},
		TopLevel: map[string]indexedDeclaration{"T": {Name: "T"}}, FlowBlocks: map[string]indexedDeclaration{"F": {Name: "F"}},
	}
	for _, tc := range []struct {
		word string
		line int
	}{{"E", 1}, {"B", 3}, {"T", 0}, {"F", 0}, {"none", 0}} {
		_, _ = index.declarationForWordAtPosition(tc.word, Position{Line: tc.line})
	}
}

func TestCoverageServerSavesAndHandlesMalformedParams(t *testing.T) {
	var out bytes.Buffer
	s := NewServer(strings.NewReader(""), &out)
	uri := "file:///tmp/saved.orq"
	if err := s.handle(requestMessage{Method: "textDocument/didOpen", Params: json.RawMessage(`{"textDocument":{"uri":"` + uri + `","text":"syntax = \\\"orq/v1\\\";\\npackage p;\\n"}}`)}); err != nil {
		t.Fatal(err)
	}
	if err := s.handle(requestMessage{Method: "textDocument/didSave", Params: json.RawMessage(`{"textDocument":{"uri":"` + uri + `"}}`)}); err != nil {
		t.Fatal(err)
	}
	if err := s.handle(requestMessage{Method: "textDocument/didSave", Params: json.RawMessage(`{"textDocument":{"uri":"` + uri + `"},"text":""}`)}); err != nil {
		t.Fatal(err)
	}
	if err := s.handle(requestMessage{Method: "textDocument/didChange", Params: json.RawMessage(`{"textDocument":{"uri":"` + uri + `"},"contentChanges":[{"text":"syntax = \\\"orq/v1\\\";\\npackage p;\\n"}]}`)}); err != nil {
		t.Fatal(err)
	}
	if err := NewServer(strings.NewReader(lspMessage(`{"method":"initialize","id":1}`)), failedWriter{}).Run(); err == nil {
		t.Fatal("Run should return writer error")
	}
}

func TestCoverageServerSavePathsWithTypedParams(t *testing.T) {
	var output bytes.Buffer
	s := NewServer(strings.NewReader(""), &output)
	uri := "file:///tmp/saved.orq"
	text := "syntax = \"orq/v1\";\npackage p;\n"
	open, _ := json.Marshal(didOpenParams{TextDocument: textDocumentItem{URI: uri, Text: text}})
	if err := s.handle(requestMessage{Method: "textDocument/didOpen", Params: open}); err != nil {
		t.Fatal(err)
	}
	save, _ := json.Marshal(didSaveParams{TextDocument: textDocumentIdentifier{URI: uri}})
	if err := s.handle(requestMessage{Method: "textDocument/didSave", Params: save}); err != nil {
		t.Fatal(err)
	}
	change, _ := json.Marshal(didChangeParams{TextDocument: versionedTextDocumentIdentifier{URI: uri}, ContentChanges: []textDocumentContentChangeEvent{{Text: text}}})
	if err := s.handle(requestMessage{Method: "textDocument/didChange", Params: change}); err != nil {
		t.Fatal(err)
	}
	if err := s.handle(requestMessage{Method: "textDocument/didChange", Params: json.RawMessage(`{"textDocument":{"uri":"file:///tmp/saved.orq"},"contentChanges":[]}`)}); err != nil {
		t.Fatal(err)
	}
	if err := s.handle(requestMessage{Method: "textDocument/didOpen", Params: open}); err != nil {
		t.Fatal(err)
	}
	if err := NewServer(strings.NewReader(lspMessage(`{"method":"initialize","id":1}`)), failedWriter{}).Run(); err == nil {
		t.Fatal("expected write failure")
	}
}

func TestCoverageDefinitionAndLocationBoundaries(t *testing.T) {
	text := `syntax = "orq/v1";
package p;
command Input {
  id: string = 1;
}
receiver R {
  accepts Input;
}
flow F {
  start R -> work;
  task work -> done;
  end ok done;
}`
	uri := "file:///tmp/workflow.orq"
	for _, position := range []Position{{Line: -1}, {Line: 100}, {Line: 0, Character: 100}, {Line: 1, Character: 0}} {
		if DefinitionResult(uri, text, position) != nil {
			t.Errorf("unexpected definition at %+v", position)
		}
		if refs := References(uri, text, position, true); refs != nil {
			t.Errorf("unexpected references at %+v: %v", position, refs)
		}
	}
	// Resolving a use-site and declaration exercises both location and reference results.
	if got := DefinitionResult(uri, text, Position{Line: 6, Character: 12}); got == nil {
		t.Fatal("receiver type reference should resolve")
	}
	if got := DefinitionResult(uri, text, Position{Line: 10, Character: 10}); got == nil {
		t.Fatal("flow end reference should resolve")
	}
	idx := documentIndex{Lines: []indexedLine{{Raw: "abc"}}}
	if got, ok := idx.wordAtPosition(Position{Line: 0, Character: 3}); !ok || got != "abc" {
		t.Fatalf("end position word = %q, %v", got, ok)
	}
	if _, ok := idx.wordAtPosition(Position{Line: 0, Character: 1}); !ok {
		t.Fatal("inside-word position should resolve")
	}
	if _, ok := idx.wordAtPosition(Position{Line: 0, Character: 5}); ok {
		t.Fatal("past-end position should fail")
	}
	if got := (indexedLine{Raw: "abc"}).utf16Offset(-1); got != 0 {
		t.Fatalf("negative offset = %d", got)
	}
	if got := (documentIndex{Lines: []indexedLine{{Raw: "a"}, {Raw: "b"}}}).fullLineRange(50); got.Start.Line != 0 {
		t.Fatalf("invalid line fallback = %+v", got)
	}
	unused := "syntax = \"orq/v1\";\npackage p;\ncommand Unused {\n id: string = 1;\n}"
	if got := DefinitionResult(uri, unused, Position{Line: 2, Character: 9}); got == nil {
		t.Fatal("unused declaration should resolve to its own location")
	}
	doc, err := orqcontract.ParseBytes([]byte("syntax = \"orq/v1\";\npackage p;\n"))
	if err != nil {
		t.Fatal(err)
	}
	if documentImportsPath("/tmp", "/tmp", doc, "/tmp/x.orq") {
		t.Fatal("document without imports matched a path")
	}
}
