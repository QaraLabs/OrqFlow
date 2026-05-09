package app

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/database"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/httpapi"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/mockserver"
	appruntime "github.com/QaraLabs/OrqFlow/apps/backend/internal/runtime"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/system"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

type Runtime struct {
	Config     config.Config
	Logger     *slog.Logger
	LogBuffer  *system.LogBuffer
	Store      *database.Store
	Service    *appruntime.Service
	HTTPServer *http.Server
	MockServer *mockserver.Server
	Mock       *mockserver.Controller
}

const (
	logBufferCapacity = 200
	shutdownTimeout   = 5 * time.Second
)

func Build(ctx context.Context) (*Runtime, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	logBuffer := system.NewLogBuffer(logBufferCapacity)
	logger := slog.New(system.NewBufferHandler(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: parseLogLevel(cfg.LogLevel)}), logBuffer))
	store, err := database.Open(ctx, cfg)
	if err != nil {
		return nil, err
	}
	success := false
	defer func() {
		if !success {
			_ = store.Close()
		}
	}()
	definition, sourceContract, sourceMeta, err := workflow.LoadDefinitionFileWithMetadata(cfg.WorkflowSource)
	if err != nil {
		return nil, err
	}
	embeddedMock := mockserver.New(cfg.MockAddr, func() (workflow.WorkflowSnapshot, error) {
		return store.ActiveSnapshot(context.Background())
	})
	mockController := mockserver.NewController(embeddedMock, cfg.MockEnabled)
	executor := mockserver.NewHTTPExecutor(cfg.MockAddr, mockController.Enabled)
	service := appruntime.NewService(store, executor)
	service.SetRuntimeProviders(mockController.Status, logBuffer.Entries, mockController.Start, mockController.Stop)
	if err := service.Bootstrap(ctx, definition, sourceContract, sourceMeta); err != nil {
		return nil, err
	}
	if _, err := service.PublishWorkflow(ctx, definition, sourceContract, sourceMeta); err != nil {
		return nil, err
	}
	handler := httpapi.New(service, httpapi.Options{OperatorCreateRequestsEnabled: cfg.OperatorCreateRequestsEnabled})
	runtime := &Runtime{Config: cfg, Logger: logger, LogBuffer: logBuffer, Store: store, Service: service, HTTPServer: &http.Server{Addr: cfg.HTTPAddr, Handler: handler}, MockServer: embeddedMock, Mock: mockController}
	success = true
	return runtime, nil
}

func parseLogLevel(value string) slog.Level {
	var level slog.Level
	if err := level.UnmarshalText([]byte(value)); err != nil {
		return slog.LevelInfo
	}
	return level
}

func (r *Runtime) Serve(ctx context.Context) error {
	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer cancel()
	r.Logger.Info("starting OrqFlow runtime", "httpAddr", r.Config.HTTPAddr, "runtimeInterval", r.Config.RuntimeInterval, "watchInterval", r.Config.WatchInterval)
	if r.Mock != nil && r.Mock.Enabled() {
		if err := r.Mock.Start(); err != nil {
			return err
		}
		r.Logger.Info("mock server started", "addr", r.Config.MockAddr)
	}
	go runner(ctx, r.Service, r.Config.WorkflowSource, r.Config.RuntimeInterval, r.Config.WatchInterval, r.Logger)
	go func() {
		<-ctx.Done()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer shutdownCancel()
		_ = r.HTTPServer.Shutdown(shutdownCtx)
		if r.MockServer != nil {
			_ = r.Mock.Stop(shutdownCtx)
		}
	}()
	return r.HTTPServer.ListenAndServe()
}

func runner(ctx context.Context, service *appruntime.Service, workflowSource string, runtimeInterval, watchInterval time.Duration, logger *slog.Logger) {
	runtimeTicker := time.NewTicker(runtimeInterval)
	defer runtimeTicker.Stop()
	watchTicker := time.NewTicker(watchInterval)
	defer watchTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-runtimeTicker.C:
			_ = service.AdvanceAll(ctx)
		case <-watchTicker.C:
			refreshWorkflowSource(ctx, service, workflowSource, logger)
		}
	}
}

func refreshWorkflowSource(ctx context.Context, service *appruntime.Service, workflowSource string, logger *slog.Logger) {
	definition, sourceContract, sourceMeta, err := workflow.LoadDefinitionFileWithMetadata(workflowSource)
	if err != nil {
		_ = service.MarkWorkflowSourceError(ctx, err)
		logger.Warn("workflow source refresh failed", "path", workflowSource, "error", err)
		return
	}
	current, _ := service.ActiveWorkflow(ctx)
	published, err := service.PublishWorkflow(ctx, definition, sourceContract, sourceMeta)
	if err != nil {
		_ = service.MarkWorkflowSourceError(ctx, err)
		logger.Warn("workflow source publish failed", "path", workflowSource, "error", err)
		return
	}
	if current.CommitHash != "" && current.CommitHash != published.CommitHash {
		logger.Info("workflow source published", "path", workflowSource, "commit", published.ShortCommitHash)
	}
}
