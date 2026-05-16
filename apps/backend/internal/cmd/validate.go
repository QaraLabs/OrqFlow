package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
	"github.com/spf13/cobra"
)

func newValidateCommand() *cobra.Command {
	var workflowPath string
	var payloadFile string
	var payloadJSON string
	var runtimeEnv bool
	cmd := &cobra.Command{
		Use:   "validate [workflow.orq]",
		Short: "Validate a workflow .orq file",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resolvedWorkflowPath, err := resolveWorkflowPathArg(cmd, args, workflowPath, "workflow.orq")
			if err != nil {
				return err
			}
			definition, _, err := workflow.LoadDefinitionFile(resolvedWorkflowPath)
			if err != nil {
				if validation, ok := err.(workflow.ValidationErrors); ok {
					for _, issue := range validation.Issues {
						fmt.Fprintf(os.Stderr, "- [%s] %s: %s. fix: %s\n", issue.Type, issue.Path, issue.Message, issue.Fix)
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
						fmt.Fprintf(os.Stderr, "- [%s] %s: %s. fix: %s\n", issue.Type, issue.Path, issue.Message, issue.Fix)
					}
					return workflow.ValidationErrors{Issues: issues}
				}
				fmt.Println("payload is valid")
			}
			if runtimeEnv {
				cfg, err := config.LoadRuntime()
				if err != nil {
					return err
				}
				if err := validateRuntimeEnvironment(cfg, resolvedWorkflowPath); err != nil {
					return err
				}
				fmt.Println("runtime environment is valid")
			}
			fmt.Printf("workflow %s is valid\n", definition.Name)
			return nil
		},
	}
	cmd.Flags().StringVar(&workflowPath, "workflow", "workflow.orq", "path to workflow .orq file")
	cmd.Flags().StringVar(&payloadFile, "payload-file", "", "optional path to JSON payload file validated against entry.schema")
	cmd.Flags().StringVar(&payloadJSON, "payload-json", "", "optional inline JSON payload validated against entry.schema")
	cmd.Flags().BoolVar(&runtimeEnv, "runtime-env", false, "also validate runtime environment variables against the workflow contract")
	return cmd
}

func resolveWorkflowPathArg(cmd *cobra.Command, args []string, flagValue string, defaultValue string) (string, error) {
	if len(args) > 0 && cmd.Flags().Changed("workflow") {
		return "", fmt.Errorf("provide workflow path either as positional workflow.orq or --workflow, not both")
	}
	if len(args) > 0 {
		return args[0], nil
	}
	if cmd.Flags().Changed("workflow") || flagValue != "" {
		return flagValue, nil
	}
	return defaultValue, nil
}

func validateRuntimeEnvironment(cfg config.RuntimeConfig, workflowPath string) error {
	doc, _, err := orqcontract.ResolveFile(workflowPath)
	if err != nil {
		return err
	}
	missing := make([]string, 0)
	if !doc.Backends.Declared {
		return nil
	}
	for _, backend := range doc.Backends.Entries {
		if _, ok := cfg.Backends[backend.Name]; !ok {
			missing = append(missing, backend.Name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("ORQFLOW_BACKENDS is missing backend(s) declared in backends: %s", strings.Join(missing, ", "))
	}
	return nil
}
