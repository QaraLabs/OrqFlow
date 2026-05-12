// Package main provides the orqflow command.
package main

import (
	"log"

	"github.com/QaraLabs/OrqFlow/apps/backend"
)

func main() {
	const fn = "cmd.orqflow.main"

	if err := backend.Execute(); err != nil {
		log.Fatalf("%s: %v", fn, err)
	}
}
