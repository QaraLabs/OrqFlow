// Package main provides the orqc command.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgen"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
	"github.com/spf13/cobra"
)

func main() {
	runAndExit(os.Args[1:], os.Stdout, os.Stderr, os.Exit)
}

func runAndExit(args []string, stdout, stderr io.Writer, exit func(int)) {
	if err := run(args, stdout, stderr); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	return executeOrqcCommand(newRootCommand(), args, stdout, stderr)
}

func newRootCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "orqc",
		Short:         "Compile Orq Contract files",
		Args:          cobra.NoArgs,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newCheckCommand(), newGenerateCommand(), newCompatibilityCommand(), newDiffCommand(), newImportBPMNCommand())
	return cmd
}

func newDiffCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "diff <before.orq.json> <after.orq.json>",
		Short: "Compare executable and presentation changes between native graphs",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !isGraphSource(args[0]) || !isGraphSource(args[1]) {
				return fmt.Errorf("diff currently accepts native .orq.json graph files")
			}
			before, err := readGraph(args[0])
			if err != nil {
				return fmt.Errorf("read before graph: %w", err)
			}
			after, err := readGraph(args[1])
			if err != nil {
				return fmt.Errorf("read after graph: %w", err)
			}
			result, err := orqgraph.Compare(before, after)
			if err != nil {
				return err
			}
			encoder := json.NewEncoder(cmd.OutOrStdout())
			encoder.SetIndent("", "  ")
			return encoder.Encode(result)
		},
	}
}

func newCheckCommand() *cobra.Command {
	var input string
	cmd := &cobra.Command{
		Use:   "check [workflow.orq]",
		Short: "Validate an .orq contract, explicit graph, or BPMN process",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resolvedInput, err := resolveOrqcCheckInput(args, input, cmd.Flags().Changed("in"))
			if err != nil {
				return err
			}
			if isGraphSource(resolvedInput) {
				graph, err := readGraph(resolvedInput)
				if err != nil {
					return err
				}
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "graph %s is valid (%d nodes)\n", graph.Name, len(graph.Blocks))
				return err
			}
			doc, _, err := orqcontract.ResolveFile(resolvedInput)
			if err != nil {
				return err
			}
			if err := orqcontract.Validate(doc); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "contract %s is valid\n", doc.Package)
			return err
		},
	}
	cmd.Flags().StringVar(&input, "in", "", "path to .orq contract")
	return cmd
}

func newGenerateCommand() *cobra.Command {
	var input, out, packageName, bindingsPath string
	cmd := &cobra.Command{
		Use:   "generate [workflow.orq] [outdir]",
		Short: "Generate Go contract code",
		Args:  cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			resolvedInput, resolvedOut, err := resolveOrqcGenerateInputs(args, input, out, cmd.Flags().Changed("in"), cmd.Flags().Changed("out"))
			if err != nil {
				return err
			}
			if isGraphSource(resolvedInput) {
				if cmd.Flags().Changed("bindings") && !strings.HasSuffix(strings.ToLower(resolvedInput), ".orq.json") {
					return fmt.Errorf("--bindings is supported only for native .orq.json graphs")
				}
				graph, err := readGraph(resolvedInput)
				if err != nil {
					return err
				}
				var bindings *orqgen.GraphBindings
				if bindingsPath != "" {
					raw, err := os.ReadFile(bindingsPath)
					if err != nil {
						return fmt.Errorf("read bindings: %w", err)
					}
					decoder := json.NewDecoder(strings.NewReader(string(raw)))
					decoder.DisallowUnknownFields()
					var parsed orqgen.GraphBindings
					if err := decoder.Decode(&parsed); err != nil {
						return fmt.Errorf("decode bindings: %w", err)
					}
					if err := decoder.Decode(new(any)); err != io.EOF {
						return fmt.Errorf("decode bindings: expected one JSON value")
					}
					bindings = &parsed
				} else if cmd.Flags().Changed("bindings") {
					return fmt.Errorf("--bindings requires a JSON file path")
				}
				if bindings != nil {
					err = orqgen.GenerateGraphGoWithBindings(graph, orqgen.Options{OutDir: resolvedOut, Package: packageName}, bindings)
				} else {
					err = orqgen.GenerateGraphGo(graph, orqgen.Options{OutDir: resolvedOut, Package: packageName})
				}
				if err != nil {
					return err
				}
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "generated Go graph workers in %s\n", resolvedOut)
				return err
			}
			if cmd.Flags().Changed("bindings") {
				return fmt.Errorf("--bindings is supported only for native graph inputs")
			}
			doc, _, err := orqcontract.ResolveFile(resolvedInput)
			if err != nil {
				return err
			}
			if err := orqgen.GenerateGo(doc, orqgen.Options{OutDir: resolvedOut}); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "generated Go contract code in %s\n", resolvedOut)
			return err
		},
	}
	cmd.Flags().StringVar(&input, "in", "", "path to .orq contract")
	cmd.Flags().StringVar(&out, "out", "", "directory for generated Go packages")
	cmd.Flags().StringVar(&packageName, "package", "workflow", "Go package name for graph bindings")
	cmd.Flags().StringVar(&bindingsPath, "bindings", "", "JSON file with explicit Go types for native graph bindings")
	return cmd
}

func newCompatibilityCommand() *cobra.Command {
	var oldPath, newPath string
	cmd := &cobra.Command{
		Use:     "compatibility <old.orq> <new.orq>",
		Aliases: []string{"compat"},
		Short:   "Check backward compatibility",
		Args:    cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			resolvedOldPath, resolvedNewPath, err := resolveOrqcCompatibilityInputs(args, oldPath, newPath, cmd.Flags().Changed("old"), cmd.Flags().Changed("new"))
			if err != nil {
				return err
			}
			oldDoc, _, err := orqcontract.ResolveFile(resolvedOldPath)
			if err != nil {
				return fmt.Errorf("parse old contract: %w", err)
			}
			if err := orqcontract.Validate(oldDoc); err != nil {
				return fmt.Errorf("validate old contract: %w", err)
			}
			newDoc, _, err := orqcontract.ResolveFile(resolvedNewPath)
			if err != nil {
				return fmt.Errorf("parse new contract: %w", err)
			}
			if err := orqcontract.Validate(newDoc); err != nil {
				return fmt.Errorf("validate new contract: %w", err)
			}
			if err := orqcontract.CheckCompatibility(oldDoc, newDoc); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "contract %s is backward compatible with %s\n", resolvedNewPath, resolvedOldPath)
			return err
		},
	}
	cmd.Flags().StringVar(&oldPath, "old", "", "path to baseline .orq contract")
	cmd.Flags().StringVar(&newPath, "new", "", "path to evolved .orq contract")
	return cmd
}

func runCheck(args []string, stdout, stderr io.Writer) error {
	return executeOrqcCommand(newCheckCommand(), args, stdout, stderr)
}

func runCompatibility(args []string, stdout, stderr io.Writer) error {
	return executeOrqcCommand(newCompatibilityCommand(), args, stdout, stderr)
}

func resolveOrqcCheckInput(args []string, flagValue string, inputFlagChanged bool) (string, error) {
	if len(args) > 0 && inputFlagChanged {
		return "", fmt.Errorf("provide workflow path either as positional workflow.orq or --in, not both")
	}
	if len(args) > 0 {
		return args[0], nil
	}
	if flagValue != "" {
		return flagValue, nil
	}
	return "", fmt.Errorf("workflow path is required: pass workflow.orq or --in")
}

func resolveOrqcGenerateInputs(args []string, inputFlag, outFlag string, inputFlagChanged, outFlagChanged bool) (string, string, error) {
	if len(args) > 0 && inputFlagChanged {
		return "", "", fmt.Errorf("provide input workflow either as positional workflow.orq or --in, not both")
	}
	if len(args) > 1 && outFlagChanged {
		return "", "", fmt.Errorf("provide output directory either as positional outdir or --out, not both")
	}

	input := inputFlag
	if len(args) > 0 {
		input = args[0]
	}
	if input == "" {
		return "", "", fmt.Errorf("workflow path is required: pass workflow.orq or --in")
	}

	out := outFlag
	if len(args) > 1 {
		out = args[1]
	}
	if out == "" {
		out = filepath.Join(filepath.Dir(input), "gen")
	}
	return input, out, nil
}

func resolveOrqcCompatibilityInputs(args []string, oldFlag, newFlag string, oldFlagChanged, newFlagChanged bool) (string, string, error) {
	if len(args) > 0 && oldFlagChanged {
		return "", "", fmt.Errorf("provide old workflow either as positional old.orq or --old, not both")
	}
	if len(args) > 1 && newFlagChanged {
		return "", "", fmt.Errorf("provide new workflow either as positional new.orq or --new, not both")
	}

	oldPath := oldFlag
	if len(args) > 0 {
		oldPath = args[0]
	}
	if oldPath == "" {
		return "", "", fmt.Errorf("old workflow path is required: pass old.orq or --old")
	}

	newPath := newFlag
	if len(args) > 1 {
		newPath = args[1]
	}
	if newPath == "" {
		return "", "", fmt.Errorf("new workflow path is required: pass new.orq or --new")
	}
	return oldPath, newPath, nil
}

func executeOrqcCommand(cmd *cobra.Command, args []string, stdout, stderr io.Writer) error {
	if args == nil {
		args = []string{}
	}
	cmd.SetArgs(args)
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	return cmd.Execute()
}
