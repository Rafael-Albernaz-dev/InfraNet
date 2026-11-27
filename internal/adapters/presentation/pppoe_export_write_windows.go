//go:build windows

package presentation

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
)

type ppFileOps struct {
	maximum int
}

func writePPExport(
	path string, produce func(io.Writer) string, publish func(func() string) string, ops ppFileOps,
) string {
	return writePPExportFile(path, ".json", produce, publish, ops)
}

func writePPExportFile(
	path, extension string,
	produce func(io.Writer) string,
	publish func(func() string) string,
	ops ppFileOps,
) string {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Ext(path) != extension {
		return "EXPORT_INVALID_DESTINATION"
	}
	var buf bytes.Buffer
	if c := produce(&ppLimitWriter{w: &buf, maximum: ops.maximum}); c != "OK" {
		return c
	}
	return publish(func() string {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if errors.Is(err, os.ErrExist) {
			return "EXPORT_EXISTS"
		}
		if err != nil {
			return "EXPORT_UNAVAILABLE"
		}
		// ignored: Write reports short writes as errors; only error is needed.
		_, werr := f.Write(buf.Bytes())
		serr := f.Sync()
		cerr := f.Close()
		if werr != nil || serr != nil || cerr != nil {
			// ignored: best-effort cleanup of failed export file.
			_ = os.Remove(path)
			return "EXPORT_UNAVAILABLE"
		}
		return "OK"
	})
}
