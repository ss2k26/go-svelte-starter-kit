package dialect

import (
	"net/url"
	"strings"
)

// sqliteDialect targets modernc.org/sqlite (pure Go, no cgo).
type sqliteDialect struct{}

func (sqliteDialect) Name() string             { return SQLite }
func (sqliteDialect) DriverName() string       { return "sqlite" }
func (sqliteDialect) DollarPlaceholders() bool { return false }
func (sqliteDialect) Quote(s string) string    { return quoteWith(`"`, s) }
func (sqliteDialect) DefaultPort() string      { return "" }
func (sqliteDialect) UseReturning() bool       { return false }
func (sqliteDialect) MigrationDir() string     { return "sqlite" }

// DSN: WAL journal (readers do not block the writer), a busy timeout instead of "database is locked" errors,
// enforced foreign keys, a sortable time format, and transactions that take the write lock up front
// (a read-then-write transaction would otherwise fail with SQLITE_BUSY without waiting).
func (sqliteDialect) DSN(p Params) string {
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(NORMAL)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Set("_time_format", "sqlite")
	q.Set("_txlock", "immediate")
	return "file:" + p.Path + "?" + q.Encode()
}

// Pool: WAL allows many readers and one writer at a time.
func (sqliteDialect) Pool() Pool { return Pool{MaxOpen: 4, MaxIdle: 4} }

func (sqliteDialect) IsDuplicate(err error) bool {
	if err == nil {
		return false
	}
	m := err.Error()
	return strings.Contains(m, "UNIQUE constraint failed") || strings.Contains(m, "PRIMARY KEY constraint failed")
}

func (d sqliteDialect) UpsertClause(conflict, update []string) string {
	return onConflict(d.Quote, conflict, update)
}

func (sqliteDialect) TableExistsQuery() string {
	return "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?"
}
