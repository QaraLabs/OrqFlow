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
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/executor"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/httpapi"
	appruntime "github.com/QaraLabs/OrqFlow/apps/backend/internal/runtime"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/system"
)

type Runtime struct {
	Config     config.Config
	Logger     *slog.Logger
	LogBuffer  *system.LogBuffer
	Store      *database.Store
	Service    *appruntime.Service
	HTTPServer *http.Server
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
	serviceExecutor := executor.NewHTTPServiceExecutor(cfg.BackendURL)
	service := appruntime.NewService(store, serviceExecutor)
	service.SetRuntimeProviders(logBuffer.Entries)
	if err := service.BootstrapEmpty(ctx); err != nil {
		return nil, err
	}
	handler := httpapi.New(service, httpapi.Options{OperatorCreateRequestsEnabled: cfg.OperatorCreateRequestsEnabled, DeployToken: cfg.DeployToken})
	runtime := &Runtime{Config: cfg, Logger: logger, LogBuffer: logBuffer, Store: store, Service: service, HTTPServer: &http.Server{Addr: cfg.HTTPAddr, Handler: handler}}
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
	const fn = "app.Runtime.Serve"

	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer cancel()
	r.Logger.Info("starting OrqFlow runtime", "fn", fn, "httpAddr", r.Config.HTTPAddr, "runtimeInterval", r.Config.RuntimeInterval)
	go runner(ctx, r.Service, r.Config.RuntimeInterval)
	go func() {
		<-ctx.Done()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer shutdownCancel()
		_ = r.HTTPServer.Shutdown(shutdownCtx)
	}()
	return r.HTTPServer.ListenAndServe()
}

func runner(ctx context.Context, service *appruntime.Service, runtimeInterval time.Duration) {
	runtimeTicker := time.NewTicker(runtimeInterval)
	defer runtimeTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-runtimeTicker.C:
			_ = service.AdvanceAll(ctx)
		}
	}
}
