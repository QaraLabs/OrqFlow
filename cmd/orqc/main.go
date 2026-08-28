// Package main provides the orqc command.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgen"
	"github.com/spf13/cobra"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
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
	cmd.AddCommand(newCheckCommand(), newGenerateCommand(), newCompatibilityCommand())
	return cmd
}

func newCheckCommand() *cobra.Command {
	var input string
	cmd := &cobra.Command{
		Use:   "check [workflow.orq]",
		Short: "Validate an .orq contract",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resolvedInput, err := resolveOrqcCheckInput(args, input, cmd.Flags().Changed("in"))
			if err != nil {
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
	var input, out string
	cmd := &cobra.Command{
		Use:   "generate [workflow.orq] [outdir]",
		Short: "Generate Go contract code",
		Args:  cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			resolvedInput, resolvedOut, err := resolveOrqcGenerateInputs(args, input, out, cmd.Flags().Changed("in"), cmd.Flags().Changed("out"))
			if err != nil {
				return err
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
