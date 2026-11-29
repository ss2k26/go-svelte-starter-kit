package migrations

import (
	"io/fs"
	"reflect"
	"strings"
	"testing"

	"fondasi/internal/infrastructure/persistence/dialect"
)

func TestEveryEngineHasTheSameVersions(t *testing.T) {
	var first []string
	for _, driver := range []string{dialect.SQLite, dialect.MySQL, dialect.MariaDB, dialect.Postgres} {
		d, err := dialect.Get(driver)
		if err != nil {
			t.Fatal(err)
		}
		fsys, err := FS(d.MigrationDir())
		if err != nil {
			t.Fatal(err)
		}
		names, err := fs.Glob(fsys, "*.sql")
		if err != nil || len(names) == 0 {
			t.Fatalf("%s: no migrations (%v)", driver, err)
		}
		if first == nil {
			first = names
		} else if !reflect.DeepEqual(first, names) {
			t.Errorf("%s has %v, sqlite has %v", driver, names, first)
		}
		for _, n := range names {
			raw, _ := fs.ReadFile(fsys, n)
			up, down := strings.Index(string(raw), "-- +goose Up"), strings.Index(string(raw), "-- +goose Down")
			if up < 0 || down < up {
				t.Errorf("%s/%s needs an Up section followed by a Down section", d.MigrationDir(), n)
			}
		}
	}
}
