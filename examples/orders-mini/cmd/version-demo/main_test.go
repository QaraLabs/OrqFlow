package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateWorkflowSourceReplacesPreviousMarker(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workflow.orq")
	initial := markerPrefix + " old\nsyntax = \"orq/v1\";\n"
	if err := os.WriteFile(path, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := updateWorkflowSource(path, "new"); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	if strings.Count(got, markerPrefix) != 1 {
		t.Fatalf("expected one marker, got:\n%s", got)
	}
	if !strings.HasPrefix(got, markerPrefix+" new\n") {
		t.Fatalf("expected new marker at top, got:\n%s", got)
	}
	if !strings.Contains(got, `syntax = "orq/v1";`) {
		t.Fatalf("expected workflow content to be preserved, got:\n%s", got)
	}
}
