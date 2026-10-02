package workflow

import "testing"

func TestMutationsMustCommute(t *testing.T) {
	for _, changes := range []map[string]any{
		{"customer": map[string]any{}, "customer.name": "Ada"},
		{"a.b": true, "a.b.c": false},
		{"a..b": true},
		{"a.": true},
		{" a": true},
	} {
		if err := ValidateUserContextMutations(changes); err == nil {
			t.Fatalf("accepted order-dependent or malformed mutations: %#v", changes)
		}
	}
	if err := ValidateUserContextMutations(map[string]any{"customer.name": "Ada", "customer.age": 37, "customers": 2}); err != nil {
		t.Fatalf("disjoint updates should commute: %v", err)
	}
}

func TestSetAndGetContextValue(t *testing.T) {
	ctx := map[string]any{}
	if err := Set(ctx, "decision.status", "approved"); err != nil {
		t.Fatalf("Set returned error: %v", err)
	}
	value, ok := Get(ctx, "decision.status")
	if !ok {
		t.Fatal("expected value to exist")
	}
	got, ok := value.(string)
	if !ok {
		t.Fatalf("expected string value, got %T", value)
	}
	if got != "approved" {
		t.Fatalf("unexpected value %q", got)
	}
}

func TestSetRejectsReservedTopLevelKey(t *testing.T) {
	ctx := map[string]any{}
	if err := Set(ctx, "_orqflow.meta", "x"); err == nil {
		t.Fatal("expected reserved key validation error")
	}
}

func TestDeleteAndSetSystemValue(t *testing.T) {
	ctx := map[string]any{"decision": map[string]any{"status": "approved", "comment": "ok"}}
	if err := Delete(ctx, "decision.comment"); err != nil {
		t.Fatal(err)
	}
	if _, ok := Get(ctx, "decision.comment"); ok {
		t.Fatalf("expected value to be deleted: %+v", ctx)
	}
	if err := Delete(ctx, "decision.missing"); err != nil {
		t.Fatalf("deleting missing leaf should be harmless: %v", err)
	}
	if err := Delete(ctx, "missing.value"); err == nil {
		t.Fatal("expected missing nested path to fail")
	}
	if err := Delete(ctx, "_orqflow.workflow.version"); err == nil {
		t.Fatal("expected reserved delete to fail")
	}

	SetSystemValue(ctx, "workflow.version", "v1.0.0")
	if got, ok := Get(ctx, "_orqflow.workflow.version"); !ok || got != "v1.0.0" {
		t.Fatalf("unexpected system value: got=%v ok=%v ctx=%+v", got, ok, ctx)
	}
}

func TestSystemMetadataHelpers(t *testing.T) {
	ctx := map[string]any{}
	snapshot := WorkflowSnapshot{
		SnapshotID:      "snapshot-1",
		CommitHash:      "abcdef123456",
		ShortCommitHash: "abcdef12",
		SourceRef:       "workflow.orq",
	}

	SetRequestSystemMetadata(ctx, "request-1")
	SetWorkflowSystemMetadata(ctx, snapshot)

	for path, want := range map[string]any{
		"_orqflow.request.requestId":        "request-1",
		"_orqflow.workflow.snapshotId":      "snapshot-1",
		"_orqflow.workflow.commitHash":      "abcdef123456",
		"_orqflow.workflow.shortCommitHash": "abcdef12",
		"_orqflow.workflow.sourceRef":       "workflow.orq",
	} {
		if got, ok := Get(ctx, path); !ok || got != want {
			t.Fatalf("unexpected system metadata %s: got=%v ok=%v ctx=%+v", path, got, ok, ctx)
		}
	}
}

func TestValidateUserContextMutationsRejectsSystemPaths(t *testing.T) {
	if err := ValidateUserContextMutations(map[string]any{"status": "approved", "decision.code": "ok"}); err != nil {
		t.Fatalf("expected user mutations to pass: %v", err)
	}
	if err := ValidateUserContextMutations(map[string]any{"_orqflow.workflow.commitHash": "bad"}); err == nil {
		t.Fatal("expected system mutation to fail")
	}
	if !IsReservedTopLevelKey("_system") || IsReservedTopLevelKey("system") {
		t.Fatal("unexpected reserved key classification")
	}
}

func TestSetRejectsInvalidPaths(t *testing.T) {
	ctx := map[string]any{"decision": "approved"}
	if err := Set(ctx, "", "x"); err == nil {
		t.Fatal("expected empty path to fail")
	}
	if err := Set(ctx, "decision.status", "approved"); err == nil {
		t.Fatal("expected non-object path to fail")
	}
	if _, ok := Get(ctx, "decision.status"); ok {
		t.Fatal("nested lookup through scalar should not exist")
	}
}
