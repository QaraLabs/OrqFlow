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
	"github.com/spf13/cobra"
)

const (
	localPostgresStartupTimeout = 30 * time.Second
	localPostgresRetryInterval  = 200 * time.Millisecond
)

func newServeCommand() *cobra.Command {
	var role string
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the backend runtime",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			if role != "" {
				if err := os.Setenv("ORQFLOW_ROLE", role); err != nil {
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
			defer func() { _ = runtime.Store.Close() }()
			if err := runtime.Serve(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
				return err
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&role, "role", "", "runtime role: all, api, or engine")
	return cmd
}

func runServe(ctx context.Context, args []string, stderr io.Writer) error {
	return executeCommand(newServeCommand(), ctx, args, io.Discard, stderr)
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
