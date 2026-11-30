package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"infradesktop/internal/modules/devicelog"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/terminal"
)

func (s *Store) RecordTerminal(ctx context.Context, company, device string, receipt terminal.Receipt) equipment.Code {
	s.mu.Lock()
	defer s.mu.Unlock()
	s = s.companyLocked(ctx, company)
	if s.unit == nil || s.checkActive() != nil {
		return equipment.Unavailable
	}
	db := s.unit
	if s.unitID != company {
		if s.collector {
			return equipment.Changed
		}
		late, err := s.openUnit(company)
		if err != nil {
			return equipment.Unavailable
		}
		defer late.Close()
		db = late
	}
	return recordTerminalTransaction(ctx, db, device, receipt)
}

func recordTerminalTransaction(ctx context.Context, db *sql.DB, device string, receipt terminal.Receipt) equipment.Code {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return equipment.Unavailable
	}
	defer tx.Rollback()
	message := terminalMessage(receipt)
	subject := string(receipt.Kind)
	if receipt.Computer != "" {
		subject = receipt.Operator + " · " + receipt.Computer
	}
	stamp := equipment.PPTime(receipt.At)
	// Local receipts must not move the remote log collection watermark.
	// ignored: only the SQL error is needed to decide whether to roll back.
	_, err = tx.ExecContext(ctx,
		`INSERT INTO device_log_lines(device_id,at,last_at,topics,category,severity,event,message,repeat)
		 VALUES(?,?,?,?,?,?,?,?,1)`,
		device, stamp, stamp, terminal.Category, terminal.Category, devicelog.SevInfo, terminal.Event, message)
	if err != nil {
		return equipment.Unavailable
	}
	// ignored: The log row and event become visible together at commit.
	_, err = tx.ExecContext(ctx,
		`INSERT INTO device_events(device_id,kind,subject,at,last_at,count,after_value,source) VALUES(?,?,?,?,?,1,?,?)`,
		device, terminal.Event, subject, stamp, stamp, message, equipment.EventSourceTerminal)
	if err != nil || tx.Commit() != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}

func terminalMessage(r terminal.Receipt) string {
	switch r.Kind {
	case terminal.Opened:
		return fmt.Sprintf("Terminal aberto por %s · credencial %s · SSH", r.Operator, r.User)
	case terminal.Unrecognized:
		return "Linha não reconhecida pelo eco"
	case terminal.Command:
		return fmt.Sprintf("%s · pelo terminal do InfraNet (%s)", r.Line, r.Operator)
	default:
		return fmt.Sprintf("Terminal fechado · %s · %s", r.Duration.Round(time.Second), r.Reason)
	}
}
