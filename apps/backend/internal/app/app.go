// Package app wires the backend runtime application.
package app

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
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
	Config     config.RuntimeConfig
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

func Build(ctx context.Context, cfg config.RuntimeConfig) (*Runtime, error) {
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
	serviceExecutor := executor.NewHTTPServiceExecutorWithBackends(cfg.Backends)
	service := appruntime.NewService(store, serviceExecutor)
	service.ConfigureWorker(cfg.WorkerID, cfg.WorkerBatchSize, cfg.WorkerConcurrency, cfg.WorkerLeaseTTL)
	service.SetRuntimeProviders(logBuffer.Entries)
	if err := service.BootstrapEmpty(ctx); err != nil {
		return nil, err
	}
	handler := httpapi.New(service, httpapi.Options{OperatorCreateRequestsEnabled: cfg.OperatorCreateRequestsEnabled, ControlToken: cfg.ControlToken, DeployToken: cfg.DeployToken, WebDir: webDistDir(cfg.ProjectRoot)})
	runtime := &Runtime{Config: cfg, Logger: logger, LogBuffer: logBuffer, Store: store, Service: service, HTTPServer: &http.Server{Addr: cfg.HTTPAddr, Handler: handler}}
	success = true
	return runtime, nil
}

func webDistDir(projectRoot string) string {
	webDir := filepath.Join(projectRoot, "apps", "web", "dist")
	if _, err := os.Stat(filepath.Join(webDir, "index.html")); err != nil {
		return ""
	}
	return webDir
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
	r.Logger.Info("starting OrqFlow runtime", "fn", fn, "role", r.Config.Role, "httpAddr", r.Config.HTTPAddr, "busyPollInterval", r.Config.WorkerBusyPollInterval, "idlePollInterval", r.Config.WorkerIdlePollInterval)
	if r.Config.Role == "all" || r.Config.Role == "worker" {
		go runner(ctx, r.Service, r.Config.WorkerIdlePollInterval, r.Config.WorkerBusyPollInterval)
	}
	if r.Config.Role == "worker" {
		<-ctx.Done()
		return nil
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer shutdownCancel()
		_ = r.HTTPServer.Shutdown(shutdownCtx)
	}()
	return r.HTTPServer.ListenAndServe()
}

func runner(ctx context.Context, service *appruntime.Service, idleInterval, busyInterval time.Duration) {
	if idleInterval <= 0 {
		idleInterval = 500 * time.Millisecond
	}
	if busyInterval <= 0 {
		busyInterval = 100 * time.Millisecond
	}
	nextInterval := busyInterval
	for {
		timer := time.NewTimer(nextInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			claimed, err := service.AdvanceAllWithCount(ctx)
			if err == nil && claimed > 0 {
				nextInterval = busyInterval
			} else {
				nextInterval = idleInterval
			}
		}
	}
}
