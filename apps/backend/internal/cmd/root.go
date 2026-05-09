package cmd

import (
	"context"

	"github.com/spf13/cobra"
)

func NewRootCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "orqflow",
		Short: "OrqFlow local workflow platform",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newInitCommand(), newServeCommand(), newValidateCommand(), newModelerCommand(), newDeployCommand())
	cmd.AddCommand(&cobra.Command{Use: "completion", Hidden: true})
	cmd.SetContext(context.Background())
	return cmd
}
