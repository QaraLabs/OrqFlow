package main

import (
	"log"

	"github.com/QaraLabs/OrqFlow/apps/backend"
)

func main() {
	if err := backend.Execute(); err != nil {
		log.Fatal(err)
	}
}
