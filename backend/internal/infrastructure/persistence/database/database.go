// Package database is the engine-independent connection: a sqlx pool plus its dialect. Repositories write "?"
// placeholders and run through Get / Select / Exec, which rebind them and join the transaction carried by ctx.
package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"fondasi/internal/infrastructure/persistence/dialect"
)

// Options selects and tunes the connection. DSN, when set, replaces the one built from Params.
type Options struct {
	Driver string
	DSN    string
	Params dialect.Params
	// zero values keep the dialect defaults
	MaxOpenConns, MaxIdleConns int
	ConnMaxLifetime            time.Duration
}

// DB is the application database.
type DB struct {
	x *sqlx.DB
	d dialect.Dialect
}

// Open prepares the pool. It does not connect yet (use Ping). The driver must be registered (see cmd/server).
func Open(o Options) (*DB, error) {
	d, err := dialect.Get(o.Driver)
	if err != nil {
		return nil, err
	}
	dsn := o.DSN
	if dsn == "" {
		dsn = d.DSN(o.Params)
	}
	x, err := sqlx.Open(d.DriverName(), dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", d.Name(), err)
	}
	pool := d.Pool()
	if o.MaxOpenConns > 0 {
		pool.MaxOpen = o.MaxOpenConns
	}
	if o.MaxIdleConns > 0 {
		pool.MaxIdle = o.MaxIdleConns
	}
	if o.ConnMaxLifetime > 0 {
		pool.MaxLifetime = o.ConnMaxLifetime
	}
	x.SetMaxOpenConns(pool.MaxOpen)
	x.SetMaxIdleConns(pool.MaxIdle)
	x.SetConnMaxLifetime(pool.MaxLifetime)
	return &DB{x: x, d: d}, nil
}

func (db *DB) Dialect() dialect.Dialect       { return db.d }
func (db *DB) SQL() *sql.DB                   { return db.x.DB }
func (db *DB) Ping(ctx context.Context) error { return db.x.PingContext(ctx) }
func (db *DB) Close() error                   { return db.x.Close() }

// Rebind converts "?" placeholders to the engine's style. It is textual: do not put a literal "?" in a query.
func (db *DB) Rebind(q string) string {
	if db.d.DollarPlaceholders() {
		return sqlx.Rebind(sqlx.DOLLAR, q)
	}
	return q
}

type txKey struct{ db *DB }

// Conn returns the transaction carried by ctx, or the pool. Use it for sqlx features not wrapped here
// (rebind the query yourself with db.Rebind).
func (db *DB) Conn(ctx context.Context) sqlx.ExtContext {
	if tx, ok := ctx.Value(txKey{db}).(*sqlx.Tx); ok {
		return tx
	}
	return db.x
}

// InTx runs fn in a transaction: commit on nil, rollback on error or panic. Every repository call made with the
// context passed to fn is part of it. A nested InTx joins the outer transaction. Do not use that context from
// several goroutines at once, and do not keep it after fn returns.
func (db *DB) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey{db}).(*sqlx.Tx); ok {
		return fn(ctx)
	}
	tx, err := db.x.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after a successful commit
	if err := fn(context.WithValue(ctx, txKey{db}, tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// Get scans exactly the first row into dest (sql.ErrNoRows when there is none).
func (db *DB) Get(ctx context.Context, dest any, q string, args ...any) error {
	return sqlx.GetContext(ctx, db.Conn(ctx), dest, db.Rebind(q), args...)
}

// Select scans all rows into dest (a pointer to a slice).
func (db *DB) Select(ctx context.Context, dest any, q string, args ...any) error {
	return sqlx.SelectContext(ctx, db.Conn(ctx), dest, db.Rebind(q), args...)
}

// Exec runs a statement.
func (db *DB) Exec(ctx context.Context, q string, args ...any) (sql.Result, error) {
	return db.Conn(ctx).ExecContext(ctx, db.Rebind(q), args...)
}

// ExecAffected runs a statement and returns the number of matched rows.
func (db *DB) ExecAffected(ctx context.Context, q string, args ...any) (int64, error) {
	res, err := db.Exec(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
