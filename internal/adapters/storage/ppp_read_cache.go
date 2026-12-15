package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"infradesktop/internal/modules/equipment"
	"maps"
	"slices"
)

const (
	pppReadCacheDevices = 32
	// Retain the supported 20,000-session catalog across all concentrators.
	pppReadCacheRows = 20_000
)

// Reuse decoded data for the selected database only. The shared Store lock
// protects both caches. Every read still resolves its company and checks SQLite.
type pppReadCache struct {
	unit         *sql.DB
	observations map[string]catalogObservationRows
	catalogs     map[string]decodedCatalog
	catalogBytes int
}

type catalogObservationRows struct {
	id   string
	rows []equipment.PPRow
}

type decodedCatalog struct {
	body    string
	entries []equipment.PPPEntry
}

func (c *pppReadCache) selectUnit(db *sql.DB) {
	if c.unit != db {
		*c = pppReadCache{
			unit:         db,
			observations: make(map[string]catalogObservationRows),
			catalogs:     make(map[string]decodedCatalog),
		}
	}
}

func (c *pppReadCache) readObservation(
	ctx context.Context, db *sql.DB, device string, observation *equipment.PPObservation,
) ([]equipment.PPRow, equipment.Code) {
	saved, cached := c.observations[device]
	if cached && saved.id == observation.ID {
		return saved.rows, equipment.OK
	}
	code := loadCatalogObservationRows(ctx, db, observation)
	if code != equipment.OK {
		return nil, code
	}
	c.retainObservation(device, observation)
	return observation.Rows, equipment.OK
}

func (c *pppReadCache) retainObservation(device string, observation *equipment.PPObservation) {
	delete(c.observations, device)
	if len(c.observations) >= pppReadCacheDevices {
		return
	}
	remaining := pppReadCacheRows
	for _, cached := range c.observations {
		remaining -= len(cached.rows)
	}
	if len(observation.Rows) <= remaining {
		// A published observation is immutable. Metadata and linked AP names are read separately.
		c.observations[device] = catalogObservationRows{id: observation.ID, rows: observation.Rows}
	}
}

func (c *pppReadCache) readCatalog(device, body string) ([]equipment.PPPEntry, equipment.Code) {
	if saved, ok := c.catalogs[device]; ok {
		if saved.body == body {
			return saved.entries, equipment.OK
		}
		delete(c.catalogs, device)
		c.catalogBytes -= len(saved.body)
	}
	var entries []equipment.PPPEntry
	if json.Unmarshal([]byte(body), &entries) != nil {
		return nil, equipment.Unavailable
	}
	for i := range entries {
		entries[i].DeviceID = device
	}
	if len(c.catalogs) < pppReadCacheDevices && c.catalogBytes+len(body) <= equipment.PPPCatalogBytes {
		c.catalogs[device] = decodedCatalog{body: body, entries: entries}
		c.catalogBytes += len(body)
	}
	return entries, equipment.OK
}

func copyCatalogObservationRows(stored []equipment.PPRow, signals map[string]catalogRadioSignal) []equipment.PPRow {
	rows := make([]equipment.PPRow, len(stored))
	for i, row := range stored {
		if linked, ok := signals[row.Login]; ok {
			row.LinkedAPName = linked.Name
			row.LinkedDeviceID, row.LinkedDeviceName = linked.CPEID, linked.CPEName
			row.APStation = &linked.Station
			if row.State != "OFFLINE" {
				row.APSignal = &linked.Signal
			}
		}
		rows[i] = cloneCatalogRow(row)
	}
	return rows
}

func cloneCatalogEntry(entry equipment.PPPEntry) equipment.PPPEntry {
	entry.APs = slices.Clone(entry.APs)
	entry.APDevices = maps.Clone(entry.APDevices)
	entry.Peak = cloneCatalogValue(entry.Peak)
	entry.Drop = cloneCatalogValue(entry.Drop)
	entry.Disabled = cloneCatalogValue(entry.Disabled)
	entry.Invalid = cloneCatalogValue(entry.Invalid)
	entry.VLAN = cloneCatalogValue(entry.VLAN)
	if entry.Session != nil {
		row := cloneCatalogRow(*entry.Session)
		entry.Session = &row
	}
	return entry
}

func cloneCatalogRow(row equipment.PPRow) equipment.PPRow {
	row.APStation = cloneCatalogValue(row.APStation)
	if row.APSignal != nil {
		row.APSignal = cloneCatalogValue(row.APSignal)
		row.APSignal.RX = cloneCatalogValue(row.APSignal.RX)
		row.APSignal.TX = cloneCatalogValue(row.APSignal.TX)
	}
	row.MTU = cloneCatalogValue(row.MTU)
	row.Download = cloneCatalogValue(row.Download)
	row.Upload = cloneCatalogValue(row.Upload)
	if row.Context != nil {
		value := *row.Context
		value.VLAN = cloneCatalogValue(value.VLAN)
		value.IPv6 = cloneCatalogValue(value.IPv6)
		row.Context = &value
	}
	return row
}

func cloneCatalogValue[T any](value *T) *T {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
