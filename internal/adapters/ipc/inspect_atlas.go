package ipc

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

type InspectAtlasPreview struct {
	Summary  atlassync.PreviewSummary `json:"summary"`
	Payloads []atlassync.SyncPayload  `json:"payloads,omitempty"`
}

func BuildAtlasPreview(now time.Time, data atlassync.SourceData) (*InspectAtlasPreview, error) {
	result, err := atlassync.BuildPreview(now, data, atlasSHA256Hex, measureAtlasPayload)
	if err != nil {
		return nil, err
	}
	return &InspectAtlasPreview{
		Summary:  result.Summary,
		Payloads: result.Payloads,
	}, nil
}

func atlasSHA256Hex(input string) string {
	sum := sha256.Sum256([]byte(input))
	return hex.EncodeToString(sum[:])
}

func measureAtlasPayload(payload atlassync.SyncPayload) (int, int, error) {
	openBytes, err := json.Marshal(payload)
	if err != nil {
		return 0, 0, err
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	// ignored: only the write error is relevant when measuring compressed payload size.
	if _, err = gz.Write(openBytes); err != nil {
		return 0, 0, err
	}
	if err = gz.Close(); err != nil {
		return 0, 0, err
	}
	return len(openBytes), buf.Len(), nil
}

func (s *Server) inspectAtlasPreview(ctx context.Context, uid uint32, q Request, owner string) Response {
	scope := inspectScopeFromRequest(q, owner)
	if code := s.authorizeInspect(ctx, uid, scope); code != foundation.OK {
		return inspectError(q, code)
	}
	st := s.ensureInspect()
	st.mu.Lock()
	build := st.hooks.AtlasPreview
	st.mu.Unlock()
	if build == nil {
		return inspectError(q, foundation.Unavailable)
	}
	preview, code := build(ctx, scope.Profile)
	if code != equipment.OK {
		return inspectError(q, foundation.Code(code))
	}
	return s.inspectResponse(q, &InspectView{AtlasPreview: preview})
}

func (c *InspectClient) AtlasPreview(ctx context.Context) (*InspectAtlasPreview, foundation.Code) {
	view, code := c.inspectDiagnosticCall(ctx, "inspect.atlas-preview", &InspectInput{})
	if code != foundation.OK || view.AtlasPreview == nil {
		if code == foundation.OK {
			return nil, foundation.Unavailable
		}
		return nil, code
	}
	return view.AtlasPreview, foundation.OK
}
