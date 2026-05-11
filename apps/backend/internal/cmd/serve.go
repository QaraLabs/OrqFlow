package cmd

import (
	"context"
	"errors"
	"fmt"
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
		RunE: func(_ *cobra.Command, _ []string) error {
			if role != "" {
				if err := os.Setenv("ORQFLOW_ROLE", role); err != nil {
					return err
				}
			}
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			runtime, err := app.Build(context.Background())
			if err != nil && strings.Contains(cfg.DatabaseURL, "localhost:5432") {
				cmd := exec.CommandContext(context.Background(), "docker", "compose", "up", "-d", "postgres")
				if output, composeErr := cmd.CombinedOutput(); composeErr != nil {
					return fmt.Errorf("start local postgres with docker compose: %w: %s", composeErr, string(output))
				}
				runtime, err = waitForRuntime(context.Background(), app.Build, localPostgresStartupTimeout, localPostgresRetryInterval)
			}
			if err != nil {
				return err
			}
			if err := runtime.Serve(context.Background()); err != nil && !errors.Is(err, http.ErrServerClosed) {
				return err
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&role, "role", "", "runtime role: all, api, or worker")
	return cmd
}

func waitForRuntime(ctx context.Context, build func(context.Context) (*app.Runtime, error), timeout, interval time.Duration) (*app.Runtime, error) {
	if interval <= 0 {
		interval = localPostgresRetryInterval
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var lastErr error
	for {
		runtime, err := build(ctx)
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
