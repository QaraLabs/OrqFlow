package database

import "testing"

func TestEncodeHelpers(t *testing.T) {
	if got := string(encode(map[string]any{"ok": true})); got != `{"ok":true}` {
		t.Fatalf("unexpected encoded value: %q", got)
	}
	if got := string(encode(nil)); got != "{}" {
		t.Fatalf("nil encode should be object fallback, got %q", got)
	}
	if got := string(encodeNullable(nil)); got != "null" {
		t.Fatalf("nil nullable encode should be null, got %q", got)
	}
}
