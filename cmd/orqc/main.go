package main

import (
	"fmt"
	"os"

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
	}
	cmd.AddCommand(newCheckCommand(), newCompatibilityCommand(), newGenerateCommand())
	return cmd
}

func newCheckCommand() *cobra.Command {
	var input string
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Validate an .orq contract",
		RunE: func(_ *cobra.Command, _ []string) error {
			doc, _, err := orqcontract.ResolveFile(input)
			if err != nil {
				return err
			}
			if err := orqcontract.Validate(doc); err != nil {
				return err
			}
			fmt.Printf("contract %s is valid\n", doc.Package)
			return nil
		},
	}
	cmd.Flags().StringVar(&input, "in", "", "path to .orq contract")
	cobra.CheckErr(cmd.MarkFlagRequired("in"))
	return cmd
}

func newGenerateCommand() *cobra.Command {
	var input string
	var out string
	cmd := &cobra.Command{
		Use:   "generate",
		Short: "Generate Go SDK and server code from an .orq contract",
		RunE: func(_ *cobra.Command, _ []string) error {
			doc, _, err := orqcontract.ResolveFile(input)
			if err != nil {
				return err
			}
			if err := orqgen.GenerateGo(doc, orqgen.Options{OutDir: out}); err != nil {
				return err
			}
			fmt.Printf("generated Go contract code in %s\n", out)
			return nil
		},
	}
	cmd.Flags().StringVar(&input, "in", "", "path to .orq contract")
	cmd.Flags().StringVar(&out, "out", "", "directory for generated Go packages")
	cobra.CheckErr(cmd.MarkFlagRequired("in"))
	cobra.CheckErr(cmd.MarkFlagRequired("out"))
	return cmd
}

func newCompatibilityCommand() *cobra.Command {
	var oldPath string
	var newPath string
	cmd := &cobra.Command{
		Use:     "compatibility",
		Aliases: []string{"compat"},
		Short:   "Check backward compatibility between two .orq contracts",
		RunE: func(_ *cobra.Command, _ []string) error {
			oldDoc, _, err := orqcontract.ResolveFile(oldPath)
			if err != nil {
				return fmt.Errorf("parse old contract: %w", err)
			}
			if err := orqcontract.Validate(oldDoc); err != nil {
				return fmt.Errorf("validate old contract: %w", err)
			}
			newDoc, _, err := orqcontract.ResolveFile(newPath)
			if err != nil {
				return fmt.Errorf("parse new contract: %w", err)
			}
			if err := orqcontract.Validate(newDoc); err != nil {
				return fmt.Errorf("validate new contract: %w", err)
			}
			if err := orqcontract.CheckCompatibility(oldDoc, newDoc); err != nil {
				return err
			}
			fmt.Printf("contract %s is backward compatible with %s\n", newPath, oldPath)
			return nil
		},
	}
	cmd.Flags().StringVar(&oldPath, "old", "", "path to baseline .orq contract")
	cmd.Flags().StringVar(&newPath, "new", "", "path to evolved .orq contract")
	cobra.CheckErr(cmd.MarkFlagRequired("old"))
	cobra.CheckErr(cmd.MarkFlagRequired("new"))
	return cmd
}
