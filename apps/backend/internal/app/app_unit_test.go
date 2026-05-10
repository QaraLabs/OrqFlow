package app

import (
	"log/slog"
	"testing"
)

func TestParseLogLevel(t *testing.T) {
	if got := parseLogLevel("debug"); got != slog.LevelDebug {
		t.Fatalf("unexpected debug level: %v", got)
	}
	if got := parseLogLevel("not-a-level"); got != slog.LevelInfo {
		t.Fatalf("invalid level should default to info, got %v", got)
	}
}
