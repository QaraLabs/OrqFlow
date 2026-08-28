// Package cmd defines the OrqFlow backend CLI commands.
package cmd

import (
	"context"
	"io"

	"github.com/spf13/cobra"
)

func Execute(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	return executeCommand(NewRootCommand(), ctx, args, stdout, stderr)
}

func NewRootCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "orqflow",
		Short:         "OrqFlow local workflow platform",
		Args:          cobra.NoArgs,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newInitCommand(), newServeCommand(), newValidateCommand(), newDeployCommand())
	return cmd
}

func executeCommand(cmd *cobra.Command, ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if args == nil {
		args = []string{}
	}
	cmd.SetArgs(args)
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	return cmd.ExecuteContext(ctx)
}
