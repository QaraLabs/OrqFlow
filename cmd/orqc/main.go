// Package main provides the orqc command.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgen"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		printOrqcUsage(stdout)
		return nil
	}
	switch args[0] {
	case "help", "-h", "--help":
		printOrqcUsage(stdout)
		return nil
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "generate":
		return runGenerate(args[1:], stdout, stderr)
	case "compatibility", "compat":
		return runCompatibility(args[1:], stdout, stderr)
	default:
		return fmt.Errorf("unknown command %q\n\nRun 'orqc --help' for usage", args[0])
	}
}

func printOrqcUsage(w io.Writer) {
	fmt.Fprintln(w, `Compile Orq Contract files

Usage:
  orqc <command> [flags]

Commands:
  check          Validate an .orq contract
  generate       Generate Go contract code
  compatibility  Check backward compatibility`)
}

func runCheck(args []string, stdout, stderr io.Writer) error {
	flags := orqcFlagSet("check", "Usage: orqc check [workflow.orq] [--in workflow.orq]", stderr)
	input := flags.String("in", "", "path to .orq contract")
	help, err := parseOrqcFlags(flags, args)
	if err != nil || help {
		return err
	}
	if flags.NArg() > 1 {
		return fmt.Errorf("check accepts at most one workflow path")
	}
	resolvedInput, err := resolveOrqcCheckInput(flags.Args(), *input, orqcFlagChanged(flags, "in"))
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
	fmt.Fprintf(stdout, "contract %s is valid\n", doc.Package)
	return nil
}

func runGenerate(args []string, stdout, stderr io.Writer) error {
	flags := orqcFlagSet("generate", "Usage: orqc generate [workflow.orq] [outdir] [flags]", stderr)
	input := flags.String("in", "", "path to .orq contract")
	out := flags.String("out", "", "directory for generated Go packages")
	help, err := parseOrqcFlags(flags, args)
	if err != nil || help {
		return err
	}
	if flags.NArg() > 2 {
		return fmt.Errorf("generate accepts at most a workflow path and output directory")
	}
	resolvedInput, resolvedOut, err := resolveOrqcGenerateInputs(flags.Args(), *input, *out, orqcFlagChanged(flags, "in"), orqcFlagChanged(flags, "out"))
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
	fmt.Fprintf(stdout, "generated Go contract code in %s\n", resolvedOut)
	return nil
}

func runCompatibility(args []string, stdout, stderr io.Writer) error {
	flags := orqcFlagSet("compatibility", "Usage: orqc compatibility <old.orq> <new.orq> [flags]", stderr)
	oldPath := flags.String("old", "", "path to baseline .orq contract")
	newPath := flags.String("new", "", "path to evolved .orq contract")
	help, err := parseOrqcFlags(flags, args)
	if err != nil || help {
		return err
	}
	if flags.NArg() > 2 {
		return fmt.Errorf("compatibility accepts at most two workflow paths")
	}
	resolvedOldPath, resolvedNewPath, err := resolveOrqcCompatibilityInputs(flags.Args(), *oldPath, *newPath, orqcFlagChanged(flags, "old"), orqcFlagChanged(flags, "new"))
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
	fmt.Fprintf(stdout, "contract %s is backward compatible with %s\n", resolvedNewPath, resolvedOldPath)
	return nil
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

func orqcFlagSet(name, usage string, stderr io.Writer) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintln(stderr, usage)
		flags.PrintDefaults()
	}
	return flags
}

func parseOrqcFlags(flags *flag.FlagSet, args []string) (bool, error) {
	options := make([]string, 0, len(args))
	positionals := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positionals = append(positionals, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positionals = append(positionals, arg)
			continue
		}
		options = append(options, arg)
		name := strings.TrimLeft(arg, "-")
		if before, _, ok := strings.Cut(name, "="); ok {
			name = before
			continue
		}
		option := flags.Lookup(name)
		if option == nil {
			continue
		}
		if boolOption, ok := option.Value.(interface{ IsBoolFlag() bool }); ok && boolOption.IsBoolFlag() {
			continue
		}
		if i+1 < len(args) {
			i++
			options = append(options, args[i])
		}
	}
	err := flags.Parse(append(options, positionals...))
	if errors.Is(err, flag.ErrHelp) {
		return true, nil
	}
	return false, err
}

func orqcFlagChanged(flags *flag.FlagSet, name string) bool {
	changed := false
	flags.Visit(func(option *flag.Flag) {
		changed = changed || option.Name == name
	})
	return changed
}
