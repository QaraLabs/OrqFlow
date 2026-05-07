package workflow

import "testing"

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
