package system

import (
	"context"
	"log/slog"
	"testing"
)

func TestLogBufferKeepsMostRecentEntriesAndCopies(t *testing.T) {
	buffer := NewLogBuffer(2)
	buffer.Append("INFO", "first")
	buffer.Append("WARN", "second")
	buffer.Append("ERROR", "third")

	entries := buffer.Entries()
	if len(entries) != 2 || entries[0].Message != "second" || entries[1].Message != "third" {
		t.Fatalf("unexpected entries: %+v", entries)
	}
	entries[0].Message = "mutated"
	if got := buffer.Entries()[0].Message; got != "second" {
		t.Fatalf("Entries must return a copy, got %q", got)
	}
}

func TestBufferHandlerRecordsMessagesAndWrapsAttrs(t *testing.T) {
	buffer := NewLogBuffer(5)
	handler := NewBufferHandler(slog.NewTextHandler(testWriter{}, nil), buffer)
	logger := slog.New(handler.WithAttrs([]slog.Attr{slog.String("component", "test")}).WithGroup("runtime"))

	logger.Info("runtime started")

	entries := buffer.Entries()
	if len(entries) != 1 || entries[0].Level != "INFO" || entries[0].Message != "runtime started" {
		t.Fatalf("unexpected buffered entries: %+v", entries)
	}
	if !handler.Enabled(context.Background(), slog.LevelInfo) {
		t.Fatalf("expected wrapped handler to be enabled for info")
	}
}

type testWriter struct{}

func (testWriter) Write(raw []byte) (int, error) {
	return len(raw), nil
}
