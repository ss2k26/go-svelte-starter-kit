package sqldb

import (
	"strings"
	"testing"
)

func TestSplitStatements(t *testing.T) {
	src := "-- comment\nCREATE TABLE a (\n  id INT\n);\n\n-- more\nCREATE TABLE b (id INT);\n"
	got := SplitStatements(src)
	if len(got) != 2 || !strings.HasPrefix(got[0], "CREATE TABLE a") || !strings.HasPrefix(got[1], "CREATE TABLE b") {
		t.Fatalf("unexpected split: %q", got)
	}
}
