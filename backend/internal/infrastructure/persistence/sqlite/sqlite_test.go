package sqlite

import (
	"strings"
	"testing"

	"famku/internal/infrastructure/persistence/sqldb"
)

func TestMigrationSplitsCleanly(t *testing.T) {
	raw, err := migrationFS.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	stmts := sqldb.SplitStatements(string(raw))
	if len(stmts) != 16 {
		t.Fatalf("want 16 statements, got %d", len(stmts))
	}
	for _, s := range stmts {
		if !strings.HasPrefix(s, "CREATE ") || !strings.HasSuffix(s, ";") {
			t.Fatalf("bad statement: %q", s)
		}
	}
}

func TestDuplicateDetection(t *testing.T) {
	for _, m := range []string{"constraint failed: UNIQUE constraint failed: users.email (2067)", "PRIMARY KEY constraint failed"} {
		if !IsDuplicate(errString(m)) {
			t.Errorf("%q must be a duplicate", m)
		}
	}
	if IsDuplicate(nil) || IsDuplicate(errString("database is locked")) {
		t.Fatal("false positive")
	}
}

func TestDSN(t *testing.T) {
	d := DSN("/data/famku.db")
	for _, want := range []string{"file:/data/famku.db?", "journal_mode%28WAL%29", "foreign_keys%281%29", "busy_timeout%285000%29", "_time_format=sqlite"} {
		if !strings.Contains(d, want) {
			t.Errorf("DSN %q lacks %q", d, want)
		}
	}
}

type errString string

func (e errString) Error() string { return string(e) }
