package migrator

import (
	"context"
	"database/sql"
	"errors"

	"github.com/pressly/goose/v3"
	gooseDB "github.com/pressly/goose/v3/database"

	"fondasi/internal/infrastructure/persistence/dialect"
)

// legacyVersions maps the rows of the previous runner's schema_migrations table to Goose versions.
func legacyVersions(engine string, applied []string) []int64 {
	var out []int64
	for _, name := range applied {
		switch name {
		case "0001_init.sql":
			out = append(out, 1)
			if engine == dialect.SQLite { // the old SQLite schema already had usernames
				out = append(out, 2)
			}
		case "0002_username.sql":
			out = append(out, 2)
		}
	}
	return out
}

// adoptLegacy records, in Goose's table, the migrations that the previous runner already applied, so that an
// existing database is upgraded in place. It does nothing for new databases or once Goose has recorded a version.
// The old table is left untouched (drop it yourself when you no longer need to go back).
func (m *Migrator) adoptLegacy(ctx context.Context) (err error) {
	engine := m.db.Dialect().Name()
	if engine == dialect.Postgres { // never supported by the previous runner
		return nil
	}
	conn, err := m.db.SQL().Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	exists := func(table string) (bool, error) {
		var n int
		err := conn.QueryRowContext(ctx, m.db.Rebind(m.db.Dialect().TableExistsQuery()), table).Scan(&n)
		return n > 0, err
	}
	if legacy, err := exists("schema_migrations"); err != nil || !legacy {
		return err
	}
	if m.locker != nil {
		if err := m.locker.SessionLock(ctx, conn); err != nil {
			return err
		}
		defer func() { err = errors.Join(err, m.locker.SessionUnlock(context.WithoutCancel(ctx), conn)) }()
	}

	hasGoose, err := exists(goose.DefaultTablename)
	if err != nil {
		return err
	}
	var rows, latest int64
	if hasGoose {
		q := "SELECT COUNT(*), COALESCE(MAX(version_id), 0) FROM " + goose.DefaultTablename
		if err := conn.QueryRowContext(ctx, q).Scan(&rows, &latest); err != nil {
			return err
		}
		if latest > 0 {
			return nil
		}
	}
	applied, err := readLegacy(ctx, conn)
	if err != nil {
		return err
	}
	versions := legacyVersions(engine, applied)
	if len(versions) == 0 {
		return nil
	}
	store, err := gooseDB.NewStore(m.goose, goose.DefaultTablename)
	if err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if !hasGoose {
		if err := store.CreateVersionTable(ctx, tx); err != nil {
			return err
		}
	}
	if rows == 0 {
		versions = append([]int64{0}, versions...) // Goose's initial row
	}
	for _, v := range versions {
		if err := store.Insert(ctx, tx, gooseDB.InsertRequest{Version: v}); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	m.log.Info("adopted the previous migration history into goose", "versions", versions)
	return nil
}

func readLegacy(ctx context.Context, conn *sql.Conn) ([]string, error) {
	rows, err := conn.QueryContext(ctx, "SELECT version FROM schema_migrations ORDER BY version")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
