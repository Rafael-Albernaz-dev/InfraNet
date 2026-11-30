//go:build !collector_headless

package composition

import (
	"os"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/adapters/presentation"
	"infradesktop/internal/modules/cfgbackup"
)

func Desktop() *presentation.App {
	dir, uid := ClientStatePath(), uint32(os.Getuid())
	client := ipc.NewAccountClient(RuntimePath(), dir, uid)
	return presentation.NewCollectorDesktop(client, dir, uid)
}

func configurationFiles() cfgbackup.FileWriter { return presentation.ConfigFiles{} }
