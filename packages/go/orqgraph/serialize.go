package orqgraph

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

// Canonical returns deterministic JSON for a validated graph. Declaration
// order of blocks and scopes is insignificant; flow order remains significant.
func Canonical(definition WorkflowDefinition) ([]byte, error) {
	if err := Validate(definition); err != nil {
		return nil, err
	}
	canonical := definition
	canonical.Blocks = append([]BlockSpec(nil), definition.Blocks...)
	sort.Slice(canonical.Blocks, func(i, j int) bool { return canonical.Blocks[i].ID < canonical.Blocks[j].ID })
	canonical.Scopes = append([]ScopeSpec(nil), definition.Scopes...)
	sort.Slice(canonical.Scopes, func(i, j int) bool { return canonical.Scopes[i].ID < canonical.Scopes[j].ID })
	for i := range canonical.Scopes {
		canonical.Scopes[i].Blocks = append([]string(nil), canonical.Scopes[i].Blocks...)
		sort.Strings(canonical.Scopes[i].Blocks)
	}
	return json.Marshal(canonical)
}

// Hash returns the semantic SHA-256 hash of a validated graph. Diagram
// positions and presentation text do not affect execution identity.
func Hash(definition WorkflowDefinition) (string, error) {
	semantic := definition
	semantic.Description = ""
	semantic.Entry.Description = ""
	semantic.Entry.Example = nil
	semantic.Blocks = append([]BlockSpec(nil), definition.Blocks...)
	for i := range semantic.Blocks {
		semantic.Blocks[i].Title = ""
		semantic.Blocks[i].Description = ""
		semantic.Blocks[i].Input.Description = ""
		semantic.Blocks[i].Input.Example = nil
		semantic.Blocks[i].Position = nil
		semantic.Blocks[i].Outgoing = append([]FlowEdgeSpec(nil), semantic.Blocks[i].Outgoing...)
		for j := range semantic.Blocks[i].Outgoing {
			semantic.Blocks[i].Outgoing[j].Label = ""
		}
	}
	encoded, err := Canonical(semantic)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}
