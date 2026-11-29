package migrator

import (
	"reflect"
	"testing"
)

func TestLegacyVersions(t *testing.T) {
	for _, c := range []struct {
		engine  string
		applied []string
		want    []int64
	}{
		{"sqlite", []string{"0001_init.sql"}, []int64{1, 2}},
		{"mysql", []string{"0001_init.sql"}, []int64{1}},
		{"mariadb", []string{"0001_init.sql", "0002_username.sql"}, []int64{1, 2}},
		{"mysql", nil, nil},
	} {
		if got := legacyVersions(c.engine, c.applied); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %v: got %v, want %v", c.engine, c.applied, got, c.want)
		}
	}
}
