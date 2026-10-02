package workflow

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCoverageDefinitionFileLoadPaths(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "flow.orq.json")
	content := nativeGraph(t)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	definition, source, err := LoadDefinitionFile(path)
	if err != nil || definition.Name != "Native" || source != string(content) {
		t.Fatalf("LoadDefinitionFile = (%q, %d bytes, %v)", definition.Name, len(source), err)
	}
	if _, _, err := LoadDefinitionFile(filepath.Join(dir, "missing.orq")); err == nil {
		t.Fatal("expected missing source error")
	}

	badGraph := filepath.Join(dir, "bad.orq.json")
	if err := os.WriteFile(badGraph, []byte(`{"schemaVersion":"invalid"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, source, err := LoadDefinitionFile(badGraph); err == nil || source == "" {
		t.Fatalf("expected parse failure with original source, got %q, %v", source, err)
	}

	contract := filepath.Join(dir, "bad.orq")
	if err := os.WriteFile(contract, []byte(`syntax = "orq/v1"; package demo.v1;`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, source, err := LoadDefinitionFile(contract); err == nil || source == "" {
		t.Fatalf("expected contract validation failure with source, got %q, %v", source, err)
	}
}

func TestCoverageContextMutationAndSystemMetadata(t *testing.T) {
	ctx := map[string]any{"scalar": 1, "nested": map[string]any{"keep": true}}
	if err := Set(ctx, "scalar.child", "bad"); err == nil {
		t.Fatal("expected Set to reject traversal through scalar")
	}
	if err := Delete(ctx, "missing.child"); err == nil {
		t.Fatal("expected Delete to reject missing intermediate path")
	}
	if err := Delete(ctx, "nested.absent"); err != nil {
		t.Fatalf("deleting absent leaf should be idempotent: %v", err)
	}
	if err := ValidateUserContextMutations(map[string]any{"a": 1, "a.b": 2}); err == nil {
		t.Fatal("expected overlapping updates to fail")
	}

	snapshot := WorkflowSnapshot{SnapshotID: "snap", CommitHash: "commit", ShortCommitHash: "short", SourceRef: "flow.orq"}
	SetRequestSystemMetadata(ctx, "req")
	SetWorkflowSystemMetadata(ctx, snapshot)
	for path, want := range map[string]any{
		SystemPathRequestID: "req", SystemPathWorkflowSnapshotID: "snap",
		SystemPathWorkflowCommitHash: "commit", SystemPathWorkflowShortCommitHash: "short",
		SystemPathWorkflowSourceRef: "flow.orq",
	} {
		if got, ok := Get(ctx, SystemContextKey+"."+path); !ok || got != want {
			t.Errorf("Get(%s) = (%v, %t), want %v", path, got, ok, want)
		}
	}
}

func TestCoveragePayloadNestedArraysAndScalarTypes(t *testing.T) {
	schema := map[string]any{
		"type":     "object",
		"required": []any{"id"},
		"properties": map[string]any{
			"id":    map[string]any{"type": "string", "format": "uuid"},
			"count": map[string]any{"type": "integer"},
			"items": map[string]any{"type": "array", "items": map[string]any{"type": "object", "required": []any{"name"}}},
		},
	}
	issues := ValidatePayload(schema, map[string]any{
		"id": "not-a-uuid", "count": 1.5,
		"items": []any{map[string]any{}, "not-an-object"},
	})
	if len(issues) != 3 {
		t.Fatalf("expected format, integer and nested required issues, got %+v", issues)
	}
	if got := matchesType("number", int32(2)); !got {
		t.Fatal("int32 should satisfy number")
	}
	if got := matchesType("integer", float64(2)); !got {
		t.Fatal("integral float should satisfy integer")
	}
	if got := matchesType("unknown", struct{}{}); !got {
		t.Fatal("unknown schema types retain permissive compatibility")
	}
}

func TestCoverageEventPayloadHelpersAndTimestamp(t *testing.T) {
	if got := NewEventPayload(); got != nil {
		t.Fatalf("empty payload = %#v, want nil", got)
	}
	wantTime := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("test", 3600))
	payload := NewEventPayload(
		PayloadBlockID("b"), PayloadEdgeID("e"), PayloadEdgeIDs([]string{"e1", "e2"}),
		PayloadTopic("topic"), PayloadError("failure"), PayloadTo("next"),
		PayloadTargets([]string{"a", "b"}), PayloadAttempt(2), PayloadRetryAt(wantTime),
		PayloadWakeUpAt(wantTime), PayloadLoopRole(LoopRoleRepeat), PayloadFinishBlockID("finish"),
		PayloadWorkflowCommitHash("commit"), PayloadKind("task"), PayloadTaskID("task"), PayloadArrivalID("arrival"),
	)
	if len(payload) != 16 || payload[EventPayloadBlockID] != "b" || payload[EventPayloadAttempt] != 2 {
		t.Fatalf("unexpected event payload: %#v", payload)
	}
	event := NewEventAt("req", "exec", EventTypeStepActivated, "started", payload, "corr", wantTime)
	if event.EventID == "" || event.RequestID != "req" || event.ExecutionID != "exec" || event.Type != string(EventTypeStepActivated) || !event.OccurredAt.Equal(wantTime) {
		t.Fatalf("unexpected event: %+v", event)
	}
	if !NewEvent("req", "", EventTypeRequestCreated, "created", nil, "").OccurredAt.After(time.Time{}) {
		t.Fatal("NewEvent must populate an occurrence time")
	}
}
