package ipc

import (
	"context"
	"errors"
	"os"
	"time"

	"infradesktop/internal/modules/foundation"
)

func (c *AccountClient) MigrateCollectorGrant(oldDir string) error {
	c.flow.Lock()
	defer c.flow.Unlock()
	token, err := readPrivateToken(oldDir, c.transport.uid)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return c.saveGrant(token)
}

// ForgetDesktopSession removes this computer's remembered access without opening a relay.
func (c *AccountClient) ForgetDesktopSession() error {
	c.flow.Lock()
	defer c.flow.Unlock()
	c.accountState().cancel()
	defer c.publishAccountState()
	c.session, c.relayGrant, c.profile, c.activation = "", "", "", ""
	return c.removeGrant()
}

func (c *AccountClient) CloseCollectorRelay() {
	if relay := c.transport.relay; relay != nil {
		relay.close()
	}
}

func (c *collectorClient) close() {
	for _, lane := range c.lanes {
		lane.close()
	}
}

func ImportCollector(ctx context.Context, local, remote *AccountClient) Response {
	return importCollector(ctx, local, remote, CollectorInput{})
}

func ImportCollectorCompany(ctx context.Context, local, remote *AccountClient) Response {
	return importCollector(ctx, local, remote, CollectorInput{SelectedOnly: true})
}

func importCollector(ctx context.Context, local, remote *AccountClient, input CollectorInput) Response {
	source := local.Call(ctx, Request{Op: "collector.export-start", Collector: &input})
	if source.Code != foundation.OK || source.Data == nil || source.Data.Collector == nil {
		return source
	}
	snapshot := source.Data.Collector
	defer func() {
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		local.Call(finishCtx, Request{Op: "collector.export-finish", Collector: &CollectorInput{ID: snapshot.ID}})
	}()
	keys := &CollectorInput{Keys: snapshot.Keys}
	defer clearTransferKeys(keys)
	start := remote.Call(ctx, Request{Op: "collector.import-start", Collector: &CollectorInput{Files: snapshot.Files}})
	if start.Code != foundation.OK || start.Data == nil || start.Data.Collector == nil {
		return start
	}
	keys.ID = start.Data.Collector.ID
	for number, f := range snapshot.Files {
		if code := transferCollectorFile(ctx, local, remote, collectorCopyFile{
			Number: number, Size: f.Size, Source: snapshot.ID, Destination: keys.ID,
		}); code != foundation.OK {
			remote.CloseCollectorRelay()
			return Response{Code: code}
		}
	}
	return remote.Call(ctx, Request{Op: "collector.import-finish", Collector: keys})
}

type collectorCopyFile struct {
	Source, Destination string
	Number              int
	Size                int64
}

func transferCollectorFile(ctx context.Context, local, remote *AccountClient, file collectorCopyFile) foundation.Code {
	for offset := int64(0); offset < file.Size; {
		pos := CollectorInput{ID: file.Source, Number: file.Number, Offset: offset}
		out := local.Call(ctx, Request{Op: "collector.export-chunk", Collector: &pos})
		if out.Code != foundation.OK {
			return out.Code
		}
		if out.Data == nil || out.Data.Collector == nil || len(out.Data.Collector.Chunk) == 0 {
			return foundation.Unavailable
		}
		pos.ID, pos.Chunk = file.Destination, out.Data.Collector.Chunk
		in := remote.Call(ctx, Request{Op: "collector.import-chunk", Collector: &pos})
		bytesSent := len(pos.Chunk)
		clear(pos.Chunk)
		if in.Code != foundation.OK {
			return in.Code
		}
		offset += int64(bytesSent)
	}
	return foundation.OK
}
