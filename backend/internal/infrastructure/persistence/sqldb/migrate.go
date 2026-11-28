package sqldb

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"
)

// Dialect holds what differs between engines for the migration runner.
type Dialect struct {
	// Lock serialises concurrent starters (several replicas); it returns the function that releases it. May be nil.
	Lock func(ctx context.Context, c *sql.Conn) (release func(), err error)
	// CreateVersionTable creates the schema_migrations table if needed.
	CreateVersionTable string
}

// Migrate applies the pending *.sql files of dir (in name order) exactly once each.
func Migrate(ctx context.Context, db *sql.DB, fsys fs.FS, dir string, d Dialect) error {
	conn, err := db.Conn(ctx) // a lock belongs to one connection
	if err != nil {
		return err
	}
	defer conn.Close()
	if d.Lock != nil {
		release, err := d.Lock(ctx, conn)
		if err != nil {
			return err
		}
		defer release()
	}
	if _, err := conn.ExecContext(ctx, d.CreateVersionTable); err != nil {
		return err
	}
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		var exists int
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations WHERE version = ?", name).Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		raw, err := fs.ReadFile(fsys, dir+"/"+name)
		if err != nil {
			return err
		}
		for _, stmt := range SplitStatements(string(raw)) {
			if _, err := conn.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("migrate %s: %w", name, err)
			}
		}
		if _, err := conn.ExecContext(ctx, "INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)", name, time.Now().UTC()); err != nil {
			return err
		}
	}
	return nil
}

// SplitStatements cuts a migration file at ";" line ends and drops "--" comment lines.
func SplitStatements(src string) []string {
	var cur strings.Builder
	var out []string
	for _, line := range strings.Split(src, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "--") {
			continue
		}
		cur.WriteString(line + "\n")
		if strings.HasSuffix(t, ";") {
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
		}
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		out = append(out, s)
	}
	return out
}
