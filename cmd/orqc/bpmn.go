package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/QaraLabs/OrqFlow/packages/go/orqbpmn"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
	"github.com/spf13/cobra"
)

func newImportBPMNCommand() *cobra.Command {
	var output, report string
	cmd := &cobra.Command{
		Use:   "import-bpmn <process.bpmn> [workflow.orq.json]",
		Short: "Convert a Camunda BPMN process to an explicit OrqFlow graph",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 2 {
				if cmd.Flags().Changed("out") {
					return fmt.Errorf("provide output as a positional argument or --out, not both")
				}
				output = args[1]
			}
			if output == "" {
				output = strings.TrimSuffix(args[0], filepath.Ext(args[0])) + ".orq.json"
			}
			if err := distinctPaths(args[0], output, report); err != nil {
				return err
			}
			source, err := os.ReadFile(args[0])
			if err != nil {
				return err
			}
			result, importErr := orqbpmn.Import(source)
			if report != "" && result != nil {
				data, err := json.MarshalIndent(result.Report, "", "  ")
				if err != nil {
					return err
				}
				if err := writeOutput(report, append(data, '\n')); err != nil {
					return err
				}
			}
			if importErr != nil {
				return importErr
			}
			data, err := orqgraph.Canonical(result.Definition)
			if err != nil {
				return fmt.Errorf("validate imported graph: %w", err)
			}
			var readable bytes.Buffer
			if err := json.Indent(&readable, data, "", "  "); err != nil {
				return err
			}
			if err := writeOutput(output, append(readable.Bytes(), '\n')); err != nil {
				return err
			}
			hash, err := orqgraph.Hash(result.Definition)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Imported %s: %d nodes, graph %s\nGraph: %s\n", result.Definition.Name, len(result.Definition.Blocks), hash, output)
			return err
		},
	}
	cmd.Flags().StringVar(&output, "out", "", "output graph (default <input>.orq.json)")
	cmd.Flags().StringVar(&report, "report", "", "write the element mapping and compatibility report as JSON")
	return cmd
}

func distinctPaths(paths ...string) error {
	seen := map[string]bool{}
	for _, path := range paths {
		if path == "" {
			continue
		}
		absolute, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		if seen[absolute] {
			return fmt.Errorf("input, output and report must use different files")
		}
		seen[absolute] = true
	}
	return nil
}

func writeOutput(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func isGraphSource(path string) bool {
	path = strings.ToLower(path)
	return strings.HasSuffix(path, ".orq.json") || strings.HasSuffix(path, ".bpmn") || strings.HasSuffix(path, ".bpmn2")
}

func readGraph(path string) (orqgraph.WorkflowDefinition, error) {
	source, err := os.ReadFile(path)
	if err != nil {
		return orqgraph.WorkflowDefinition{}, err
	}
	if strings.HasSuffix(strings.ToLower(path), ".orq.json") {
		return orqgraph.Parse(source)
	}
	result, err := orqbpmn.Import(source)
	if err != nil {
		return orqgraph.WorkflowDefinition{}, err
	}
	if err := orqgraph.Validate(result.Definition); err != nil {
		return orqgraph.WorkflowDefinition{}, err
	}
	return result.Definition, nil
}
