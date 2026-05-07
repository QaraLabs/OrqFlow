package system

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

type LogBuffer struct {
	mu      sync.Mutex
	entries []workflow.LogEntry
	limit   int
}

func NewLogBuffer(limit int) *LogBuffer {
	return &LogBuffer{limit: limit, entries: make([]workflow.LogEntry, 0, limit)}
}

func (b *LogBuffer) Append(level, message string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.entries = append(b.entries, workflow.LogEntry{Timestamp: time.Now().UTC(), Level: level, Message: message})
	if len(b.entries) > b.limit {
		b.entries = append([]workflow.LogEntry(nil), b.entries[len(b.entries)-b.limit:]...)
	}
}

func (b *LogBuffer) Entries() []workflow.LogEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	items := make([]workflow.LogEntry, len(b.entries))
	copy(items, b.entries)
	return items
}

type BufferHandler struct {
	next   slog.Handler
	buffer *LogBuffer
}

func NewBufferHandler(next slog.Handler, buffer *LogBuffer) *BufferHandler {
	return &BufferHandler{next: next, buffer: buffer}
}

func (h *BufferHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *BufferHandler) Handle(ctx context.Context, record slog.Record) error {
	h.buffer.Append(record.Level.String(), record.Message)
	return h.next.Handle(ctx, record)
}

func (h *BufferHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &BufferHandler{next: h.next.WithAttrs(attrs), buffer: h.buffer}
}

func (h *BufferHandler) WithGroup(name string) slog.Handler {
	return &BufferHandler{next: h.next.WithGroup(name), buffer: h.buffer}
}
