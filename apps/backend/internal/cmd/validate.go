package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/spf13/cobra"
)

func newValidateCommand() *cobra.Command {
	var workflowPath string
	var payloadFile string
	var payloadJSON string
	cmd := &cobra.Command{
		Use:   "validate",
		Short: "Validate a workflow .orq file",
		RunE: func(_ *cobra.Command, _ []string) error {
			definition, _, err := workflow.LoadDefinitionFile(workflowPath)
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
			fmt.Printf("workflow %s %s is valid\n", definition.Name, definition.Version)
			return nil
		},
	}
	cmd.Flags().StringVar(&workflowPath, "workflow", "workflow.orq", "path to workflow .orq file")
	cmd.Flags().StringVar(&payloadFile, "payload-file", "", "optional path to JSON payload file validated against entry.schema")
	cmd.Flags().StringVar(&payloadJSON, "payload-json", "", "optional inline JSON payload validated against entry.schema")
	return cmd
}
