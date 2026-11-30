package ipc

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/foundation"
)

func (t *collectorTransfer) exportRequest(ctx context.Context, owner string, q Request) (CollectorResult, foundation.Code) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.export != nil && !time.Now().Before(t.export.expires) {
		t.export.snapshot.ClearKeys()
		t.export = nil
	}
	if q.Op == "collector.export-start" {
		if t.export != nil {
			return CollectorResult{}, foundation.Busy
		}
		profile := ""
		if q.Collector.SelectedOnly {
			profile = q.Profile
			if profile == "" {
				return CollectorResult{}, foundation.Invalid
			}
		}
		return t.startExport(ctx, owner, profile)
	}
	current := t.export
	if current == nil || current.owner != owner || current.id != q.Collector.ID {
		return CollectorResult{}, foundation.Denied
	}
	if q.Op == "collector.export-finish" {
		current.snapshot.ClearKeys()
		t.export = nil
		return CollectorResult{}, foundation.OK
	}
	return current.chunk(q.Collector)
}

func (t *collectorTransfer) startExport(ctx context.Context, owner, profile string) (CollectorResult, foundation.Code) {
	id, err := RandomID()
	if err != nil {
		return CollectorResult{}, foundation.Unavailable
	}
	snapshot, err := t.store.CollectorCompanySnapshot(ctx, t.vault, profile)
	if err != nil {
		return CollectorResult{}, foundation.Unavailable
	}
	defer snapshot.ClearKeys()
	files, err := collectorFiles(snapshot)
	if err != nil || !validCollectorFiles(files) {
		return CollectorResult{}, foundation.Invalid
	}
	keys := make([]storage.CollectorCompanyKey, len(snapshot.Keys))
	for i, key := range snapshot.Keys {
		key.Key = append([]byte(nil), key.Key...)
		keys[i] = key
	}
	t.export = &collectorExport{snapshot: snapshot, files: files, owner: owner, id: id, expires: time.Now().Add(collectorTransferTTL)}
	return CollectorResult{ID: id, Files: files, Keys: keys}, foundation.OK
}

func (ex *collectorExport) chunk(q *CollectorInput) (CollectorResult, foundation.Code) {
	if q.Number < 0 || q.Number >= len(ex.files) {
		return CollectorResult{}, foundation.Invalid
	}
	file := ex.files[q.Number]
	if q.Offset < 0 || q.Offset >= file.Size {
		return CollectorResult{}, foundation.Invalid
	}
	f, err := os.Open(filepath.Join(ex.snapshot.Directory, file.Name))
	if err != nil {
		return CollectorResult{}, foundation.Unavailable
	}
	defer f.Close()
	out := make([]byte, min(CollectorChunkBytes, file.Size-q.Offset))
	n, err := f.ReadAt(out, q.Offset)
	if (err != nil && !errors.Is(err, io.EOF)) || n != len(out) {
		return CollectorResult{}, foundation.Unavailable
	}
	return CollectorResult{Chunk: out}, foundation.OK
}
