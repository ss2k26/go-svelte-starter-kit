// Package dialect holds everything that differs between the supported database engines. It uses only the standard
// library (no driver imports), so it can be tested on its own. Drivers are registered in cmd/server.
package dialect

import (
	"fmt"
	"strings"
	"time"
)

// Engine names (the values of DB_DRIVER).
const (
	SQLite   = "sqlite"
	MySQL    = "mysql"
	MariaDB  = "mariadb"
	Postgres = "postgres"
)

// Params are the connection settings. SQLite uses Path only; the servers use the rest.
type Params struct {
	Path                             string
	Host, Port, Name, User, Password string
	SSLMode                          string // PostgreSQL only: disable|allow|prefer|require|verify-ca|verify-full
}

// Pool is the default connection pool of an engine.
type Pool struct {
	MaxOpen, MaxIdle int
	MaxLifetime      time.Duration
}

// Dialect describes one engine. To support another one, implement this interface, add it to Get,
// and add a migrations directory.
type Dialect interface {
	Name() string
	DriverName() string // database/sql driver name
	// DollarPlaceholders is true when the engine wants $1, $2 instead of "?". Repositories always write "?".
	DollarPlaceholders() bool
	Quote(ident string) string
	DSN(p Params) string
	DefaultPort() string
	Pool() Pool
	// IsDuplicate reports a violated UNIQUE / PRIMARY KEY constraint.
	IsDuplicate(err error) bool
	// UseReturning is true when generated keys are read with INSERT ... RETURNING (no LastInsertId).
	UseReturning() bool
	// UpsertClause is appended to an INSERT. conflict are the columns of the unique key, update the columns to
	// overwrite; an empty update means "keep the existing row". Column names must be validated by the caller.
	UpsertClause(conflict, update []string) string
	MigrationDir() string
	// TableExistsQuery counts the tables with the name given as its only argument, in the current database/schema.
	TableExistsQuery() string
}

// Get returns the dialect for a DB_DRIVER value (aliases included).
func Get(name string) (Dialect, error) {
	switch Canonical(name) {
	case SQLite:
		return sqliteDialect{}, nil
	case MySQL:
		return mysqlDialect{}, nil
	case MariaDB:
		return mariadbDialect{}, nil
	case Postgres:
		return postgresDialect{}, nil
	}
	return nil, fmt.Errorf("unsupported database driver %q (use sqlite, mysql, mariadb or postgres)", name)
}

// Canonical maps the accepted aliases to an engine name; unknown values are returned lower-cased.
func Canonical(name string) string {
	switch n := strings.ToLower(strings.TrimSpace(name)); n {
	case "sqlite3":
		return SQLite
	case "postgresql", "pgsql", "pg", "pgx":
		return Postgres
	default:
		return n
	}
}

func quoteWith(q, ident string) string { return q + strings.ReplaceAll(ident, q, q+q) + q }

// onConflict is the ON CONFLICT syntax shared by SQLite (3.24+) and PostgreSQL.
func onConflict(quote func(string) string, conflict, update []string) string {
	target := make([]string, len(conflict))
	for i, c := range conflict {
		target[i] = quote(c)
	}
	head := " ON CONFLICT (" + strings.Join(target, ", ") + ") DO "
	if len(update) == 0 {
		return head + "NOTHING"
	}
	set := make([]string, len(update))
	for i, c := range update {
		set[i] = quote(c) + " = excluded." + quote(c)
	}
	return head + "UPDATE SET " + strings.Join(set, ", ")
}
