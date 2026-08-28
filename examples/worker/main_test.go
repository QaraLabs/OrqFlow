package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	workercontract "github.com/QaraLabs/OrqFlow/examples/worker/gen/worker"
)

func TestPrepareReportCompletesOrStopsWithContext(t *testing.T) {
	input := workercontract.StartReport{ReportId: "report-42"}
	var logs bytes.Buffer
	handler := prepareReportHandler(slog.New(slog.NewTextHandler(&logs, nil)), time.Millisecond)
	output, err := handler(context.Background(), input)
	if err != nil || output.ReportId != input.ReportId {
		t.Fatalf("unexpected result: output=%+v err=%v", output, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := prepareReportHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), time.Hour)(ctx, input); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if text := logs.String(); !strings.Contains(text, "job leased") || !strings.Contains(text, "report prepared") {
		t.Fatalf("missing lifecycle logs: %s", text)
	}
}

func TestRunReportsRuntimeErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "runtime unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	var logs bytes.Buffer
	if err := run(context.Background(), &logs, server.URL, time.Millisecond); err == nil {
		t.Fatal("expected runtime error")
	}
	if !strings.Contains(logs.String(), "example worker ready") {
		t.Fatalf("missing ready log: %s", logs.String())
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := run(ctx, io.Discard, server.URL, time.Millisecond); err != nil {
		t.Fatalf("cancelled worker returned an error: %v", err)
	}
}
