package orqlsp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

type Server struct {
	in      *bufio.Reader
	out     io.Writer
	docs    map[string]string
	closing bool
}

func NewServer(in io.Reader, out io.Writer) *Server {
	return &Server{in: bufio.NewReader(in), out: out, docs: map[string]string{}}
}

func (s *Server) Run() error {
	for !s.closing {
		payload, err := readMessage(s.in)
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		var msg requestMessage
		if err := json.Unmarshal(payload, &msg); err != nil {
			continue
		}
		if err := s.handle(msg); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) handle(msg requestMessage) error {
	switch msg.Method {
	case "initialize":
		return s.respond(msg.ID, initializeResult{
			Capabilities: serverCapabilities{
				TextDocumentSync: 1,
			},
		})
	case "shutdown":
		return s.respond(msg.ID, nil)
	case "exit":
		s.closing = true
		return nil
	case "textDocument/didOpen":
		var params didOpenParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return nil
		}
		s.docs[params.TextDocument.URI] = params.TextDocument.Text
		return s.publishDiagnostics(params.TextDocument.URI, params.TextDocument.Text)
	case "textDocument/didChange":
		var params didChangeParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return nil
		}
		if len(params.ContentChanges) == 0 {
			return nil
		}
		text := params.ContentChanges[len(params.ContentChanges)-1].Text
		s.docs[params.TextDocument.URI] = text
		return s.publishDiagnostics(params.TextDocument.URI, text)
	case "textDocument/didSave":
		var params didSaveParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return nil
		}
		text := params.Text
		if text == "" {
			text = s.docs[params.TextDocument.URI]
		}
		return s.publishDiagnostics(params.TextDocument.URI, text)
	default:
		if msg.ID != nil {
			return s.respondError(msg.ID, -32601, "method not found")
		}
		return nil
	}
}

func (s *Server) publishDiagnostics(uri string, text string) error {
	diagnostics := Analyze(text)
	return s.notify("textDocument/publishDiagnostics", publishDiagnosticsParams{URI: uri, Diagnostics: diagnostics})
}

func (s *Server) respond(id json.RawMessage, result any) error {
	return writeMessage(s.out, responseMessage{JSONRPC: "2.0", ID: id, Result: result})
}

func (s *Server) respondError(id json.RawMessage, code int, message string) error {
	return writeMessage(s.out, responseMessage{JSONRPC: "2.0", ID: id, Error: &responseError{Code: code, Message: message}})
}

func (s *Server) notify(method string, params any) error {
	return writeMessage(s.out, notificationMessage{JSONRPC: "2.0", Method: method, Params: params})
}

func Analyze(text string) []Diagnostic {
	diagnostics := typoDiagnostics(text)
	diagnostics = append(diagnostics, deprecatedDiagnostics(text)...)
	doc, err := orqcontract.ParseBytes([]byte(text))
	if err == nil {
		err = orqcontract.Validate(doc)
	}
	if err != nil {
		diagnostics = append(diagnostics, diagnosticFromError(text, err))
	}
	return diagnostics
}

func deprecatedDiagnostics(text string) []Diagnostic {
	var diagnostics []Diagnostic
	for index, raw := range strings.Split(text, "\n") {
		start := strings.Index(raw, "@deprecated")
		if start < 0 || strings.HasPrefix(strings.TrimSpace(raw), "//") {
			continue
		}
		message := "deprecated declaration"
		if reason := deprecatedReasonFromLine(raw[start:]); reason != "" {
			message += ": " + reason
		}
		diagnostics = append(diagnostics, Diagnostic{
			Range:    Range{Start: Position{Line: index, Character: start}, End: Position{Line: index, Character: start + len("@deprecated")}},
			Severity: 2,
			Source:   "orqlsp",
			Message:  message,
		})
	}
	return diagnostics
}

func deprecatedReasonFromLine(line string) string {
	reasonStart := strings.Index(line, `reason=`)
	if reasonStart < 0 {
		return ""
	}
	rest := strings.TrimSpace(line[reasonStart+len(`reason=`):])
	if len(rest) < 2 || rest[0] != '"' {
		return ""
	}
	rest = rest[1:]
	end := strings.Index(rest, `"`)
	if end < 0 {
		return ""
	}
	return rest[:end]
}

func readMessage(in *bufio.Reader) ([]byte, error) {
	length := 0
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok || !strings.EqualFold(name, "Content-Length") {
			continue
		}
		parsed, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return nil, err
		}
		length = parsed
	}
	if length <= 0 {
		return nil, fmt.Errorf("missing Content-Length header")
	}
	payload := make([]byte, length)
	_, err := io.ReadFull(in, payload)
	return payload, err
}

func writeMessage(out io.Writer, msg any) error {
	payload, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Content-Length: %d\r\n\r\n%s", len(payload), payload)
	return err
}

var parserLinePattern = regexp.MustCompile(`line (\d+): (.+)`)

func diagnosticFromError(text string, err error) Diagnostic {
	line := 0
	message := err.Error()
	if match := parserLinePattern.FindStringSubmatch(message); len(match) == 3 {
		if parsed, parseErr := strconv.Atoi(match[1]); parseErr == nil && parsed > 0 {
			line = parsed - 1
		}
		message = match[2]
	}
	return Diagnostic{Range: fullLineRange(text, line), Severity: 1, Source: "orqlsp", Message: message}
}

func typoDiagnostics(text string) []Diagnostic {
	known := []string{"syntax", "package", "option", "type", "entity", "event", "command", "enum", "receiver", "cube", "flow", "layout", "relation", "accepts", "returns", "emits", "idempotency_key", "timeout", "input", "output", "uses", "error", "retry", "max_attempts", "backoff", "receive", "step", "task", "timer", "kill", "finish", "exclusive", "when", "default", "if", "else", "block"}
	knownSet := map[string]struct{}{}
	for _, word := range known {
		knownSet[word] = struct{}{}
	}
	var diagnostics []Diagnostic
	for index, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(stripLineComment(raw))
		if line == "" || strings.HasPrefix(line, "@") || strings.HasPrefix(line, "->") || line == "}" || line == "} else {" {
			continue
		}
		word := firstWord(line)
		if _, ok := knownSet[word]; ok || word == "" || len(word) < 3 || isLikelyIdentifier(word) || isFieldLine(line, word) {
			continue
		}
		if suggestion := closestKeyword(word, known); suggestion != "" {
			start := strings.Index(raw, word)
			diagnostics = append(diagnostics, Diagnostic{
				Range:    Range{Start: Position{Line: index, Character: max(start, 0)}, End: Position{Line: index, Character: max(start, 0) + len(word)}},
				Severity: 2,
				Source:   "orqlsp",
				Message:  fmt.Sprintf("possible typo %q; did you mean %q?", word, suggestion),
			})
		}
	}
	return diagnostics
}

func isFieldLine(line string, word string) bool {
	remainder := strings.TrimSpace(strings.TrimPrefix(line, word))
	return strings.HasPrefix(remainder, ":")
}

func stripLineComment(line string) string {
	inString := false
	for i := 0; i < len(line)-1; i++ {
		if line[i] == '"' && (i == 0 || line[i-1] != '\\') {
			inString = !inString
		}
		if !inString && line[i] == '/' && line[i+1] == '/' {
			return line[:i]
		}
	}
	return line
}

func firstWord(line string) string {
	fields := strings.FieldsFunc(line, func(r rune) bool {
		return r == ' ' || r == '\t' || r == ':' || r == '=' || r == ';' || r == '{' || r == '('
	})
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func isLikelyIdentifier(word string) bool {
	if word == "" {
		return false
	}
	return word[0] >= 'A' && word[0] <= 'Z'
}

func closestKeyword(word string, known []string) string {
	best := ""
	bestDistance := 3
	for _, keyword := range known {
		distance := levenshtein(word, keyword)
		if distance < bestDistance {
			best = keyword
			bestDistance = distance
		}
	}
	return best
}

func levenshtein(a, b string) int {
	previous := make([]int, len(b)+1)
	current := make([]int, len(b)+1)
	for j := range previous {
		previous[j] = j
	}
	for i := 1; i <= len(a); i++ {
		current[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 0
			if a[i-1] != b[j-1] {
				cost = 1
			}
			current[j] = min(current[j-1]+1, previous[j]+1, previous[j-1]+cost)
		}
		previous, current = current, previous
	}
	return previous[len(b)]
}

func fullLineRange(text string, line int) Range {
	lines := strings.Split(text, "\n")
	if line < 0 || line >= len(lines) {
		line = 0
	}
	return Range{Start: Position{Line: line, Character: 0}, End: Position{Line: line, Character: len(lines[line])}}
}

func FileURI(path string) string {
	return (&url.URL{Scheme: "file", Path: path}).String()
}

type requestMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type responseMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *responseError  `json:"error,omitempty"`
}

type responseError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type notificationMessage struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type initializeResult struct {
	Capabilities serverCapabilities `json:"capabilities"`
}

type serverCapabilities struct {
	TextDocumentSync int `json:"textDocumentSync"`
}

type didOpenParams struct {
	TextDocument textDocumentItem `json:"textDocument"`
}

type textDocumentItem struct {
	URI  string `json:"uri"`
	Text string `json:"text"`
}

type didChangeParams struct {
	TextDocument   versionedTextDocumentIdentifier  `json:"textDocument"`
	ContentChanges []textDocumentContentChangeEvent `json:"contentChanges"`
}

type versionedTextDocumentIdentifier struct {
	URI string `json:"uri"`
}

type textDocumentContentChangeEvent struct {
	Text string `json:"text"`
}

type didSaveParams struct {
	TextDocument textDocumentIdentifier `json:"textDocument"`
	Text         string                 `json:"text,omitempty"`
}

type textDocumentIdentifier struct {
	URI string `json:"uri"`
}

type publishDiagnosticsParams struct {
	URI         string       `json:"uri"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}

type Diagnostic struct {
	Range    Range  `json:"range"`
	Severity int    `json:"severity"`
	Source   string `json:"source"`
	Message  string `json:"message"`
}

type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

func DecodeMessages(raw []byte) ([]json.RawMessage, error) {
	reader := bufio.NewReader(bytes.NewReader(raw))
	var messages []json.RawMessage
	for {
		msg, err := readMessage(reader)
		if err != nil {
			if err == io.EOF {
				return messages, nil
			}
			return nil, err
		}
		messages = append(messages, msg)
	}
}
