// Package modeler serves local workflow layout editing.
package modeler

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

type Server struct {
	mu           sync.RWMutex
	workflowPath string
	webDir       string
	recentPath   string
	source       []byte
	sourceTime   time.Time
}

type HomeState struct {
	ActiveWorkflowPath string           `json:"activeWorkflowPath,omitempty"`
	Recent             []RecentWorkflow `json:"recent"`
}

type RecentWorkflow struct {
	Path      string    `json:"path"`
	Name      string    `json:"name"`
	Directory string    `json:"directory"`
	OpenedAt  time.Time `json:"openedAt"`
	Exists    bool      `json:"exists"`
}

type State struct {
	WorkflowPath    string                      `json:"workflowPath"`
	SourceHash      string                      `json:"sourceHash"`
	SourceUpdatedAt time.Time                   `json:"sourceUpdatedAt"`
	Valid           bool                        `json:"valid"`
	Issues          []workflow.ValidationIssue  `json:"issues,omitempty"`
	Definition      workflow.WorkflowDefinition `json:"definition"`
	Document        *orqcontract.Document       `json:"document,omitempty"`
	Imports         []DocumentImportState       `json:"imports,omitempty"`
	SourceContent   string                      `json:"sourceContent,omitempty"`
	BrowserManaged  bool                        `json:"browserManaged,omitempty"`
}

type DocumentImportState struct {
	Path                 string                   `json:"path"`
	Alias                string                   `json:"alias"`
	Kind                 string                   `json:"kind"`
	Editable             bool                     `json:"editable"`
	ResolvedPath         string                   `json:"resolvedPath,omitempty"`
	SourceRef            string                   `json:"sourceRef,omitempty"`
	Error                string                   `json:"error,omitempty"`
	ExportedDeclarations []DocumentDeclarationRef `json:"exportedDeclarations,omitempty"`
}

type DocumentDeclarationRef struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type LayoutInput struct {
	Flow       string        `json:"flow"`
	SourceHash string        `json:"sourceHash"`
	Blocks     []LayoutBlock `json:"blocks"`
	Edges      []LayoutEdge  `json:"edges,omitempty"`
}

type DocumentInput struct {
	SourceHash string                `json:"sourceHash"`
	Document   *orqcontract.Document `json:"document"`
}

type LayoutBlock struct {
	BlockID string `json:"blockId"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
}

type LayoutEdge struct {
	EdgeID     string `json:"edgeId"`
	From       string `json:"from"`
	To         string `json:"to"`
	Annotation string `json:"annotation"`
}

type OpenInput struct {
	Path string `json:"path"`
}

type OpenContentInput struct {
	Name         string `json:"name"`
	Content      string `json:"content"`
	LastModified string `json:"lastModified,omitempty"`
}

type recentFile struct {
	Workflows []RecentWorkflow `json:"workflows"`
}

var errNoWorkflowOpen = errors.New("no workflow is open")

func New(workflowPath, webDir string) *Server {
	return &Server{workflowPath: workflowPath, webDir: webDir, recentPath: defaultRecentPath()}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/modeler/home", s.home)
	mux.HandleFunc("/api/v1/modeler/open", s.open)
	mux.HandleFunc("/api/v1/modeler/open-content", s.openContent)
	mux.HandleFunc("/api/v1/modeler/document", s.document)
	mux.HandleFunc("/api/v1/modeler/workflow", s.workflow)
	mux.HandleFunc("/api/v1/modeler/layout", s.layout)
	mux.HandleFunc("/api/v1/modeler/events", s.events)
	mux.HandleFunc("/", s.web)
	return mux
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, HomeState{
		ActiveWorkflowPath: s.activeWorkflowPath(),
		Recent:             s.recentWorkflows(),
	})
}

func (s *Server) open(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var input OpenInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid open payload"})
		return
	}
	state, status, err := s.openWorkflow(input.Path)
	if err != nil {
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) openContent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var input OpenContentInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid open content payload"})
		return
	}
	state, status, err := s.openWorkflowContent(input)
	if err != nil {
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) workflow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	state, err := s.state()
	if err != nil {
		if errors.Is(err, errNoWorkflowOpen) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) document(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		state, err := s.state()
		if err != nil {
			if errors.Is(err, errNoWorkflowOpen) {
				writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, state)
	case http.MethodPut:
		var input DocumentInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid document payload"})
			return
		}
		state, status, err := s.saveDocument(input)
		if err != nil {
			writeJSON(w, status, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, state)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) layout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var input LayoutInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid layout payload"})
		return
	}
	state, status, err := s.saveLayout(input)
	if err != nil {
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	state, err := s.state()
	if err != nil {
		if errors.Is(err, errNoWorkflowOpen) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) web(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if s.webDir == "" {
		writeJSON(w, http.StatusOK, map[string]any{"message": "OrqFlow modeler API is running", "workflowPath": s.activeWorkflowPath()})
		return
	}
	path := filepath.Join(s.webDir, filepath.Clean(r.URL.Path))
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		http.ServeFile(w, r, path)
		return
	}
	http.ServeFile(w, r, filepath.Join(s.webDir, "index.html"))
}

func (s *Server) state() (State, error) {
	workflowPath := s.activeWorkflowPath()
	if workflowPath == "" {
		return State{}, errNoWorkflowOpen
	}
	if path, raw, updatedAt, ok := s.activeBrowserSource(); ok {
		return buildStateFromSource(path, raw, updatedAt, true)
	}
	raw, info, err := readSource(workflowPath)
	if err != nil {
		return State{}, err
	}
	return buildStateFromSource(workflowPath, raw, info.ModTime().UTC(), false)
}

func buildStateFromSource(path string, raw []byte, updatedAt time.Time, browserManaged bool) (State, error) {
	definition, defErr := loadDefinitionFromSource(path, raw)
	rootDoc, importStates, docErr := loadDocumentState(path, raw)
	valid := defErr == nil && docErr == nil
	state := State{
		WorkflowPath:    path,
		SourceHash:      hash(raw),
		SourceUpdatedAt: updatedAt,
		Valid:           valid,
		Definition:      definition,
		Document:        rootDoc,
		Imports:         importStates,
		BrowserManaged:  browserManaged,
	}
	if browserManaged {
		state.SourceContent = string(raw)
	}
	if !valid {
		err := defErr
		if err == nil {
			err = docErr
		}
		state.Issues = []workflow.ValidationIssue{{
			Type:    "invalid_workflow",
			Path:    path,
			Message: err.Error(),
			Fix:     "fix workflow.orq and save again",
		}}
	}
	return state, nil
}

func (s *Server) saveLayout(input LayoutInput) (State, int, error) {
	workflowPath := s.activeWorkflowPath()
	if workflowPath == "" {
		return State{}, http.StatusBadRequest, errNoWorkflowOpen
	}
	if input.Flow == "" {
		return State{}, http.StatusBadRequest, errors.New("flow is required")
	}
	if len(input.Blocks) == 0 && len(input.Edges) == 0 {
		return State{}, http.StatusBadRequest, errors.New("layout blocks or edges are required")
	}
	raw, browserManaged, err := s.readActiveSource(workflowPath)
	if err != nil {
		return State{}, http.StatusInternalServerError, err
	}
	if current := hash(raw); input.SourceHash != "" && input.SourceHash != current {
		return State{}, http.StatusConflict, errors.New("workflow source changed on disk")
	}
	updated := string(raw)
	if len(input.Blocks) > 0 {
		updated, err = updateLayoutBlock(updated, input.Flow, input.Blocks)
		if err != nil {
			return State{}, http.StatusBadRequest, err
		}
	}
	if len(input.Edges) > 0 {
		updated, err = updateEdgeAnnotations(updated, input.Flow, input.Edges)
		if err != nil {
			return State{}, http.StatusBadRequest, err
		}
	}
	if _, err := loadDefinitionFromSource(workflowPath, []byte(updated)); err != nil {
		return State{}, http.StatusUnprocessableEntity, err
	}
	if browserManaged {
		s.mu.Lock()
		s.source = []byte(updated)
		s.sourceTime = time.Now().UTC()
		s.mu.Unlock()
	} else {
		if err := writeAtomic(workflowPath, []byte(updated)); err != nil {
			return State{}, http.StatusInternalServerError, err
		}
	}
	state, err := s.state()
	if err != nil {
		return State{}, http.StatusInternalServerError, err
	}
	return state, http.StatusOK, nil
}

func (s *Server) saveDocument(input DocumentInput) (State, int, error) {
	workflowPath := s.activeWorkflowPath()
	if workflowPath == "" {
		return State{}, http.StatusBadRequest, errNoWorkflowOpen
	}
	if input.Document == nil {
		return State{}, http.StatusBadRequest, errors.New("document is required")
	}
	raw, browserManaged, err := s.readActiveSource(workflowPath)
	if err != nil {
		return State{}, http.StatusInternalServerError, err
	}
	if current := hash(raw); input.SourceHash != "" && input.SourceHash != current {
		return State{}, http.StatusConflict, errors.New("workflow source changed on disk")
	}
	if currentDoc, err := orqcontract.ParseBytes(raw); err == nil {
		applyImportAliasRenames(currentDoc, input.Document)
	}
	if err := orqcontract.Validate(input.Document); err != nil {
		return State{}, http.StatusUnprocessableEntity, err
	}
	formatted, err := orqcontract.FormatDocument(input.Document)
	if err != nil {
		return State{}, http.StatusBadRequest, err
	}
	parsedFormatted, err := orqcontract.ParseBytes(formatted)
	if err != nil {
		return State{}, http.StatusUnprocessableEntity, err
	}
	if err := orqcontract.Validate(parsedFormatted); err != nil {
		return State{}, http.StatusUnprocessableEntity, err
	}
	if _, _, err := orqcontract.ResolveBytes(workflowPath, formatted); err != nil {
		return State{}, http.StatusUnprocessableEntity, err
	}
	if _, err := loadDefinitionFromSource(workflowPath, formatted); err != nil {
		return State{}, http.StatusUnprocessableEntity, err
	}
	if browserManaged {
		s.mu.Lock()
		s.source = append([]byte(nil), formatted...)
		s.sourceTime = time.Now().UTC()
		s.mu.Unlock()
	} else if err := writeAtomic(workflowPath, formatted); err != nil {
		return State{}, http.StatusInternalServerError, err
	}
	state, err := s.state()
	if err != nil {
		return State{}, http.StatusInternalServerError, err
	}
	return state, http.StatusOK, nil
}

func (s *Server) openWorkflow(path string) (State, int, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return State{}, http.StatusBadRequest, errors.New("workflow path is required")
	}
	if !strings.HasSuffix(strings.ToLower(path), ".orq") {
		return State{}, http.StatusBadRequest, errors.New("workflow path must point to a .orq file")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return State{}, http.StatusBadRequest, err
	}
	if err := ensureReadableFile(abs); err != nil {
		return State{}, http.StatusBadRequest, err
	}
	s.mu.Lock()
	s.workflowPath = abs
	s.source = nil
	s.sourceTime = time.Time{}
	s.mu.Unlock()
	if err := s.rememberWorkflow(abs); err != nil {
		return State{}, http.StatusInternalServerError, err
	}
	state, err := s.state()
	if err != nil {
		return State{}, http.StatusInternalServerError, err
	}
	return state, http.StatusOK, nil
}

func (s *Server) openWorkflowContent(input OpenContentInput) (State, int, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = "workflow.orq"
	}
	if !strings.HasSuffix(strings.ToLower(name), ".orq") {
		return State{}, http.StatusBadRequest, errors.New("workflow file must have .orq extension")
	}
	if strings.TrimSpace(input.Content) == "" {
		return State{}, http.StatusBadRequest, errors.New("workflow content is required")
	}
	sourcePath := s.browserSourcePath(name)
	updatedAt := time.Now().UTC()
	if input.LastModified != "" {
		if parsed, err := time.Parse(time.RFC3339, input.LastModified); err == nil {
			updatedAt = parsed
		}
	}
	s.mu.Lock()
	s.workflowPath = sourcePath
	s.source = []byte(input.Content)
	s.sourceTime = updatedAt
	s.mu.Unlock()
	state, err := s.state()
	if err != nil {
		return State{}, http.StatusInternalServerError, err
	}
	return state, http.StatusOK, nil
}

func (s *Server) browserSourcePath(name string) string {
	current := s.activeWorkflowPath()
	if current == "" || !filepath.IsAbs(current) || !readableFile(current) {
		return name
	}
	if filepath.Base(current) != filepath.Base(name) {
		return name
	}
	return current
}

func (s *Server) activeWorkflowPath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.workflowPath
}

func (s *Server) activeBrowserSource() (string, []byte, time.Time, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.source == nil {
		return "", nil, time.Time{}, false
	}
	raw := append([]byte(nil), s.source...)
	return s.workflowPath, raw, s.sourceTime, true
}

func (s *Server) readActiveSource(path string) ([]byte, bool, error) {
	if _, raw, _, ok := s.activeBrowserSource(); ok {
		return raw, true, nil
	}
	raw, _, err := readSource(path)
	return raw, false, err
}

func loadDefinitionFromSource(path string, raw []byte) (workflow.WorkflowDefinition, error) {
	doc, _, err := orqcontract.ResolveBytes(path, raw)
	if err != nil {
		return workflow.WorkflowDefinition{}, err
	}
	return workflow.LoadDefinitionFromContract(doc)
}

func loadDocumentState(path string, raw []byte) (*orqcontract.Document, []DocumentImportState, error) {
	doc, err := orqcontract.ParseBytes(raw)
	if err != nil {
		return nil, nil, err
	}
	importStates := make([]DocumentImportState, 0, len(doc.Imports))
	baseDir := filepath.Dir(path)
	for _, item := range doc.Imports {
		importStates = append(importStates, loadImportState(baseDir, item))
	}
	if err := orqcontract.Validate(doc); err != nil {
		return doc, importStates, err
	}
	return doc, importStates, nil
}

func resolveImportPath(baseDir, importPath string) (string, error) {
	if orqcontract.IsRemoteImportPath(importPath) {
		return importPath, nil
	}
	if filepath.IsAbs(importPath) {
		return importPath, nil
	}
	if baseDir == "." || baseDir == "" {
		return filepath.Clean(importPath), nil
	}
	return filepath.Clean(filepath.Join(baseDir, importPath)), nil
}

func loadReferencedImportDocument(baseDir string, item orqcontract.Import) (*orqcontract.Document, string, error) {
	if orqcontract.IsRemoteImportPath(item.Path) {
		doc, files, err := orqcontract.ResolveBytes(filepath.Join(baseDir, "workflow.orq"), []byte(fmt.Sprintf(
			"syntax = %q;\npackage temp.imports;\nimport %q %s;\n",
			"orq/v1",
			item.Path,
			item.Alias,
		)))
		if err != nil {
			return nil, "", err
		}
		sourceRef := item.Path
		if len(files) > 1 && strings.TrimSpace(files[1].Ref) != "" {
			sourceRef = files[1].Ref
		}
		return extractImportedDocument(doc, item.Alias), sourceRef, nil
	}
	resolvedPath, err := resolveImportPath(baseDir, item.Path)
	if err != nil {
		return nil, "", err
	}
	doc, err := orqcontract.ParseFile(resolvedPath)
	if err != nil {
		return nil, "", err
	}
	return doc, resolvedPath, nil
}

func extractImportedDocument(doc *orqcontract.Document, alias string) *orqcontract.Document {
	imported := &orqcontract.Document{}
	prefix := alias + "."
	for _, item := range doc.Aliases {
		if strings.HasPrefix(item.Name, prefix) {
			item.Name = strings.TrimPrefix(item.Name, prefix)
			imported.Aliases = append(imported.Aliases, item)
		}
	}
	for _, item := range doc.Structs {
		if strings.HasPrefix(item.Name, prefix) {
			item.Name = strings.TrimPrefix(item.Name, prefix)
			imported.Structs = append(imported.Structs, item)
		}
	}
	for _, item := range doc.Enums {
		if strings.HasPrefix(item.Name, prefix) {
			item.Name = strings.TrimPrefix(item.Name, prefix)
			imported.Enums = append(imported.Enums, item)
		}
	}
	for _, item := range doc.Receivers {
		if strings.HasPrefix(item.Name, prefix) {
			item.Name = strings.TrimPrefix(item.Name, prefix)
			imported.Receivers = append(imported.Receivers, item)
		}
	}
	for _, item := range doc.Cubes {
		if strings.HasPrefix(item.Name, prefix) {
			item.Name = strings.TrimPrefix(item.Name, prefix)
			imported.Cubes = append(imported.Cubes, item)
		}
	}
	for _, item := range doc.Flows {
		if strings.HasPrefix(item.Name, prefix) {
			item.Name = strings.TrimPrefix(item.Name, prefix)
			imported.Flows = append(imported.Flows, item)
		}
	}
	return imported
}

func collectDeclarationRefs(doc *orqcontract.Document) []DocumentDeclarationRef {
	if doc == nil {
		return nil
	}
	refs := make([]DocumentDeclarationRef, 0, len(doc.Aliases)+len(doc.Structs)+len(doc.Enums)+len(doc.Receivers)+len(doc.Cubes)+len(doc.Flows))
	for _, item := range doc.Aliases {
		refs = append(refs, DocumentDeclarationRef{Name: item.Name, Kind: "alias"})
	}
	for _, item := range doc.Structs {
		refs = append(refs, DocumentDeclarationRef{Name: item.Name, Kind: string(item.Kind)})
	}
	for _, item := range doc.Enums {
		refs = append(refs, DocumentDeclarationRef{Name: item.Name, Kind: "enum"})
	}
	for _, item := range doc.Receivers {
		refs = append(refs, DocumentDeclarationRef{Name: item.Name, Kind: "receiver"})
	}
	for _, item := range doc.Cubes {
		refs = append(refs, DocumentDeclarationRef{Name: item.Name, Kind: "cube"})
	}
	for _, item := range doc.Flows {
		refs = append(refs, DocumentDeclarationRef{Name: item.Name, Kind: "flow"})
	}
	return refs
}

func loadImportState(baseDir string, item orqcontract.Import) DocumentImportState {
	state := DocumentImportState{
		Path:     item.Path,
		Alias:    item.Alias,
		Editable: !orqcontract.IsRemoteImportPath(item.Path),
		Kind:     "local",
	}
	if !state.Editable {
		state.Kind = "remote"
	}
	doc, sourceRef, err := loadReferencedImportDocument(baseDir, item)
	if err != nil {
		state.Error = err.Error()
		return state
	}
	if state.Editable {
		state.ResolvedPath = sourceRef
	} else {
		state.SourceRef = sourceRef
	}
	state.ExportedDeclarations = collectDeclarationRefs(doc)
	return state
}

func applyImportAliasRenames(previous, next *orqcontract.Document) {
	if previous == nil || next == nil {
		return
	}
	renames := detectImportAliasRenames(previous.Imports, next.Imports)
	orqcontract.RewriteQualifiedReferences(next, renames)
}

func detectImportAliasRenames(previous, next []orqcontract.Import) map[string]string {
	if len(previous) == 0 || len(next) == 0 {
		return nil
	}
	previousCounts := map[string]int{}
	previousAliases := map[string]string{}
	for _, item := range previous {
		key := importRenameKey(item.Path, previousCounts[item.Path])
		previousAliases[key] = item.Alias
		previousCounts[item.Path]++
	}
	nextCounts := map[string]int{}
	renames := map[string]string{}
	for _, item := range next {
		key := importRenameKey(item.Path, nextCounts[item.Path])
		oldAlias, ok := previousAliases[key]
		if ok && oldAlias != "" && item.Alias != "" && oldAlias != item.Alias {
			renames[oldAlias] = item.Alias
		}
		nextCounts[item.Path]++
	}
	if len(renames) == 0 {
		return nil
	}
	return renames
}

func importRenameKey(path string, index int) string {
	return path + "\x00" + strconv.Itoa(index)
}

func (s *Server) recentWorkflows() []RecentWorkflow {
	recents := s.readRecent()
	if recents == nil {
		return []RecentWorkflow{}
	}
	for index := range recents {
		recents[index].Exists = readableFile(recents[index].Path)
	}
	return recents
}

func (s *Server) rememberWorkflow(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	next := []RecentWorkflow{{
		Path:      abs,
		Name:      filepath.Base(abs),
		Directory: filepath.Dir(abs),
		OpenedAt:  now,
		Exists:    readableFile(abs),
	}}
	for _, recent := range s.readRecent() {
		if filepath.Clean(recent.Path) == filepath.Clean(abs) {
			continue
		}
		next = append(next, recent)
		if len(next) >= 10 {
			break
		}
	}
	raw, err := json.MarshalIndent(recentFile{Workflows: next}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.recentPath), 0o755); err != nil {
		return err
	}
	return writeAtomic(s.recentPath, append(raw, '\n'))
}

func (s *Server) readRecent() []RecentWorkflow {
	raw, err := os.ReadFile(s.recentPath)
	if err != nil {
		return nil
	}
	var file recentFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil
	}
	return file.Workflows
}

func updateEdgeAnnotations(content, flow string, edges []LayoutEdge) (string, error) {
	pending := make(map[string]LayoutEdge, len(edges))
	for _, edge := range edges {
		if strings.TrimSpace(edge.EdgeID) == "" && (strings.TrimSpace(edge.From) == "" || strings.TrimSpace(edge.To) == "") {
			return "", errors.New("edge annotation requires edge id or from/to")
		}
		key := edgeKey(edge.EdgeID, edge.From, edge.To)
		if _, ok := pending[key]; ok {
			return "", fmt.Errorf("edge annotation repeats edge %s", key)
		}
		pending[key] = edge
	}

	lines := strings.Split(content, "\n")
	header := "flow " + flow + " {"
	for index, line := range lines {
		if strings.TrimSpace(line) != header {
			continue
		}
		end := -1
		depth := 0
		for cursor := index + 1; cursor < len(lines); cursor++ {
			trimmed := strings.TrimSpace(lines[cursor])
			if strings.HasSuffix(trimmed, "{") {
				depth++
				continue
			}
			if strings.HasPrefix(trimmed, "}") {
				if depth == 0 {
					end = cursor
					break
				}
				depth--
			}
		}
		if end == -1 {
			return "", fmt.Errorf("flow %s is unterminated", flow)
		}

		routeIndexByFrom := map[string]int{}
		var gatewayFrom string
		for cursor := index + 1; cursor < end; cursor++ {
			lineEdge, nextGatewayFrom, ok := sourceLineEdge(lines[cursor], gatewayFrom, routeIndexByFrom)
			gatewayFrom = nextGatewayFrom
			if ok {
				edge, matched := matchEdge(pending, lineEdge)
				if !matched {
					continue
				}
				lines[cursor] = rewriteLineNote(lines[cursor], edge.Annotation)
				delete(pending, edgeKey(edge.EdgeID, edge.From, edge.To))
				continue
			}
			source, ok := linearSource(lines[cursor])
			if !ok {
				continue
			}
			edge, matched := matchImplicitLinearEdge(pending, source)
			if !matched {
				continue
			}
			if strings.TrimSpace(edge.Annotation) != "" {
				lines[cursor] = appendLineNote(lines[cursor], edge.To, edge.Annotation)
			}
			delete(pending, edgeKey(edge.EdgeID, edge.From, edge.To))
		}
		if len(pending) > 0 {
			for _, edge := range pending {
				if strings.TrimSpace(edge.Annotation) == "" {
					continue
				}
				return "", fmt.Errorf("edge %s was not found in flow %s", edgeDisplay(edge), flow)
			}
		}
		return strings.Join(lines, "\n"), nil
	}
	return "", fmt.Errorf("flow %s was not found", flow)
}

type sourceEdge struct {
	id   string
	from string
	to   string
}

func sourceLineEdge(line, gatewayFrom string, routeIndexByFrom map[string]int) (sourceEdge, string, bool) {
	trimmed := strings.TrimSpace(strings.TrimSuffix(line, ";"))
	if trimmed == "" || strings.HasPrefix(trimmed, "//") {
		return sourceEdge{}, gatewayFrom, false
	}
	if strings.HasPrefix(trimmed, "}") {
		if gatewayFrom != "" {
			if target, ok := targetAfterArrow(trimmed); ok {
				from := normalizeID(gatewayFrom)
				to := normalizeID(target)
				return sourceEdge{id: from + "->" + to, from: from, to: to}, "", true
			}
		}
		return sourceEdge{}, "", false
	}
	if from, ok := gatewayHeaderFrom(trimmed); ok {
		if target, ok := targetAfterArrow(trimmed); ok {
			normalizedFrom := normalizeID(from)
			to := normalizeID(target)
			return sourceEdge{id: normalizedFrom + "->" + to, from: normalizedFrom, to: to}, from, true
		}
		return sourceEdge{}, from, false
	}
	if gatewayFrom != "" {
		target, ok := targetAfterArrow(trimmed)
		if !ok {
			return sourceEdge{}, gatewayFrom, false
		}
		from := normalizeID(gatewayFrom)
		to := normalizeID(target)
		routeIndexByFrom[from]++
		return sourceEdge{id: fmt.Sprintf("%s->%s-%d", from, to, routeIndexByFrom[from]), from: from, to: to}, gatewayFrom, true
	}
	from, target, ok := linearEdge(trimmed)
	if !ok {
		return sourceEdge{}, gatewayFrom, false
	}
	from = normalizeID(from)
	to := normalizeID(target)
	return sourceEdge{id: from + "->" + to, from: from, to: to}, gatewayFrom, true
}

func gatewayHeaderFrom(line string) (string, bool) {
	if !strings.HasSuffix(line, "{") {
		return "", false
	}
	switch keyword, rest, ok := strings.Cut(line, " "); {
	case !ok:
		return "", false
	case keyword == "if":
		header := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "if "), "{"))
		name, _, ok := strings.Cut(header, " when ")
		return strings.TrimSpace(name), ok
	case isGatewayHeaderKeyword(keyword):
		header := strings.TrimSpace(strings.TrimSuffix(rest, "{"))
		header = stripColor(header)
		if left, _, ok := strings.Cut(header, " -> "); ok {
			header = left
		}
		fields := strings.Fields(header)
		if len(fields) == 0 {
			return "", false
		}
		return fields[0], true
	default:
		return "", false
	}
}

func isGatewayHeaderKeyword(keyword string) bool {
	switch keyword {
	case "choose", "fork", "join", "race", "repeat", "exclusive", "loop", "parallel", "inclusive":
		return true
	default:
		return false
	}
}

func linearEdge(line string) (string, string, bool) {
	keyword, rest, ok := strings.Cut(line, " ")
	if !ok {
		return "", "", false
	}
	switch keyword {
	case "start", "call", "wait", "task", "receive", "step", "timer":
	default:
		return "", "", false
	}
	left, _, ok := strings.Cut(rest, " -> ")
	if !ok {
		return "", "", false
	}
	name, ok := linearSourceName(keyword, left)
	if !ok {
		return "", "", false
	}
	target, ok := targetAfterArrow(line)
	return name, target, ok
}

func linearSource(line string) (string, bool) {
	trimmed := strings.TrimSpace(strings.TrimSuffix(line, ";"))
	if trimmed == "" || strings.Contains(trimmed, "->") || strings.HasPrefix(trimmed, "//") {
		return "", false
	}
	keyword, rest, ok := strings.Cut(trimmed, " ")
	if !ok {
		return "", false
	}
	switch keyword {
	case "call", "wait", "task", "receive", "step", "timer":
	default:
		return "", false
	}
	name, ok := linearSourceName(keyword, rest)
	if !ok {
		return "", false
	}
	return normalizeID(name), true
}

func linearSourceName(keyword, rest string) (string, bool) {
	rest = stripColor(strings.TrimSpace(rest))
	if keyword == "start" {
		return "start", true
	}
	if beforeEquals, _, ok := strings.Cut(rest, "="); ok {
		name := strings.TrimSpace(beforeEquals)
		return name, name != ""
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", false
	}
	if keyword == "receive" {
		return "", false
	}
	return fields[0], true
}

func stripColor(line string) string {
	fields := strings.Fields(line)
	for index := 0; index < len(fields)-1; index++ {
		if fields[index] == "color" {
			fields = append(append([]string{}, fields[:index]...), fields[index+2:]...)
			return strings.Join(fields, " ")
		}
	}
	return line
}

func targetAfterArrow(line string) (string, bool) {
	_, right, ok := strings.Cut(line, "->")
	if !ok {
		return "", false
	}
	fields := strings.Fields(strings.TrimSpace(right))
	if len(fields) == 0 {
		return "", false
	}
	return fields[0], true
}

func matchEdge(pending map[string]LayoutEdge, lineEdge sourceEdge) (LayoutEdge, bool) {
	keys := []string{
		edgeKey(lineEdge.id, lineEdge.from, lineEdge.to),
		edgeKey("", lineEdge.from, lineEdge.to),
	}
	for _, key := range keys {
		if edge, ok := pending[key]; ok {
			return edge, true
		}
	}
	return LayoutEdge{}, false
}

func matchImplicitLinearEdge(pending map[string]LayoutEdge, from string) (LayoutEdge, bool) {
	for _, edge := range pending {
		if normalizeID(edge.From) == from {
			return edge, true
		}
	}
	return LayoutEdge{}, false
}

func rewriteLineNote(line, annotation string) string {
	indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
	body := strings.TrimSpace(line)
	hasSemicolon := strings.HasSuffix(body, ";")
	body = strings.TrimSuffix(body, ";")
	arrowIndex := strings.Index(body, "->")
	if arrowIndex < 0 {
		return line
	}
	target, ok := targetAfterArrow(body)
	if !ok {
		return line
	}
	_, right, _ := strings.Cut(body, "->")
	afterTarget := ""
	if targetStart := strings.Index(right, target); targetStart >= 0 {
		afterTarget = stripNoteModifier(strings.TrimSpace(right[targetStart+len(target):]))
	}
	rewritten := strings.TrimRight(body[:arrowIndex+2], " \t") + " " + target
	if annotation = strings.TrimSpace(annotation); annotation != "" {
		rewritten += " note " + strconv.Quote(annotation)
	}
	if afterTarget != "" {
		rewritten += " " + afterTarget
	}
	if hasSemicolon {
		rewritten += ";"
	}
	return indent + rewritten
}

func stripNoteModifier(rest string) string {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return ""
	}
	noteStart := strings.Index(rest, " note ")
	notePrefixLen := len(" note ")
	if strings.HasPrefix(rest, "note ") {
		noteStart = 0
		notePrefixLen = len("note ")
	}
	if noteStart < 0 {
		return rest
	}
	before := strings.TrimSpace(rest[:noteStart])
	after := strings.TrimSpace(rest[noteStart+notePrefixLen:])
	if strings.HasPrefix(after, `"`) {
		escaped := false
		for index, r := range after[1:] {
			if escaped {
				escaped = false
				continue
			}
			if r == '\\' {
				escaped = true
				continue
			}
			if r == '"' {
				after = strings.TrimSpace(after[index+2:])
				return strings.Join(compactStrings(before, after), " ")
			}
		}
	}
	return before
}

func compactStrings(values ...string) []string {
	compacted := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			compacted = append(compacted, value)
		}
	}
	return compacted
}

func appendLineNote(line, target, annotation string) string {
	indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
	body := strings.TrimSpace(line)
	hasSemicolon := strings.HasSuffix(body, ";")
	body = strings.TrimSuffix(body, ";")
	rewritten := body + " -> " + dslIdentifier(target)
	if annotation = strings.TrimSpace(annotation); annotation != "" {
		rewritten += " note " + strconv.Quote(annotation)
	}
	if hasSemicolon {
		rewritten += ";"
	}
	return indent + rewritten
}

func edgeKey(edgeID, from, to string) string {
	if edgeID = normalizeEdgeID(edgeID); edgeID != "" {
		return edgeID
	}
	return normalizeID(from) + "->" + normalizeID(to)
}

func normalizeEdgeID(id string) string {
	from, to, ok := strings.Cut(strings.TrimSpace(id), "->")
	if !ok {
		return normalizeID(id)
	}
	return normalizeID(from) + "->" + normalizeID(to)
}

func normalizeID(id string) string {
	return orqcontract.KebabName(id)
}

func dslIdentifier(id string) string {
	return strings.ReplaceAll(strings.TrimSpace(id), "-", "_")
}

func edgeDisplay(edge LayoutEdge) string {
	if strings.TrimSpace(edge.EdgeID) != "" {
		return edge.EdgeID
	}
	return edge.From + "->" + edge.To
}

func updateLayoutBlock(content, flow string, blocks []LayoutBlock) (string, error) {
	seen := map[string]struct{}{}
	byID := make(map[string]LayoutBlock, len(blocks))
	for _, block := range blocks {
		if block.BlockID == "" {
			return "", errors.New("layout contains empty block id")
		}
		if _, ok := seen[block.BlockID]; ok {
			return "", fmt.Errorf("layout repeats block %s", block.BlockID)
		}
		seen[block.BlockID] = struct{}{}
		byID[block.BlockID] = block
	}
	replacement := renderLayout(flow, blocks)
	lines := strings.Split(content, "\n")
	header := "layout " + flow + " {"
	for index, line := range lines {
		if strings.TrimSpace(line) != header {
			continue
		}
		end := -1
		for cursor := index + 1; cursor < len(lines); cursor++ {
			if strings.TrimSpace(lines[cursor]) == "}" {
				end = cursor
				break
			}
		}
		if end == -1 {
			return "", fmt.Errorf("layout %s is unterminated", flow)
		}
		merged := append([]string{}, lines[:index]...)
		merged = append(merged, lines[index])
		written := map[string]struct{}{}
		for _, line := range lines[index+1 : end] {
			blockID, ok := layoutLineBlockID(line)
			block, replace := byID[blockID]
			if !ok || !replace {
				merged = append(merged, line)
				continue
			}
			merged = append(merged, renderLayoutLine(line[:len(line)-len(strings.TrimLeft(line, " \t"))], block))
			written[blockID] = struct{}{}
		}
		for _, block := range blocks {
			if _, ok := written[block.BlockID]; ok {
				continue
			}
			merged = append(merged, renderLayoutLine("  ", block))
		}
		merged = append(merged, lines[end])
		merged = append(merged, lines[end+1:]...)
		return strings.Join(merged, "\n"), nil
	}
	trimmed := strings.TrimRight(content, "\n")
	if trimmed == "" {
		return replacement, nil
	}
	return trimmed + "\n\n" + replacement, nil
}

func layoutLineBlockID(line string) (string, bool) {
	trimmed := strings.TrimSpace(strings.TrimSuffix(line, ";"))
	if !strings.HasPrefix(trimmed, "block ") {
		return "", false
	}
	parts := strings.SplitN(strings.TrimSpace(strings.TrimPrefix(trimmed, "block ")), " at ", 2)
	if len(parts) != 2 {
		return "", false
	}
	return strings.TrimSpace(parts[0]), true
}

func renderLayoutLine(indent string, block LayoutBlock) string {
	return fmt.Sprintf("%sblock %s at %d,%d", indent, block.BlockID, block.X, block.Y)
}

func renderLayout(flow string, blocks []LayoutBlock) string {
	var builder strings.Builder
	builder.WriteString("layout ")
	builder.WriteString(flow)
	builder.WriteString(" {\n")
	for _, block := range blocks {
		builder.WriteString(renderLayoutLine("  ", block))
		builder.WriteByte('\n')
	}
	builder.WriteString("}\n")
	return builder.String()
}

func defaultRecentPath() string {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "orqflow", "modeler-recent.json")
	}
	return filepath.Join(configDir, "orqflow", "modeler-recent.json")
}

func ensureReadableFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	return file.Close()
}

func readableFile(path string) bool {
	return ensureReadableFile(path) == nil
}

func readSource(path string) ([]byte, os.FileInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, nil, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	return raw, info, nil
}

func writeAtomic(path string, raw []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".orqflow-layout-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func hash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
