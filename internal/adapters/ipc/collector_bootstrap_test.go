package ipc

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/adapters/storage"
)

func TestEmptyCollectorRejectsExpiredBootstrap(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	store, err := storage.OpenCollector(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	id := strings.Repeat("b", 64)
	relay := collectorRelay{
		bootstrap: collectorBootstrap{id: id, expires: time.Now().Add(time.Minute)},
		transfer:  &collectorTransfer{store: store},
	}
	ctx := context.Background()
	if !relay.bootstrapAllowed(ctx, id) {
		t.Fatal("valid bootstrap on empty collector was refused")
	}
	relay.bootstrap.expires = time.Now().Add(-time.Second)
	if relay.bootstrapAllowed(ctx, id) {
		t.Fatal("expired bootstrap opened an empty collector")
	}
}
