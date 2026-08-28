package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	workercontract "github.com/QaraLabs/OrqFlow/examples/worker/gen/worker"
	"github.com/QaraLabs/OrqFlow/packages/go/orqclient"
)

const (
	baseURL         = "http://127.0.0.1:17400"
	leaseDuration   = 3 * time.Second
	processingDelay = 8 * time.Second
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Stdout, baseURL, processingDelay); err != nil {
		slog.Error("example worker stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, output io.Writer, runtimeURL string, delay time.Duration) error {
	logger := slog.New(slog.NewTextHandler(output, nil))
	client := orqclient.New(orqclient.Config{
		BaseURL:        runtimeURL,
		WorkerID:       "example-report-worker",
		Token:          os.Getenv("ORQFLOW_WORKER_TOKEN"),
		LeaseDuration:  leaseDuration,
		RequestTimeout: 5 * time.Second,
	})
	workercontract.RegisterPrepareReportWorker(client, prepareReportHandler(logger, delay))
	logger.Info("example worker ready", "base_url", runtimeURL, "worker_id", "example-report-worker", "topic", "prepare-report")
	err := client.Run(ctx)
	if ctx.Err() != nil {
		return nil
	}
	return err
}

func prepareReportHandler(logger *slog.Logger, delay time.Duration) workercontract.PrepareReportCubeFunc {
	return func(ctx context.Context, input workercontract.StartReport) (workercontract.ReportPrepared, error) {
		logger.Info("job leased; automatic renewal enabled", "report_id", input.ReportId, "lease", leaseDuration, "renew_every", leaseDuration/3)
		output, err := prepareReport(ctx, input, delay)
		if err != nil {
			logger.Warn("report processing stopped", "report_id", input.ReportId, "error", err)
			return output, err
		}
		logger.Info("report prepared; completing durable job", "report_id", input.ReportId)
		return output, nil
	}
}

func prepareReport(ctx context.Context, input workercontract.StartReport, delay time.Duration) (workercontract.ReportPrepared, error) {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return workercontract.ReportPrepared{}, ctx.Err()
	case <-timer.C:
		return workercontract.ReportPrepared(input), nil
	}
}
