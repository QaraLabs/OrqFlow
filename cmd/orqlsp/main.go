// Package main provides the orqlsp command.
package main

import (
	"fmt"
	"os"

	"github.com/QaraLabs/OrqFlow/packages/go/orqlsp"
)

func main() {
	if err := orqlsp.NewServer(os.Stdin, os.Stdout).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
