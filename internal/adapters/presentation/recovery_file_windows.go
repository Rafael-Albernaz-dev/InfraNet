//go:build windows

package presentation

import (
	"errors"
	"os"
	"path/filepath"
)

func writeRecovery(path, code string) string {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Ext(path) != ".txt" {
		return "SAVE_INVALID_DESTINATION"
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return "SAVE_EXISTS"
	}
	if err != nil {
		return "SAVE_UNAVAILABLE"
	}
	defer f.Close()
	// ignored: WriteString reports short writes as errors; only error is needed.
	if _, err := f.WriteString(code + "\n\nCódigo de recuperação InfraNet. Guarde offline em local seguro.\n"); err != nil {
		return "SAVE_UNAVAILABLE"
	}
	if err := f.Sync(); err != nil {
		return "SAVE_UNAVAILABLE"
	}
	return "OK"
}
