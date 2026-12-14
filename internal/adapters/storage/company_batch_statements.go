package storage

import (
	"context"
	"database/sql"
)

type collectionQueries interface {
	queryer
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// SQLite compiles trigger programs when preparing statements. Sharing the
// statements across a group keeps that work out of each individual reading.
type companyWriteTx struct {
	*sql.Tx
	statements map[string]*sql.Stmt
	targets    map[string]collectionTargetState
}

func (tx *companyWriteTx) statement(ctx context.Context, query string) (*sql.Stmt, error) {
	if stmt := tx.statements[query]; stmt != nil {
		return stmt, nil
	}
	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	tx.statements[query] = stmt
	return stmt, nil
}

func (tx *companyWriteTx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	stmt, err := tx.statement(ctx, query)
	if err != nil {
		return nil, err
	}
	return stmt.ExecContext(ctx, args...)
}

func (tx *companyWriteTx) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	stmt, err := tx.statement(ctx, query)
	if err != nil {
		// Retain database/sql's deferred error reporting through Row.Scan.
		return tx.Tx.QueryRowContext(ctx, query, args...)
	}
	return stmt.QueryRowContext(ctx, args...)
}
