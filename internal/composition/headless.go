//go:build collector_headless

package composition

import "infradesktop/internal/modules/cfgbackup"

func configurationFiles() cfgbackup.FileWriter { return nil }
