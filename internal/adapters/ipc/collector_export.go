package ipc

import (
	"context"
	"path/filepath"
	"time"

	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/foundation"
)

func (t *collectorTransfer) exportRequest(ctx context.Context, owner string, q Request) (CollectorResult, foundation.Code) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.expireExport(time.Now())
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
		t.export = nil
		if err := current.close(); err != nil {
			return CollectorResult{}, foundation.Unavailable
		}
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
		snapshot.Close()
		return CollectorResult{}, foundation.Invalid
	}
	cipher := newCollectorSnapshotCipher()
	for number, file := range files {
		if err := cipher.encryptFile(filepath.Join(snapshot.Directory, file.Name), snapshot.Directory, number); err != nil {
			clear(cipher.key[:])
			snapshot.Close()
			return CollectorResult{}, foundation.Unavailable
		}
	}
	keys := make([]storage.CollectorCompanyKey, len(snapshot.Keys))
	for i, key := range snapshot.Keys {
		key.Key = append([]byte(nil), key.Key...)
		keys[i] = key
	}
	t.export = &collectorExport{
		snapshot: snapshot, cipher: cipher, files: files, owner: owner, id: id, expires: time.Now().Add(collectorTransferTTL),
	}
	return CollectorResult{ID: id, Files: files, Keys: keys}, foundation.OK
}

func (ex *collectorExport) chunk(q *CollectorInput) (CollectorResult, foundation.Code) {
	if q.Number < 0 || q.Number >= len(ex.files) {
		return CollectorResult{}, foundation.Invalid
	}
	file := ex.files[q.Number]
	if q.Offset < 0 || q.Offset >= file.Size || q.Offset%CollectorChunkBytes != 0 {
		return CollectorResult{}, foundation.Invalid
	}
	size := min(CollectorChunkBytes, file.Size-q.Offset)
	out, err := ex.cipher.decryptChunk(ex.snapshot.Directory, q.Number, q.Offset, size)
	if err != nil {
		return CollectorResult{}, foundation.Unavailable
	}
	return CollectorResult{Chunk: out}, foundation.OK
}

func (ex *collectorExport) close() error {
	clear(ex.cipher.key[:])
	return ex.snapshot.Close()
}

func (t *collectorTransfer) expireExport(now time.Time) {
	if t.export != nil && !now.Before(t.export.expires) {
		t.export.close()
		t.export = nil
	}
}

func (t *collectorTransfer) expireExports(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			t.mu.Lock()
			if t.export != nil {
				t.export.close()
				t.export = nil
			}
			t.mu.Unlock()
			return
		case now := <-ticker.C:
			t.mu.Lock()
			t.expireExport(now)
			t.mu.Unlock()
		}
	}
}
