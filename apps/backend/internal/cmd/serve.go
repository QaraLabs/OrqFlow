package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/app"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
)

const (
	localPostgresStartupTimeout = 30 * time.Second
	localPostgresRetryInterval  = 200 * time.Millisecond
)

func runServe(ctx context.Context, args []string, stderr io.Writer) error {
	flags := newFlagSet("serve", "Usage: orqflow serve [--role all|api|engine]", stderr)
	role := flags.String("role", "", "runtime role: all, api, or engine")
	help, err := parseFlags(flags, args)
	if err != nil || help {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("serve accepts no positional arguments")
	}
	if *role != "" {
		if err := os.Setenv("ORQFLOW_ROLE", *role); err != nil {
			return err
		}
	}
	cfg, err := config.LoadRuntime()
	if err != nil {
		return err
	}
	runtime, err := app.Build(ctx, cfg)
	if err != nil && strings.Contains(cfg.DatabaseURL, "localhost:5432") {
		command := exec.CommandContext(ctx, "docker", "compose", "up", "-d", "postgres")
		if output, composeErr := command.CombinedOutput(); composeErr != nil {
			return fmt.Errorf("start local postgres with docker compose: %w: %s", composeErr, string(output))
		}
		runtime, err = waitForRuntime(ctx, cfg, app.Build, localPostgresStartupTimeout, localPostgresRetryInterval)
	}
	if err != nil {
		return err
	}
	if err := runtime.Serve(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func waitForRuntime(ctx context.Context, cfg config.RuntimeConfig, build func(context.Context, config.RuntimeConfig) (*app.Runtime, error), timeout, interval time.Duration) (*app.Runtime, error) {
	if interval <= 0 {
		interval = localPostgresRetryInterval
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var lastErr error
	for {
		runtime, err := build(ctx, cfg)
		if err == nil {
			return runtime, nil
		}
		lastErr = err

		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, fmt.Errorf("wait for local postgres readiness: %w", lastErr)
		case <-timer.C:
		}
	}
}
