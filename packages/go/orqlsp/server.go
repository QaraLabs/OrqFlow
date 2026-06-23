// Package orqlsp implements the OrqFlow language server.
package orqlsp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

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
				TextDocumentSync:       1,
				DefinitionProvider:     true,
				ReferencesProvider:     true,
				DocumentSymbolProvider: true,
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
	case "textDocument/definition":
		var params definitionParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return s.respond(msg.ID, nil)
		}
		text := s.docs[params.TextDocument.URI]
		result := DefinitionResult(params.TextDocument.URI, text, params.Position)
		if result == nil {
			return s.respond(msg.ID, nil)
		}
		return s.respond(msg.ID, result)
	case "textDocument/references":
		var params referenceParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return s.respond(msg.ID, nil)
		}
		text := s.docs[params.TextDocument.URI]
		return s.respond(msg.ID, References(params.TextDocument.URI, text, params.Position, params.Context.IncludeDeclaration))
	case "textDocument/documentSymbol":
		var params documentSymbolParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return s.respond(msg.ID, nil)
		}
		return s.respond(msg.ID, DocumentSymbols(s.docs[params.TextDocument.URI]))
	default:
		if msg.ID != nil {
			return s.respondError(msg.ID, -32601, "method not found")
		}
		return nil
	}
}

func (s *Server) publishDiagnostics(uri string, text string) error {
	diagnostics := AnalyzeDocument(uri, text)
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
	return analyzeDocument("", text)
}

func AnalyzeDocument(uri string, text string) []Diagnostic {
	return analyzeDocument(uri, text)
}

func analyzeDocument(uri string, text string) []Diagnostic {
	index := newDocumentIndex(text)
	diagnostics := typoDiagnostics(index)
	diagnostics = append(diagnostics, deprecatedDiagnostics(index)...)
	doc, err := orqcontract.ParseBytes([]byte(text))
	if err != nil {
		diagnostics = append(diagnostics, diagnosticFromError(index, err))
		return diagnostics
	}
	if err := orqcontract.Validate(doc); err != nil {
		if uri != "" && validatesThroughImportingContract(uri) {
			return diagnostics
		}
		diagnostics = append(diagnostics, diagnosticFromError(index, err))
	}
	return diagnostics
}

func Definition(uri string, text string, position Position) *Location {
	result := DefinitionResult(uri, text, position)
	location, _ := result.(*Location)
	return location
}

func DefinitionResult(uri string, text string, position Position) any {
	index := newDocumentIndex(text)
	word, ok := index.wordAtPosition(position)
	if !ok {
		return nil
	}

	if cube := index.cubeAt(position.Line); cube != nil {
		if declaration, ok := cube.Errors[word]; ok {
			return declaration.location(uri)
		}
	}
	if flow := index.flowAt(position.Line); flow != nil {
		if declaration, ok := flow.Blocks[word]; ok {
			return declaration.location(uri)
		}
	}
	if declaration, ok := index.TopLevel[word]; ok {
		if declaration.contains(position) {
			references := References(uri, text, position, false)
			if len(references) > 0 {
				return references
			}
		}
		return declaration.location(uri)
	}
	if declaration, ok := index.Backends[word]; ok {
		if declaration.contains(position) {
			references := References(uri, text, position, false)
			if len(references) > 0 {
				return references
			}
		}
		return declaration.location(uri)
	}
	if declaration, ok := index.FlowBlocks[word]; ok {
		if declaration.contains(position) {
			references := References(uri, text, position, false)
			if len(references) > 0 {
				return references
			}
		}
		return declaration.location(uri)
	}
	return nil
}

func References(uri string, text string, position Position, includeDeclaration bool) []Location {
	index := newDocumentIndex(text)
	word, ok := index.wordAtPosition(position)
	if !ok {
		return nil
	}
	declaration, hasDeclaration := index.declarationForWordAtPosition(word, position)
	if !hasDeclaration {
		return nil
	}
	locations := index.references(uri, index.referenceWords(word))
	if includeDeclaration {
		return locations
	}
	filtered := locations[:0]
	for _, location := range locations {
		if !rangeEqual(location.Range, declaration.Range) {
			filtered = append(filtered, location)
		}
	}
	return filtered
}

func DocumentSymbols(text string) []DocumentSymbol {
	index := newDocumentIndex(text)
	symbols := make([]DocumentSymbol, 0, len(index.TopLevelDeclarations))
	for _, declaration := range index.TopLevelDeclarations {
		symbol := DocumentSymbol{
			Name:           declaration.Name,
			Kind:           int(symbolKindOrDefault(declaration.SymbolKind)),
			Range:          declaration.Range,
			SelectionRange: declaration.Range,
		}
		if flow := index.flowStartingAt(declaration.Range.Start.Line); flow != nil {
			for _, child := range flow.Declarations {
				symbol.Children = append(symbol.Children, DocumentSymbol{
					Name:           child.Name,
					Kind:           int(symbolKindOrDefault(child.SymbolKind)),
					Range:          child.Range,
					SelectionRange: child.Range,
				})
			}
		}
		symbols = append(symbols, symbol)
	}
	return symbols
}

func symbolKindOrDefault(kind orqcontract.DSLSymbolKind) orqcontract.DSLSymbolKind {
	if kind == 0 {
		return orqcontract.DSLSymbolKindObject
	}
	return kind
}

type indexedDeclaration struct {
	Name       string
	Range      Range
	SymbolKind orqcontract.DSLSymbolKind
}

func (d indexedDeclaration) location(uri string) *Location {
	return &Location{URI: uri, Range: d.Range}
}

func (d indexedDeclaration) contains(position Position) bool {
	if position.Line != d.Range.Start.Line || position.Line != d.Range.End.Line {
		return false
	}
	return position.Character >= d.Range.Start.Character && position.Character <= d.Range.End.Character
}

type indexedLine struct {
	Raw      string
	Stripped string
}

func (l indexedLine) byteOffset(character int) (int, bool) {
	if character < 0 {
		return 0, false
	}
	units := 0
	for offset, r := range l.Raw {
		if units >= character {
			return offset, true
		}
		size := utf16.RuneLen(r)
		if size < 0 {
			size = 1
		}
		if units+size > character {
			return offset, true
		}
		units += size
	}
	if units == character {
		return len(l.Raw), true
	}
	return 0, false
}

func (l indexedLine) utf16Offset(byteOffset int) int {
	if byteOffset <= 0 {
		return 0
	}
	units := 0
	for offset, r := range l.Raw {
		if offset >= byteOffset {
			break
		}
		size := utf16.RuneLen(r)
		if size < 0 {
			size = 1
		}
		units += size
	}
	return units
}

type indexedCube struct {
	StartLine int
	EndLine   int
	Errors    map[string]indexedDeclaration
}

type indexedFlow struct {
	StartLine    int
	EndLine      int
	Blocks       map[string]indexedDeclaration
	Declarations []indexedDeclaration
}

type documentIndex struct {
	Lines                []indexedLine
	TopLevel             map[string]indexedDeclaration
	TopLevelDeclarations []indexedDeclaration
	Backends             map[string]indexedDeclaration
	FlowBlocks           map[string]indexedDeclaration
	ReferenceAliases     map[string][]string
	Cubes                []indexedCube
	Flows                []indexedFlow
}

var (
	topLevelDeclarationPattern         = regexp.MustCompile(`^\s*(?:` + keywordAlternation(orqcontract.TopLevelBlockKeywords()) + `)\s+([A-Za-z_][A-Za-z0-9_]*)\b`)
	namelessTopLevelDeclarationPattern = regexp.MustCompile(`^\s*(` + keywordAlternation(namelessTopLevelBlockKeywords()) + `)\s*\{`)
	flowBlockPatterns                  = compileFlowBlockPatterns()
	cubeErrorPattern                   = regexp.MustCompile(`^\s*error\s+([A-Za-z_][A-Za-z0-9_]*)\s*;?\s*$`)
)

type flowBlockDeclarationPattern struct {
	Pattern    *regexp.Regexp
	FixedName  string
	SymbolKind orqcontract.DSLSymbolKind
}

func newDocumentIndex(text string) documentIndex {
	rawLines := strings.Split(text, "\n")
	index := documentIndex{
		Lines:            make([]indexedLine, len(rawLines)),
		TopLevel:         map[string]indexedDeclaration{},
		Backends:         map[string]indexedDeclaration{},
		FlowBlocks:       map[string]indexedDeclaration{},
		ReferenceAliases: map[string][]string{},
	}
	for lineNumber, raw := range rawLines {
		index.Lines[lineNumber] = indexedLine{Raw: raw, Stripped: stripLineComment(raw)}
	}
	for lineNumber := 0; lineNumber < len(index.Lines); lineNumber++ {
		line := index.Lines[lineNumber].Stripped
		if declaration, ok := index.declaration(lineNumber, line, topLevelDeclarationPattern); ok {
			if _, exists := index.TopLevel[declaration.Name]; !exists {
				declaration.SymbolKind = topLevelSymbolKind(line)
				index.TopLevel[declaration.Name] = declaration
				index.TopLevelDeclarations = append(index.TopLevelDeclarations, declaration)
			}
		} else if declaration, ok := index.declaration(lineNumber, line, namelessTopLevelDeclarationPattern); ok {
			if _, exists := index.TopLevel[declaration.Name]; !exists {
				declaration.SymbolKind = topLevelSymbolKind(line)
				index.TopLevel[declaration.Name] = declaration
				index.TopLevelDeclarations = append(index.TopLevelDeclarations, declaration)
			}
		}
		if isBackendsHeader(line) {
			index.indexBackendsBlock(lineNumber)
		}
		kind, _, ok := blockHeader(line)
		if !ok {
			continue
		}
		switch kind {
		case orqcontract.KeywordCube:
			cube := indexedCube{StartLine: lineNumber, EndLine: index.blockEndLine(lineNumber), Errors: map[string]indexedDeclaration{}}
			for cubeLine := cube.StartLine; cubeLine <= cube.EndLine; cubeLine++ {
				name, start, ok := cubeErrorDeclaration(index.Lines[cubeLine].Stripped)
				if !ok {
					continue
				}
				cube.Errors[name] = indexedDeclaration{Name: name, Range: index.rangeForBytes(cubeLine, start, start+len(name))}
			}
			index.Cubes = append(index.Cubes, cube)
		case orqcontract.KeywordFlow:
			flow := indexedFlow{StartLine: lineNumber, EndLine: index.blockEndLine(lineNumber), Blocks: map[string]indexedDeclaration{}}
			for flowLine := flow.StartLine; flowLine <= flow.EndLine; flowLine++ {
				for _, pattern := range flowBlockPatterns {
					declaration, ok := index.declaration(flowLine, index.Lines[flowLine].Stripped, pattern.Pattern)
					if !ok {
						continue
					}
					if pattern.FixedName != "" {
						declaration.Name = pattern.FixedName
					}
					declaration.SymbolKind = pattern.SymbolKind
					index.indexFlowBlock(&flow, declaration)
					flow.Declarations = append(flow.Declarations, declaration)
					break
				}
			}
			index.Flows = append(index.Flows, flow)
		}
	}
	return index
}

func (d *documentIndex) indexFlowBlock(flow *indexedFlow, declaration indexedDeclaration) {
	aliases := flowBlockReferenceAliases(declaration.Name)
	for _, alias := range aliases {
		flow.Blocks[alias] = declaration
		d.FlowBlocks[alias] = declaration
		d.ReferenceAliases[alias] = aliases
	}
}

func flowBlockReferenceAliases(name string) []string {
	aliases := []string{name}
	if kebab := orqcontract.KebabName(name); kebab != "" && kebab != name {
		aliases = append(aliases, kebab)
	}
	return aliases
}

func keywordAlternation(keywords []string) string {
	quoted := make([]string, 0, len(keywords))
	for _, keyword := range keywords {
		quoted = append(quoted, regexp.QuoteMeta(keyword))
	}
	return strings.Join(quoted, "|")
}

func namelessTopLevelBlockKeywords() []string {
	return []string{orqcontract.KeywordBackends}
}

func isBackendsHeader(line string) bool {
	fields := strings.Fields(line)
	return len(fields) > 0 && fields[0] == orqcontract.KeywordBackends && strings.Contains(line, "{")
}

func compileFlowBlockPatterns() []flowBlockDeclarationPattern {
	metadata := orqcontract.FlowBlockMetadata()
	patterns := make([]flowBlockDeclarationPattern, 0, len(metadata))
	for _, construct := range metadata {
		pattern := `^\s*` + regexp.QuoteMeta(construct.Keyword) + `\s+([A-Za-z_][A-Za-z0-9_]*)\b`
		fixedName := ""
		switch construct.Keyword {
		case orqcontract.KeywordStart:
			pattern = `^\s*(` + regexp.QuoteMeta(construct.Keyword) + `)\s+`
			fixedName = orqcontract.KeywordStart
		case orqcontract.KeywordReceive:
			pattern = `^\s*` + regexp.QuoteMeta(construct.Keyword) + `\s+([A-Za-z_][A-Za-z0-9_]*)\s*=`
		case orqcontract.KeywordEnd:
			pattern = `^\s*` + regexp.QuoteMeta(construct.Keyword) + `\s+[A-Za-z_][A-Za-z0-9_]*\s+([A-Za-z_][A-Za-z0-9_]*)\b`
		}
		patterns = append(patterns, flowBlockDeclarationPattern{
			Pattern:    regexp.MustCompile(pattern),
			FixedName:  fixedName,
			SymbolKind: construct.LSPSymbolKind,
		})
	}
	return patterns
}

func topLevelSymbolKind(line string) orqcontract.DSLSymbolKind {
	keyword := firstWord(line)
	for _, metadata := range orqcontract.TopLevelBlockMetadata() {
		if metadata.Keyword == keyword {
			return metadata.LSPSymbolKind
		}
	}
	return orqcontract.DSLSymbolKindObject
}

func (d documentIndex) declaration(lineNumber int, line string, pattern *regexp.Regexp) (indexedDeclaration, bool) {
	match := pattern.FindStringSubmatchIndex(line)
	if len(match) != 4 {
		return indexedDeclaration{}, false
	}
	name := line[match[2]:match[3]]
	return indexedDeclaration{Name: name, Range: d.rangeForBytes(lineNumber, match[2], match[3])}, true
}

func (d *documentIndex) indexBackendsBlock(startLine int) {
	endLine := d.blockEndLine(startLine)
	for lineNumber := startLine + 1; lineNumber <= endLine && lineNumber < len(d.Lines); lineNumber++ {
		local, aliases, ok := d.backendEntryDeclarations(lineNumber)
		if !ok {
			continue
		}
		d.Backends[local.Name] = local
		for _, alias := range aliases {
			d.Backends[alias] = local
		}
	}
}

func (d documentIndex) backendEntryDeclarations(lineNumber int) (indexedDeclaration, []string, bool) {
	line := strings.TrimRight(d.Lines[lineNumber].Stripped, " \t")
	if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "}") {
		return indexedDeclaration{}, nil, false
	}
	line = strings.TrimSuffix(line, ";")
	if attrStart := strings.Index(line, " @"); attrStart >= 0 {
		line = strings.TrimRight(line[:attrStart], " \t")
	}
	nameStart := firstBackendNameOffset(line)
	if nameStart < 0 {
		return indexedDeclaration{}, nil, false
	}
	nameEnd := nameStart
	for nameEnd < len(line) && isBackendNameByte(line[nameEnd]) {
		nameEnd++
	}
	if nameStart == nameEnd {
		return indexedDeclaration{}, nil, false
	}
	local := indexedDeclaration{
		Name:  line[nameStart:nameEnd],
		Range: d.rangeForBytes(lineNumber, nameStart, nameEnd),
	}
	eq := strings.Index(line[nameEnd:], "=")
	if eq < 0 {
		return local, nil, true
	}
	sourceOffset := nameEnd + eq + 1
	sourcesText := line[sourceOffset:]
	aliases := make([]string, 0)
	cursor := 0
	for cursor < len(sourcesText) {
		for cursor < len(sourcesText) && (sourcesText[cursor] == ' ' || sourcesText[cursor] == '\t' || sourcesText[cursor] == ',') {
			cursor++
		}
		start := cursor
		for cursor < len(sourcesText) && isBackendNameByte(sourcesText[cursor]) {
			cursor++
		}
		if start == cursor {
			break
		}
		aliases = append(aliases, sourcesText[start:cursor])
	}
	return local, aliases, true
}

func firstBackendNameOffset(line string) int {
	for offset := 0; offset < len(line); offset++ {
		if line[offset] == ' ' || line[offset] == '\t' {
			continue
		}
		if isBackendNameByte(line[offset]) {
			return offset
		}
		return -1
	}
	return -1
}

func isBackendNameByte(b byte) bool {
	return b == '-' || b == '_' || b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z'
}

func (d documentIndex) rangeForBytes(lineNumber int, startByte int, endByte int) Range {
	line := d.Lines[lineNumber]
	return Range{
		Start: Position{Line: lineNumber, Character: line.utf16Offset(startByte)},
		End:   Position{Line: lineNumber, Character: line.utf16Offset(endByte)},
	}
}

func (d documentIndex) blockEndLine(startLine int) int {
	depth := braceDelta(d.Lines[startLine].Stripped)
	if depth <= 0 {
		return startLine
	}
	for end := startLine + 1; end < len(d.Lines); end++ {
		depth += braceDelta(d.Lines[end].Stripped)
		if depth <= 0 {
			return end
		}
	}
	return startLine
}

func (d documentIndex) cubeAt(line int) *indexedCube {
	for index := range d.Cubes {
		cube := &d.Cubes[index]
		if line >= cube.StartLine && line <= cube.EndLine {
			return cube
		}
	}
	return nil
}

func (d documentIndex) flowAt(line int) *indexedFlow {
	for index := range d.Flows {
		flow := &d.Flows[index]
		if line >= flow.StartLine && line <= flow.EndLine {
			return flow
		}
	}
	return nil
}

func (d documentIndex) flowStartingAt(line int) *indexedFlow {
	for index := range d.Flows {
		flow := &d.Flows[index]
		if flow.StartLine == line {
			return flow
		}
	}
	return nil
}

func (d documentIndex) declarationForWordAtPosition(word string, position Position) (indexedDeclaration, bool) {
	if cube := d.cubeAt(position.Line); cube != nil {
		if declaration, ok := cube.Errors[word]; ok {
			return declaration, true
		}
	}
	if flow := d.flowAt(position.Line); flow != nil {
		if declaration, ok := flow.Blocks[word]; ok {
			return declaration, true
		}
	}
	if declaration, ok := d.TopLevel[word]; ok {
		return declaration, true
	}
	if declaration, ok := d.Backends[word]; ok {
		return declaration, true
	}
	if declaration, ok := d.FlowBlocks[word]; ok {
		return declaration, true
	}
	return indexedDeclaration{}, false
}

func (d documentIndex) referenceWords(word string) []string {
	if aliases, ok := d.ReferenceAliases[word]; ok {
		return aliases
	}
	return []string{word}
}

func (d documentIndex) references(uri string, words []string) []Location {
	var locations []Location
	seen := map[string]struct{}{}
	for _, word := range words {
		for lineNumber, line := range d.Lines {
			limit := len(line.Stripped)
			for offset := 0; offset < limit; {
				index := strings.Index(line.Raw[offset:limit], word)
				if index < 0 {
					break
				}
				start := offset + index
				end := start + len(word)
				key := fmt.Sprintf("%d:%d:%d", lineNumber, start, end)
				if _, ok := seen[key]; !ok && isIdentifierBoundary(line.Raw, start, end) && !insideString(line.Raw[:start]) {
					seen[key] = struct{}{}
					locations = append(locations, Location{
						URI:   uri,
						Range: d.rangeForBytes(lineNumber, start, end),
					})
				}
				offset = end
			}
		}
	}
	sort.Slice(locations, func(i, j int) bool {
		if locations[i].Range.Start.Line != locations[j].Range.Start.Line {
			return locations[i].Range.Start.Line < locations[j].Range.Start.Line
		}
		return locations[i].Range.Start.Character < locations[j].Range.Start.Character
	})
	return locations
}

func isIdentifierBoundary(line string, start int, end int) bool {
	before := start == 0 || !isIdentifierByte(line[start-1])
	after := end >= len(line) || !isIdentifierByte(line[end])
	return before && after
}

func insideString(prefix string) bool {
	inString := false
	escaped := false
	for _, r := range prefix {
		if escaped {
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		if r == '"' {
			inString = !inString
		}
	}
	return inString
}

func rangeEqual(a Range, b Range) bool {
	return a.Start == b.Start && a.End == b.End
}

func blockHeader(line string) (string, string, bool) {
	match := topLevelDeclarationPattern.FindStringSubmatchIndex(line)
	if len(match) != 4 || !strings.Contains(line[match[3]:], "{") {
		return "", "", false
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return "", "", false
	}
	return fields[0], line[match[2]:match[3]], true
}

func braceDelta(line string) int {
	delta := 0
	inString := false
	escaped := false
	for _, r := range line {
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if r == '\\' {
				escaped = true
				continue
			}
			if r == '"' {
				inString = false
			}
			continue
		}
		switch r {
		case '"':
			inString = true
		case '{':
			delta++
		case '}':
			delta--
		}
	}
	return delta
}

func cubeErrorDeclaration(line string) (string, int, bool) {
	match := cubeErrorPattern.FindStringSubmatchIndex(line)
	if len(match) != 4 {
		return "", 0, false
	}
	return line[match[2]:match[3]], match[2], true
}

func (d documentIndex) wordAtPosition(position Position) (string, bool) {
	if position.Line < 0 || position.Line >= len(d.Lines) {
		return "", false
	}
	line := d.Lines[position.Line].Raw
	if line == "" {
		return "", false
	}
	start, ok := d.Lines[position.Line].byteOffset(position.Character)
	if !ok {
		return "", false
	}
	if start == len(line) {
		start--
	}
	for start > 0 && isIdentifierByte(line[start-1]) {
		start--
	}
	end, ok := d.Lines[position.Line].byteOffset(position.Character)
	if !ok {
		return "", false
	}
	for end < len(line) && isIdentifierByte(line[end]) {
		end++
	}
	if start >= end {
		return "", false
	}
	return line[start:end], true
}

func isIdentifierByte(b byte) bool {
	return isBackendNameByte(b)
}

func deprecatedDiagnostics(index documentIndex) []Diagnostic {
	var diagnostics []Diagnostic
	for lineNumber, line := range index.Lines {
		raw := line.Raw
		start := strings.Index(raw, "@deprecated")
		if start < 0 || strings.HasPrefix(strings.TrimSpace(raw), "//") || start >= len(line.Stripped) {
			continue
		}
		message := "deprecated declaration"
		if reason := deprecatedReasonFromLine(raw[start:]); reason != "" {
			message += ": " + reason
		}
		diagnostics = append(diagnostics, Diagnostic{
			Range:    index.rangeForBytes(lineNumber, start, start+len("@deprecated")),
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

func validatesThroughImportingContract(uri string) bool {
	path, ok := filePathFromURI(uri)
	if !ok {
		return false
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	root := workspaceRoot(filepath.Dir(path))
	for _, candidate := range importingContractCandidates(root, path) {
		doc, files, err := orqcontract.ResolveFile(candidate)
		if err != nil || !resolvedFilesContain(files, path) {
			continue
		}
		if err := orqcontract.Validate(doc); err == nil {
			return true
		}
	}
	return false
}

func filePathFromURI(uri string) (string, bool) {
	parsed, err := url.Parse(uri)
	if err != nil || parsed.Scheme != "file" || parsed.Path == "" {
		return "", false
	}
	return parsed.Path, true
}

func workspaceRoot(start string) string {
	dir, err := filepath.Abs(start)
	if err != nil {
		return start
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		next := filepath.Dir(dir)
		if next == dir {
			return start
		}
		dir = next
	}
}

func importingContractCandidates(root string, importedPath string) []string {
	var candidates []string
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", ".orqflow", "bin", "dist", "node_modules", "target":
				if path != root {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if filepath.Ext(path) != ".orq" || sameFilePath(path, importedPath) {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		doc, err := orqcontract.ParseBytes(content)
		if err != nil || !documentImportsPath(root, filepath.Dir(path), doc, importedPath) {
			return nil
		}
		candidates = append(candidates, path)
		return nil
	})
	return candidates
}

func documentImportsPath(root string, baseDir string, doc *orqcontract.Document, importedPath string) bool {
	for _, item := range doc.Imports {
		if importMatchesPath(root, baseDir, item.Path, importedPath) {
			return true
		}
	}
	return false
}

func importMatchesPath(root string, baseDir string, importPath string, importedPath string) bool {
	if importPath == "" {
		return false
	}
	if strings.HasPrefix(importPath, ".") || filepath.IsAbs(importPath) {
		path := importPath
		if !filepath.IsAbs(path) {
			path = filepath.Join(baseDir, path)
		}
		return sameFilePath(path, importedPath)
	}
	rel, err := filepath.Rel(root, importedPath)
	if err != nil || strings.HasPrefix(rel, "..") {
		return false
	}
	importPath, _, _ = strings.Cut(importPath, "@")
	importPath = strings.Trim(strings.TrimPrefix(strings.TrimPrefix(importPath, "https://"), "http://"), "/")
	rel = filepath.ToSlash(rel)
	return importPath == rel || strings.HasSuffix(importPath, "/"+rel)
}

func resolvedFilesContain(files []orqcontract.ResolvedFile, path string) bool {
	for _, file := range files {
		if sameFilePath(file.Ref, path) {
			return true
		}
	}
	return false
}

func sameFilePath(a string, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA == nil {
		a = absA
	}
	if errB == nil {
		b = absB
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

var parserLinePattern = regexp.MustCompile(`line (\d+): (.+)`)

func diagnosticFromError(index documentIndex, err error) Diagnostic {
	line := 0
	message := err.Error()
	if match := parserLinePattern.FindStringSubmatch(message); len(match) == 3 {
		if parsed, parseErr := strconv.Atoi(match[1]); parseErr == nil && parsed > 0 {
			line = parsed - 1
		}
		message = match[2]
	}
	return Diagnostic{Range: index.fullLineRange(line), Severity: 1, Source: "orqlsp", Message: message}
}

func typoDiagnostics(index documentIndex) []Diagnostic {
	known := orqcontract.DSLKeywords()
	knownSet := map[string]struct{}{}
	for _, word := range known {
		knownSet[word] = struct{}{}
	}
	var diagnostics []Diagnostic
	for lineNumber, indexed := range index.Lines {
		raw := indexed.Raw
		line := strings.TrimSpace(indexed.Stripped)
		if line == "" || strings.HasPrefix(line, "@") || strings.HasPrefix(line, "->") || line == "}" {
			continue
		}
		word := firstWord(line)
		if _, ok := knownSet[word]; ok || word == "" || len(word) < 3 || isLikelyIdentifier(word) || isFieldLine(line, word) {
			continue
		}
		if suggestion := orqcontract.ClosestDSLKeyword(word); suggestion != "" {
			start := strings.Index(raw, word)
			diagnostics = append(diagnostics, Diagnostic{
				Range:    index.rangeForBytes(lineNumber, max(start, 0), max(start, 0)+len(word)),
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

func (d documentIndex) fullLineRange(line int) Range {
	if line < 0 || line >= len(d.Lines) {
		line = 0
	}
	return Range{Start: Position{Line: line, Character: 0}, End: Position{Line: line, Character: d.Lines[line].utf16Offset(len(d.Lines[line].Raw))}}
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
	TextDocumentSync       int  `json:"textDocumentSync"`
	DefinitionProvider     bool `json:"definitionProvider"`
	ReferencesProvider     bool `json:"referencesProvider"`
	DocumentSymbolProvider bool `json:"documentSymbolProvider"`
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

type definitionParams struct {
	TextDocument textDocumentIdentifier `json:"textDocument"`
	Position     Position               `json:"position"`
}

type referenceParams struct {
	TextDocument textDocumentIdentifier `json:"textDocument"`
	Position     Position               `json:"position"`
	Context      referenceContext       `json:"context"`
}

type referenceContext struct {
	IncludeDeclaration bool `json:"includeDeclaration"`
}

type documentSymbolParams struct {
	TextDocument textDocumentIdentifier `json:"textDocument"`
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

type Location struct {
	URI   string `json:"uri"`
	Range Range  `json:"range"`
}

type DocumentSymbol struct {
	Name           string           `json:"name"`
	Kind           int              `json:"kind"`
	Range          Range            `json:"range"`
	SelectionRange Range            `json:"selectionRange"`
	Children       []DocumentSymbol `json:"children,omitempty"`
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
