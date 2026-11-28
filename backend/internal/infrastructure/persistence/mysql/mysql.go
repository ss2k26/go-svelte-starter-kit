// Package mysql is the MySQL / MariaDB flavour: schema migrations, the lock and the duplicate-key check.
// The driver itself (github.com/go-sql-driver/mysql) is registered in cmd/server.
package mysql

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"strings"

	"famku/internal/infrastructure/persistence/sqldb"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// New returns the repositories on an open *sql.DB (driver "mysql").
func New(db *sql.DB) *sqldb.Store { return sqldb.New(db, IsDuplicate) }

// IsDuplicate matches MySQL/MariaDB error 1062 (unique key violated) without importing the driver.
func IsDuplicate(err error) bool { return err != nil && strings.Contains(err.Error(), "Error 1062") }

// Migrate applies the pending migrations once, even when several replicas start together (named lock).
func Migrate(ctx context.Context, db *sql.DB) error {
	return sqldb.Migrate(ctx, db, migrationFS, "migrations", sqldb.Dialect{
		Lock: func(ctx context.Context, c *sql.Conn) (func(), error) {
			var got sql.NullInt64
			if err := c.QueryRowContext(ctx, "SELECT GET_LOCK('famku_migrate', 60)").Scan(&got); err != nil || got.Int64 != 1 {
				return nil, fmt.Errorf("migrate: could not take the migration lock: %v", err)
			}
			return func() { _, _ = c.ExecContext(context.Background(), "SELECT RELEASE_LOCK('famku_migrate')") }, nil
		},
		CreateVersionTable: `CREATE TABLE IF NOT EXISTS schema_migrations (
			version VARCHAR(64) NOT NULL PRIMARY KEY, applied_at DATETIME(6) NOT NULL
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
	})
}
