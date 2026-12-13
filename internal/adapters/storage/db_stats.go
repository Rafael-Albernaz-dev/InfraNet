package storage

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/foundation"
)

const DBStatsBudget = 2 * time.Second

type DBStats struct {
	DatabaseBytes int64                `json:"database_bytes"`
	WALBytes      int64                `json:"wal_bytes"`
	Tables        map[string]TableSize `json:"tables"`
	Events        map[string]EventSize `json:"events"`
	Series        map[string]int64     `json:"series_buckets"`
}

type TableSize struct {
	Rows  int64 `json:"rows"`
	Bytes int64 `json:"bytes"`
}

type EventSize struct {
	Total     int64 `json:"total"`
	Last7Days int64 `json:"last_7_days"`
}

// Use an independent reader so a scan cannot hold the store mutex or consume
// the company's single operational database connection.
func (s *Store) InspectDBStats(ctx context.Context, company string) (*DBStats, foundation.Code) {
	ctx, cancel := context.WithTimeout(ctx, DBStatsBudget)
	defer cancel()
	path, installation, code := s.dbStatsSource(company)
	if code != foundation.OK {
		return nil, code
	}
	stats, err := readDBStats(ctx, path, installation, company, time.Now().UTC())
	if ctx.Err() != nil {
		return nil, foundation.Deadline
	}
	if err != nil {
		return nil, foundation.Unavailable
	}
	return stats, foundation.OK
}

func (s *Store) dbStatsSource(company string) (path, installation string, code foundation.Code) {
	if !access.ValidCompanyID(company) {
		return "", "", foundation.Invalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil || (!s.collector && (s.unit == nil || s.unitID != company || s.checkActive() != nil)) {
		return "", "", foundation.ProfileChanged
	}
	return filepath.Join(s.dir, "companies", company+".db"), s.installation, foundation.OK
}

func readDBStats(ctx context.Context, path, installation, company string, now time.Time) (*DBStats, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if err = verifyOpenFile(path, info); err != nil {
		return nil, err
	}
	u := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&_pragma=busy_timeout(100)"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var actualInstallation, actualCompany string
	if err = tx.QueryRowContext(ctx, "SELECT installation,company FROM identity WHERE singleton=1").
		Scan(&actualInstallation, &actualCompany); err != nil || actualInstallation != installation || actualCompany != company {
		return nil, errors.New("database identity mismatch")
	}
	stats := &DBStats{DatabaseBytes: info.Size(), Tables: map[string]TableSize{},
		Events: map[string]EventSize{}, Series: map[string]int64{}}
	if err = collectDBStats(ctx, tx, stats, now); err != nil {
		return nil, err
	}
	if err = verifyOpenFile(path, info); err != nil {
		return nil, err
	}
	if wal, err := os.Lstat(path + "-wal"); err == nil && wal.Mode().IsRegular() {
		stats.WALBytes = wal.Size()
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return stats, nil
}

func collectDBStats(ctx context.Context, tx *sql.Tx, stats *DBStats, now time.Time) error {
	if err := readDBTableSizes(ctx, tx, stats.Tables); err != nil {
		return err
	}
	if err := readDBEventSizes(ctx, tx, stats.Events, now); err != nil {
		return err
	}
	return readDBSeriesSizes(ctx, tx, stats.Series)
}

var dbStatsTableName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

func readDBTableSizes(ctx context.Context, tx *sql.Tx, out map[string]TableSize) error {
	rows, err := tx.QueryContext(ctx, `SELECT s.name,d.pgsize FROM sqlite_schema s
		JOIN dbstat d ON d.name=s.name AND d.aggregate=1 WHERE s.type='table' AND s.rootpage>0`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var size TableSize
		if err = rows.Scan(&name, &size.Bytes); err != nil {
			return err
		}
		if !dbStatsTableName.MatchString(name) {
			continue
		}
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM "`+name+`"`).Scan(&size.Rows); err != nil {
			return err
		}
		out[name] = size
	}
	return rows.Err()
}
