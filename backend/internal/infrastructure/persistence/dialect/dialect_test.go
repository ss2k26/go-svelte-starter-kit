package dialect

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func must(t *testing.T, name string) Dialect {
	t.Helper()
	d, err := Get(name)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestGetAndAliases(t *testing.T) {
	for in, want := range map[string]string{"sqlite": SQLite, "sqlite3": SQLite, "MySQL": MySQL, "mariadb": MariaDB,
		"postgres": Postgres, "postgresql": Postgres, "pgsql": Postgres} {
		if got := must(t, in).Name(); got != want {
			t.Errorf("Get(%q) = %q, want %q", in, got, want)
		}
	}
	if _, err := Get("oracle"); err == nil {
		t.Fatal("unknown driver accepted")
	}
}

func TestDSN(t *testing.T) {
	p := Params{Path: "/data/fondasi.db", Host: "db", Port: "1234", Name: "fondasi", User: "u", Password: "p@ss:w/rd?#"}
	for name, wants := range map[string][]string{
		SQLite:   {"file:/data/fondasi.db?", "journal_mode%28WAL%29", "foreign_keys%281%29", "busy_timeout%285000%29", "_time_format=sqlite", "_txlock=immediate"},
		MySQL:    {"u:p@ss:w/rd?#@tcp(db:1234)/fondasi?", "parseTime=true", "clientFoundRows=true", "loc=UTC"},
		MariaDB:  {"@tcp(db:1234)/fondasi?", "clientFoundRows=true"},
		Postgres: {"postgres://u:p%40ss%3Aw%2Frd%3F%23@db:1234/fondasi?", "sslmode=prefer"},
	} {
		dsn := must(t, name).DSN(p)
		for _, w := range wants {
			if !strings.Contains(dsn, w) {
				t.Errorf("%s: DSN %q lacks %q", name, dsn, w)
			}
		}
	}
}

type pgErr string

func (e pgErr) Error() string    { return "pg error " + string(e) }
func (e pgErr) SQLState() string { return string(e) }

func TestDuplicateDetection(t *testing.T) {
	cases := []struct {
		driver string
		err    error
		want   bool
	}{
		{SQLite, errors.New("constraint failed: UNIQUE constraint failed: users.email (2067)"), true},
		{SQLite, errors.New("database is locked"), false},
		{MySQL, errors.New("Error 1062 (23000): Duplicate entry 'x' for key 'uq_users_email'"), true},
		{MariaDB, errors.New("Error 1062 (23000): Duplicate entry"), true},
		{Postgres, fmt.Errorf("wrapped: %w", pgErr("23505")), true},
		{Postgres, pgErr("23503"), false},
	}
	for _, c := range cases {
		d := must(t, c.driver)
		if got := d.IsDuplicate(c.err); got != c.want || d.IsDuplicate(nil) {
			t.Errorf("%s: IsDuplicate(%v) = %v", c.driver, c.err, got)
		}
	}
}

func TestUpsertClause(t *testing.T) {
	for name, want := range map[string]string{
		SQLite:   ` ON CONFLICT ("id") DO UPDATE SET "name" = excluded."name"`,
		Postgres: ` ON CONFLICT ("id") DO UPDATE SET "name" = excluded."name"`,
		MySQL:    " AS new_row ON DUPLICATE KEY UPDATE `name` = new_row.`name`",
		MariaDB:  " ON DUPLICATE KEY UPDATE `name` = VALUES(`name`)",
	} {
		if got := must(t, name).UpsertClause([]string{"id"}, []string{"name"}); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
	for _, name := range []string{MySQL, MariaDB} {
		if got := must(t, name).UpsertClause([]string{"id"}, nil); got != " ON DUPLICATE KEY UPDATE `id` = `id`" {
			t.Errorf("%s do-nothing: %q", name, got)
		}
	}
}
