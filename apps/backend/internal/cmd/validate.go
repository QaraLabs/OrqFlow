package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
	"github.com/spf13/cobra"
)

func newValidateCommand() *cobra.Command {
	var workflowPath, payloadFile, payloadJSON string
	var runtimeEnv bool
	cmd := &cobra.Command{
		Use:   "validate [workflow.orq]",
		Short: "Validate a workflow .orq file",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resolvedWorkflowPath, err := resolveWorkflowPathArg(args, workflowPath, cmd.Flags().Changed("workflow"), "workflow.orq")
			if err != nil {
				return err
			}
			definition, _, err := workflow.LoadDefinitionFile(resolvedWorkflowPath)
			if err != nil {
				if validation, ok := err.(workflow.ValidationErrors); ok {
					for _, issue := range validation.Issues {
						_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "- [%s] %s: %s. fix: %s\n", issue.Type, issue.Path, issue.Message, issue.Fix)
					}
				}
				return err
			}
			if payloadFile != "" || payloadJSON != "" {
				var raw []byte
				if payloadFile != "" {
					raw, err = os.ReadFile(payloadFile)
					if err != nil {
						return err
					}
				} else {
					raw = []byte(payloadJSON)
				}
				payload := map[string]any{}
				if err := json.Unmarshal(raw, &payload); err != nil {
					return fmt.Errorf("parse payload json: %w", err)
				}
				issues := workflow.ValidatePayload(definition.Entry.Schema, payload)
				if len(issues) > 0 {
					for _, issue := range issues {
						_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "- [%s] %s: %s. fix: %s\n", issue.Type, issue.Path, issue.Message, issue.Fix)
					}
					return workflow.ValidationErrors{Issues: issues}
				}
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "payload is valid"); err != nil {
					return err
				}
			}
			if runtimeEnv {
				cfg, err := config.LoadRuntime()
				if err != nil {
					return err
				}
				if err := validateRuntimeEnvironment(cfg, resolvedWorkflowPath); err != nil {
					return err
				}
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "runtime environment is valid"); err != nil {
					return err
				}
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "workflow %s is valid\n", definition.Name)
			return err
		},
	}
	cmd.Flags().StringVar(&workflowPath, "workflow", "workflow.orq", "path to workflow .orq file")
	cmd.Flags().StringVar(&payloadFile, "payload-file", "", "optional path to JSON payload file validated against entry.schema")
	cmd.Flags().StringVar(&payloadJSON, "payload-json", "", "optional inline JSON payload validated against entry.schema")
	cmd.Flags().BoolVar(&runtimeEnv, "runtime-env", false, "also validate runtime environment variables against the workflow contract")
	return cmd
}

func runValidate(args []string, stdout, stderr io.Writer) error {
	return executeCommand(newValidateCommand(), context.Background(), args, stdout, stderr)
}

func resolveWorkflowPathArg(args []string, flagValue string, workflowFlagChanged bool, defaultValue string) (string, error) {
	if len(args) > 0 && workflowFlagChanged {
		return "", fmt.Errorf("provide workflow path either as positional workflow.orq or --workflow, not both")
	}
	if len(args) > 0 {
		return args[0], nil
	}
	if workflowFlagChanged || flagValue != "" {
		return flagValue, nil
	}
	return defaultValue, nil
}

func validateRuntimeEnvironment(_ config.RuntimeConfig, workflowPath string) error {
	_, _, err := orqcontract.ResolveFile(workflowPath)
	return err
}
