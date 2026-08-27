// Package backend exposes the OrqFlow backend entrypoint.
package backend

import (
	"context"
	"os"

	internalcmd "github.com/QaraLabs/OrqFlow/apps/backend/internal/cmd"
)

func Execute() error {
	return internalcmd.Execute(context.Background(), os.Args[1:], os.Stdout, os.Stderr)
}
