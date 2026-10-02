package workflow

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/QaraLabs/OrqFlow/packages/go/orqbpmn"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

// IsWorkflowPath lists the source formats accepted by both local and Git deploys.
func IsWorkflowPath(path string) bool {
	path = strings.ToLower(path)
	return strings.HasSuffix(path, ".orq") || IsGraphPath(path)
}

func IsGraphPath(path string) bool {
	path = strings.ToLower(path)
	return strings.HasSuffix(path, ".orq.json") || strings.HasSuffix(path, ".bpmn") || strings.HasSuffix(path, ".bpmn2")
}

func loadGraphSource(content []byte) (WorkflowDefinition, error) {
	if bytes.HasPrefix(bytes.TrimSpace(content), []byte("<")) {
		result, err := orqbpmn.Import(content)
		if err != nil {
			return WorkflowDefinition{}, err
		}
		if err := orqgraph.Validate(result.Definition); err != nil {
			return WorkflowDefinition{}, err
		}
		return result.Definition, nil
	}
	return orqgraph.Parse(content)
}

func graphSourceMetadata(path string, content []byte, definition WorkflowDefinition) (SourceMetadata, error) {
	meta := SourceMetadataForFile(path, content)
	canonical, err := orqgraph.Canonical(definition)
	if err != nil {
		return SourceMetadata{}, fmt.Errorf("canonicalize graph: %w", err)
	}
	// A snapshot is an immutable deployed document, so its identity must include
	// presentation data as well as executable semantics. Semantic comparison
	// continues to use orqgraph.Hash.
	digest := sha256.Sum256(canonical)
	meta.SourceGraphHash = hex.EncodeToString(digest[:])
	return meta, nil
}
