// Package cmd defines the OrqFlow backend CLI commands.
package cmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

func Execute(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		printUsage(stdout)
		return nil
	}
	switch args[0] {
	case "help", "-h", "--help":
		printUsage(stdout)
		return nil
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "serve":
		return runServe(ctx, args[1:], stderr)
	case "validate":
		return runValidate(args[1:], stdout, stderr)
	case "deploy":
		return runDeploy(ctx, args[1:], stdout, stderr)
	default:
		return fmt.Errorf("unknown command %q\n\nRun 'orqflow --help' for usage", args[0])
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, `OrqFlow local workflow platform

Usage:
  orqflow <command> [flags]

Commands:
  init      Create local OrqFlow runtime files
  serve     Run the backend runtime
  validate  Validate a workflow .orq file
  deploy    Deploy one or more committed .orq workflows`)
}

func newFlagSet(name, usage string, stderr io.Writer) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintln(stderr, usage)
		flags.PrintDefaults()
	}
	return flags
}

func parseFlags(flags *flag.FlagSet, args []string) (bool, error) {
	// flag stops at the first positional argument. Move options in front so
	// common forms such as `deploy workflow.orq --local` still work.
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

func flagChanged(flags *flag.FlagSet, name string) bool {
	changed := false
	flags.Visit(func(option *flag.Flag) {
		changed = changed || option.Name == name
	})
	return changed
}
