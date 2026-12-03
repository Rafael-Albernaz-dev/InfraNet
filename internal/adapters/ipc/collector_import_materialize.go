package ipc

import (
	"errors"
	"os"
	"path/filepath"
)

func (im *collectorImport) close() error {
	clear(im.cipher.key[:])
	return os.RemoveAll(im.dir)
}

func materializeCollectorImport(root string, im *collectorImport) (string, error) {
	dir, err := os.MkdirTemp(root, "collector-import-")
	if err != nil {
		return "", err
	}
	if err := im.materializeFiles(dir); err != nil {
		return "", errors.Join(err, os.RemoveAll(dir))
	}
	return dir, nil
}

func (im *collectorImport) materializeFiles(dir string) error {
	if err := os.Mkdir(filepath.Join(dir, "companies"), 0700); err != nil {
		return err
	}
	for index, file := range im.files {
		name := filepath.Join(dir, file.Name)
		if err := im.materializeFile(name, index, file.Size); err != nil {
			return err
		}
	}
	return nil
}

func (im *collectorImport) materializeFile(name string, index int, size int64) error {
	out, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	for offset := int64(0); offset < size; offset += CollectorChunkBytes {
		chunk, err := im.cipher.decryptChunk(im.dir, index, offset, min(CollectorChunkBytes, size-offset))
		if err == nil {
			// ignored: an incomplete file write reports an error.
			_, err = out.Write(chunk)
		}
		clear(chunk)
		if err != nil {
			return errors.Join(err, out.Close())
		}
	}
	return errors.Join(out.Sync(), out.Close())
}
