package orqgraph

import "testing"

func TestDecodeRetainsInvalidDraftButParseRequiresExecutableGraph(t *testing.T) {
	raw := []byte(`{"schemaVersion":"orqflow/v1","semantics":"bpmn","name":"Draft","blocks":[{"id":"start","kind":"start","title":"Start","input":{},"outgoing":[{"id":"dangling","from":"start","to":"next"}]}],"entry":{}}`)
	draft, err := Decode(raw)
	if err != nil || draft.Name != "Draft" || draft.Blocks[0].Outgoing[0].To != "next" {
		t.Fatalf("draft not retained: %+v %v", draft, err)
	}
	if err := Validate(draft); err == nil {
		t.Fatal("dangling draft is deployable")
	}
	if _, err := Parse(raw); err == nil {
		t.Fatal("runtime Parse accepted invalid draft")
	}
}
