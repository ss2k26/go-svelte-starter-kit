// Package sqlite is the SQLite flavour (single file, no server): schema, DSN and the duplicate-key check.
// The driver (modernc.org/sqlite, pure Go, no cgo) is registered in cmd/server under the name "sqlite".
package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"net/url"
	"strings"

	"famku/internal/infrastructure/persistence/sqldb"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// DSN builds the connection string: WAL journal (readers do not block the writer), a busy timeout instead of
// "database is locked" errors, enforced foreign keys, and a sortable UTC time format.
func DSN(path string) string {
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(NORMAL)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Set("_time_format", "sqlite")
	return "file:" + path + "?" + q.Encode()
}

// New returns the repositories on an open *sql.DB (driver "sqlite").
func New(db *sql.DB) *sqldb.Store { return sqldb.New(db, IsDuplicate) }

// IsDuplicate matches a violated UNIQUE / PRIMARY KEY constraint.
func IsDuplicate(err error) bool {
	if err == nil {
		return false
	}
	m := err.Error()
	return strings.Contains(m, "UNIQUE constraint failed") || strings.Contains(m, "PRIMARY KEY constraint failed")
}

// Migrate applies the pending migrations. SQLite is a single-process database: no cross-replica lock is needed.
func Migrate(ctx context.Context, db *sql.DB) error {
	return sqldb.Migrate(ctx, db, migrationFS, "migrations", sqldb.Dialect{
		CreateVersionTable: `CREATE TABLE IF NOT EXISTS schema_migrations (
			version VARCHAR(64) NOT NULL PRIMARY KEY, applied_at DATETIME NOT NULL)`,
	})
}
