package ipc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/foundation"
)

func (t *collectorTransfer) importRequest(
	ctx context.Context, owner string, q Request, machine access.Machine,
) (CollectorResult, foundation.Code) {
	t.mu.Lock()
	defer t.mu.Unlock()
	in := q.Collector
	if q.Op == "collector.import-start" {
		if t.incoming != nil {
			return CollectorResult{}, foundation.Busy
		}
		return t.startImport(ctx, in.Files, owner)
	}
	current := t.incoming
	if current == nil || current.owner != owner || current.id != in.ID {
		return CollectorResult{}, foundation.Denied
	}
	if q.Op == "collector.import-chunk" {
		return CollectorResult{}, current.appendChunk(in)
	}
	if current.number != len(current.files) || !validCollectorKeys(in) {
		return CollectorResult{}, foundation.Invalid
	}
	defer clearTransferKeys(in)
	if err := t.store.PromoteCollector(ctx, current.dir, t.vault, in.Keys, machine); err != nil {
		return CollectorResult{}, foundation.Unavailable
	}
	t.incoming = nil
	return CollectorResult{}, foundation.OK
}

func (t *collectorTransfer) startImport(ctx context.Context, files []CollectorFile, owner string) (CollectorResult, foundation.Code) {
	if !validCollectorFiles(files) {
		return CollectorResult{}, foundation.Invalid
	}
	if err := t.store.BackupEmptyCollector(ctx); err != nil {
		return CollectorResult{}, foundation.Unavailable
	}
	id, err := RandomID()
	if err != nil {
		return CollectorResult{}, foundation.Unavailable
	}
	dir, err := os.MkdirTemp(t.root, "collector-import-")
	if err != nil {
		return CollectorResult{}, foundation.Unavailable
	}
	if err = os.Mkdir(filepath.Join(dir, "companies"), 0700); err != nil {
		os.Remove(dir)
		return CollectorResult{}, foundation.Unavailable
	}
	t.incoming = &collectorImport{dir: dir, id: id, owner: owner, files: files}
	return CollectorResult{ID: id}, foundation.OK
}

func (im *collectorImport) appendChunk(in *CollectorInput) foundation.Code {
	if im.number >= len(im.files) || im.number != in.Number || im.offset != in.Offset {
		return foundation.Invalid
	}
	file := im.files[im.number]
	length := int64(len(in.Chunk))
	if length == 0 || length > CollectorChunkBytes || length > file.Size-im.offset {
		return foundation.Invalid
	}
	path := filepath.Join(im.dir, file.Name)
	if err := appendCollectorFile(path, in.Chunk, im.offset); err != nil {
		return foundation.Unavailable
	}
	im.offset += length
	if im.offset == file.Size {
		im.number++
		im.offset = 0
	}
	return foundation.OK
}

func appendCollectorFile(path string, chunk []byte, offset int64) error {
	flags := os.O_WRONLY
	if offset == 0 {
		flags |= os.O_CREATE | os.O_EXCL
	}
	f, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return err
	}
	// ignored: os.File.WriteAt returns an error for incomplete writes.
	_, err = f.WriteAt(chunk, offset)
	return errors.Join(err, f.Sync(), f.Close())
}

func (t *collectorTransfer) abortOwner(owner string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.incoming != nil && t.incoming.owner == owner {
		// ignored: a failed transfer is never published even if cleanup cannot delete staging.
		_ = os.RemoveAll(t.incoming.dir)
		t.incoming = nil
	}
}

func validCollectorFiles(files []CollectorFile) bool {
	if len(files) == 0 || len(files) > 101 || files[0].Name != "infradesktop.db" {
		return false
	}
	var total int64
	seen := make(map[string]bool, len(files))
	for index, f := range files {
		if seen[f.Name] || f.Size <= 0 || f.Size > collectorTransferLimit-total ||
			(index > 0 && !validCollectorCompanyFile(f.Name)) {
			return false
		}
		seen[f.Name] = true
		total += f.Size
	}
	return true
}

func validCollectorCompanyFile(name string) bool {
	id, ok := strings.CutPrefix(name, "companies/")
	id, suffix := strings.CutSuffix(id, ".db")
	return ok && suffix && access.ValidCompanyID(id)
}

func validCollectorKeys(in *CollectorInput) bool {
	if len(in.Keys) > 100 {
		return false
	}
	for _, key := range in.Keys {
		if !access.ValidCompanyID(key.Company) || len(key.KeyID) != 32 || len(key.Key) != 32 {
			return false
		}
	}
	return true
}

func clearTransferKeys(in *CollectorInput) {
	for i := range in.Keys {
		clear(in.Keys[i].Key)
	}
}
