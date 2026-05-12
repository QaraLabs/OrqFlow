// Package main provides the orqc command.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgen"
	"github.com/spf13/cobra"
)

func main() {
	if err := newRootCommand().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newRootCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "orqc",
		Short: "Compile Orq Contract files",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newCheckCommand(), newCompatibilityCommand(), newGenerateCommand())
	return cmd
}

func newCheckCommand() *cobra.Command {
	var input string
	cmd := &cobra.Command{
		Use:   "check [workflow.orq]",
		Short: "Validate an .orq contract",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resolvedInput, err := resolveOrqcCheckInput(cmd, args, input)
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
			fmt.Fprintf(cmd.OutOrStdout(), "contract %s is valid\n", doc.Package)
			return nil
		},
	}
	cmd.Flags().StringVar(&input, "in", "", "path to .orq contract")
	return cmd
}

func newGenerateCommand() *cobra.Command {
	var input string
	var out string
	cmd := &cobra.Command{
		Use:   "generate [workflow.orq] [outdir]",
		Short: "Generate Go SDK and server code from an .orq contract",
		Args:  cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			resolvedInput, resolvedOut, err := resolveOrqcGenerateInputs(cmd, args, input, out)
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
			fmt.Fprintf(cmd.OutOrStdout(), "generated Go contract code in %s\n", resolvedOut)
			return nil
		},
	}
	cmd.Flags().StringVar(&input, "in", "", "path to .orq contract")
	cmd.Flags().StringVar(&out, "out", "", "directory for generated Go packages")
	return cmd
}

func newCompatibilityCommand() *cobra.Command {
	var oldPath string
	var newPath string
	cmd := &cobra.Command{
		Use:     "compatibility <old.orq> <new.orq>",
		Aliases: []string{"compat"},
		Short:   "Check backward compatibility between two .orq contracts",
		Args:    cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			resolvedOldPath, resolvedNewPath, err := resolveOrqcCompatibilityInputs(cmd, args, oldPath, newPath)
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
			fmt.Fprintf(cmd.OutOrStdout(), "contract %s is backward compatible with %s\n", resolvedNewPath, resolvedOldPath)
			return nil
		},
	}
	cmd.Flags().StringVar(&oldPath, "old", "", "path to baseline .orq contract")
	cmd.Flags().StringVar(&newPath, "new", "", "path to evolved .orq contract")
	return cmd
}

func resolveOrqcCheckInput(cmd *cobra.Command, args []string, flagValue string) (string, error) {
	if len(args) > 0 && cmd.Flags().Changed("in") {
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

func resolveOrqcGenerateInputs(cmd *cobra.Command, args []string, inputFlag string, outFlag string) (string, string, error) {
	if len(args) > 0 && cmd.Flags().Changed("in") {
		return "", "", fmt.Errorf("provide input workflow either as positional workflow.orq or --in, not both")
	}
	if len(args) > 1 && cmd.Flags().Changed("out") {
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

func resolveOrqcCompatibilityInputs(cmd *cobra.Command, args []string, oldFlag string, newFlag string) (string, string, error) {
	if len(args) > 0 && cmd.Flags().Changed("old") {
		return "", "", fmt.Errorf("provide old workflow either as positional old.orq or --old, not both")
	}
	if len(args) > 1 && cmd.Flags().Changed("new") {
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
