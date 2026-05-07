package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/exec"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/app"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/spf13/cobra"
)

func newServeCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Run the backend runtime, watcher, and optional mock server",
		RunE: func(_ *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			runtime, err := app.Build(context.Background())
			if err != nil && cfg.Environment == config.EnvironmentLocal && cfg.StorageDriver == config.StorageDriverPostgres {
				cmd := exec.CommandContext(context.Background(), "docker", "compose", "up", "-d", "postgres")
				if output, composeErr := cmd.CombinedOutput(); composeErr != nil {
					return fmt.Errorf("start local postgres with docker compose: %w: %s", composeErr, string(output))
				}
				runtime, err = app.Build(context.Background())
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
}
