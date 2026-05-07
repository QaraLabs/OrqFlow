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
	"strings"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

type Server struct {
	workflowPath string
	webDir       string
}

type State struct {
	WorkflowPath    string                      `json:"workflowPath"`
	SourceHash      string                      `json:"sourceHash"`
	SourceUpdatedAt time.Time                   `json:"sourceUpdatedAt"`
	Valid           bool                        `json:"valid"`
	Issues          []workflow.ValidationIssue  `json:"issues,omitempty"`
	Definition      workflow.WorkflowDefinition `json:"definition"`
}

type LayoutInput struct {
	Flow       string        `json:"flow"`
	SourceHash string        `json:"sourceHash"`
	Blocks     []LayoutBlock `json:"blocks"`
}

type LayoutBlock struct {
	BlockID string `json:"blockId"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
}

func New(workflowPath, webDir string) *Server {
	return &Server{workflowPath: workflowPath, webDir: webDir}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/modeler/workflow", s.workflow)
	mux.HandleFunc("/api/v1/modeler/layout", s.layout)
	mux.HandleFunc("/api/v1/modeler/events", s.events)
	mux.HandleFunc("/", s.web)
	return mux
}

func (s *Server) workflow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	state, err := s.state()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, state)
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
		writeJSON(w, http.StatusOK, map[string]any{"message": "OrqFlow modeler API is running", "workflowPath": s.workflowPath})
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
	raw, info, err := readSource(s.workflowPath)
	if err != nil {
		return State{}, err
	}
	definition, _, err := workflow.LoadDefinitionFromContractBytes(raw)
	state := State{
		WorkflowPath:    s.workflowPath,
		SourceHash:      hash(raw),
		SourceUpdatedAt: info.ModTime().UTC(),
		Valid:           err == nil,
		Definition:      definition,
	}
	if err != nil {
		state.Issues = []workflow.ValidationIssue{{Type: "invalid_workflow", Path: s.workflowPath, Message: err.Error(), Fix: "fix workflow.orq and save again"}}
	}
	return state, nil
}

func (s *Server) saveLayout(input LayoutInput) (State, int, error) {
	if input.Flow == "" {
		return State{}, http.StatusBadRequest, errors.New("flow is required")
	}
	if len(input.Blocks) == 0 {
		return State{}, http.StatusBadRequest, errors.New("layout blocks are required")
	}
	raw, _, err := readSource(s.workflowPath)
	if err != nil {
		return State{}, http.StatusInternalServerError, err
	}
	if current := hash(raw); input.SourceHash != "" && input.SourceHash != current {
		return State{}, http.StatusConflict, errors.New("workflow source changed on disk")
	}
	updated, err := updateLayoutBlock(string(raw), input.Flow, input.Blocks)
	if err != nil {
		return State{}, http.StatusBadRequest, err
	}
	if _, _, err := workflow.LoadDefinitionFromContractBytes([]byte(updated)); err != nil {
		return State{}, http.StatusUnprocessableEntity, err
	}
	if err := writeAtomic(s.workflowPath, []byte(updated)); err != nil {
		return State{}, http.StatusInternalServerError, err
	}
	state, err := s.state()
	if err != nil {
		return State{}, http.StatusInternalServerError, err
	}
	return state, http.StatusOK, nil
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
	return fmt.Sprintf("%sblock %s at %d,%d;", indent, block.BlockID, block.X, block.Y)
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
