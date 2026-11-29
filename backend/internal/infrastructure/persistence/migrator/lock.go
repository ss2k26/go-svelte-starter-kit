package migrator

import (
	"context"
	"database/sql"
	"fmt"
)

// mysqlLocker implements goose's lock.SessionLocker with a named lock (Goose ships none for MySQL/MariaDB).
// The lock name is scoped to the database, so several apps can share one server.
type mysqlLocker struct{}

const mysqlLockName = "CONCAT('migrate:', MD5(DATABASE()))"

func (mysqlLocker) SessionLock(ctx context.Context, c *sql.Conn) error {
	var got sql.NullInt64
	if err := c.QueryRowContext(ctx, "SELECT GET_LOCK("+mysqlLockName+", 25)").Scan(&got); err != nil {
		return fmt.Errorf("migration lock: %w", err)
	}
	if got.Int64 != 1 {
		return fmt.Errorf("migration lock: still held by another process after 25s (shorter than the DSN readTimeout)")
	}
	return nil
}

func (mysqlLocker) SessionUnlock(ctx context.Context, c *sql.Conn) error {
	_, err := c.ExecContext(ctx, "SELECT RELEASE_LOCK("+mysqlLockName+")")
	return err
}
