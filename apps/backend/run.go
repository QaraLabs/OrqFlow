package backend

import internalcmd "github.com/QaraLabs/OrqFlow/apps/backend/internal/cmd"

func Execute() error {
	return internalcmd.NewRootCommand().Execute()
}
