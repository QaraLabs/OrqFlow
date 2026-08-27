package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

func runValidate(args []string, stdout, stderr io.Writer) error {
	flags := newFlagSet("validate", "Usage: orqflow validate [workflow.orq] [flags]", stderr)
	workflowPath := flags.String("workflow", "workflow.orq", "path to workflow .orq file")
	payloadFile := flags.String("payload-file", "", "optional path to JSON payload file validated against entry.schema")
	payloadJSON := flags.String("payload-json", "", "optional inline JSON payload validated against entry.schema")
	runtimeEnv := flags.Bool("runtime-env", false, "also validate runtime environment variables against the workflow contract")
	help, err := parseFlags(flags, args)
	if err != nil || help {
		return err
	}
	if flags.NArg() > 1 {
		return fmt.Errorf("validate accepts at most one workflow path")
	}
	resolvedWorkflowPath, err := resolveWorkflowPathArg(flags.Args(), *workflowPath, flagChanged(flags, "workflow"), "workflow.orq")
	if err != nil {
		return err
	}
	definition, _, err := workflow.LoadDefinitionFile(resolvedWorkflowPath)
	if err != nil {
		if validation, ok := err.(workflow.ValidationErrors); ok {
			for _, issue := range validation.Issues {
				fmt.Fprintf(stderr, "- [%s] %s: %s. fix: %s\n", issue.Type, issue.Path, issue.Message, issue.Fix)
			}
		}
		return err
	}
	if *payloadFile != "" || *payloadJSON != "" {
		var raw []byte
		if *payloadFile != "" {
			raw, err = os.ReadFile(*payloadFile)
			if err != nil {
				return err
			}
		} else {
			raw = []byte(*payloadJSON)
		}
		payload := map[string]any{}
		if err := json.Unmarshal(raw, &payload); err != nil {
			return fmt.Errorf("parse payload json: %w", err)
		}
		issues := workflow.ValidatePayload(definition.Entry.Schema, payload)
		if len(issues) > 0 {
			for _, issue := range issues {
				fmt.Fprintf(stderr, "- [%s] %s: %s. fix: %s\n", issue.Type, issue.Path, issue.Message, issue.Fix)
			}
			return workflow.ValidationErrors{Issues: issues}
		}
		fmt.Fprintln(stdout, "payload is valid")
	}
	if *runtimeEnv {
		cfg, err := config.LoadRuntime()
		if err != nil {
			return err
		}
		if err := validateRuntimeEnvironment(cfg, resolvedWorkflowPath); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "runtime environment is valid")
	}
	fmt.Fprintf(stdout, "workflow %s is valid\n", definition.Name)
	return nil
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
