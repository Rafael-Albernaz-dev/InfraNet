package pppoe

import (
	"context"
	"fmt"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
	"strconv"
	"strings"
	"testing"
	"time"
)

type blockedFilterStore struct {
	walletViewStore
}

func (s *blockedFilterStore) PPPage(_ context.Context, _ string, in PPInput) (PPView, Code) {
	all := s.rows[in.DeviceID]
	filtered := make([]PPRow, 0, len(all))
	for _, r := range all {
		if !matchesBlockedFilterRow(r, in.Query) {
			continue
		}
		filtered = append(filtered, r)
	}
	size := PageSize
	if in.Query != nil && in.Query.PageSize > 0 {
		size = in.Query.PageSize
	}
	if in.Offset > len(filtered) {
		return PPView{}, CursorInvalid
	}
	end := min(in.Offset+size, len(filtered))
	return PPView{
		Current:    s.obs[in.DeviceID],
		Rows:       append([]PPRow{}, filtered[in.Offset:end]...),
		Total:      len(filtered),
		NextOffset: end,
		More:       end < len(filtered),
	}, OK
}

func matchesBlockedFilterRow(r PPRow, q *PPQuery) bool {
	if q == nil {
		return true
	}
	if q.Search != "" && !strings.Contains(strings.ToLower(r.Login), strings.ToLower(q.Search)) {
		return false
	}
	if q.VLAN != "" && (r.Context == nil || r.Context.VLAN == nil || strconv.Itoa(*r.Context.VLAN) != q.VLAN) {
		return false
	}
	return true
}

func blockedPaginationFixture(now time.Time, devID, obsID string) *Service {
	dev := Device{ID: devID, Identity: "CCR-1", Role: equipment.RoleConcentrator, Active: true}
	rows := make([]PPRow, 1000)
	catalog := []equipment.PPPEntry{
		{ID: "*p1", Kind: "pool", DeviceID: devID, Name: "pool-bloqueado", Ranges: "10.200.0.0/24"},
	}
	for i := range 1000 {
		login := fmt.Sprintf("cliente-%04d", i)
		vlan := 100
		if i%2 == 0 {
			vlan = 200
		}
		row := PPRow{
			ID:      fmt.Sprintf("r-%04d", i),
			Login:   login,
			Address: fmt.Sprintf("10.10.%d.%d", i/250, (i%250)+1),
			State:   "ONLINE",
			Context: &PPContext{Association: "secret", VLAN: &vlan, Service: "pppoe-fibra"},
		}
		if i%25 == 0 {
			if (i/25)%2 == 0 {
				row.Address = fmt.Sprintf("10.200.0.%d", (i/25)+1)
			} else {
				row.State = "OFFLINE"
				row.Address = ""
				catalog = append(catalog, equipment.PPPEntry{
					ID: fmt.Sprintf("*s-%d", i), Kind: "secret", DeviceID: devID,
					Name: login, Service: "pppoe", Profile: "plano-bloqueado",
				})
			}
		}
		rows[i] = row
	}
	store := &blockedFilterStore{
		walletViewStore: walletViewStore{
			freshnessStore: freshnessStore{
				devices: []Device{dev},
				obs:     map[string]*PPObservation{devID: freshnessObs(devID, obsID, now, len(rows))},
				rows:    map[string][]PPRow{devID: rows},
			},
			catalog: catalog,
		},
	}
	inv := inventory.New(ppReviewAuth{}, store, admissionVault{}, nil, &admissionIDs{}, func() time.Time { return now })
	return New(inv, nil)
}

type blockedPageExpect struct {
	total, rows int
	more        bool
}

func assertBlockedPage(t *testing.T, label string, v PPView, code Code, want blockedPageExpect) {
	t.Helper()
	if code != OK || v.Total != want.total || len(v.Rows) != want.rows || v.More != want.more {
		t.Fatalf("%s: code=%s total=%d len=%d more=%v", label, code, v.Total, len(v.Rows), v.More)
	}
	for _, r := range v.Rows {
		if !r.Blocked {
			t.Fatalf("%s: unblocked row in BLOCKED page: %+v", label, r)
		}
	}
}

func TestBlockedSessionsFilterPaginatesAcross1000Sessions(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	devID := "00000000-0000-4000-8000-000000000010"
	obsID := "00000000-0000-4000-8000-000000000020"
	svc := blockedPaginationFixture(now, devID, obsID)
	cmd := Command{
		Op: "pppoe.sessions-list",
		Scope: access.Command{
			Profile: "c", ExpectedProfile: "c",
			Activation: "a", ExpectedActivation: "a",
		},
	}

	p1, code := svc.HandlePP(context.Background(), cmd, PPInput{
		DeviceID: devID, ObservationID: obsID,
		Query: &PPQuery{State: "BLOCKED", PageSize: 25},
	})
	assertBlockedPage(t, "page1", p1, code, blockedPageExpect{total: 40, rows: 25, more: true})

	p2, code := svc.HandlePP(context.Background(), cmd, PPInput{
		DeviceID: devID, ObservationID: obsID, Offset: p1.NextOffset,
		Query: &PPQuery{State: "BLOCKED", PageSize: 25},
	})
	assertBlockedPage(t, "page2", p2, code, blockedPageExpect{total: 40, rows: 15, more: false})

	byVLAN, code := svc.HandlePP(context.Background(), cmd, PPInput{
		DeviceID: devID, ObservationID: obsID,
		Query: &PPQuery{State: "BLOCKED", VLAN: "200", PageSize: 25},
	})
	assertBlockedPage(t, "blocked+vlan", byVLAN, code, blockedPageExpect{total: 20, rows: 20, more: false})

	bySearch, code := svc.HandlePP(context.Background(), cmd, PPInput{
		DeviceID: devID, ObservationID: obsID,
		Query: &PPQuery{State: "BLOCKED", Search: "cliente-0050", PageSize: 25},
	})
	assertBlockedPage(t, "blocked+search", bySearch, code, blockedPageExpect{total: 1, rows: 1, more: false})
	if bySearch.Rows[0].Login != "cliente-0050" {
		t.Fatalf("blocked+search: login=%s", bySearch.Rows[0].Login)
	}
}
