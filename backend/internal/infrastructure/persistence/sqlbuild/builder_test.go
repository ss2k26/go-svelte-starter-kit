package sqlbuild_test

import (
	"errors"
	"reflect"
	"testing"

	"fondasi/internal/infrastructure/persistence/dialect"
	. "fondasi/internal/infrastructure/persistence/sqlbuild"
)

type stamps struct {
	CreatedAt string `db:"created_at" repo:"immutable"`
}

type item struct {
	ID    int64  `db:"id" repo:"pk,auto"`
	Name  string `db:"name"`
	Code  string `db:"code" repo:"immutable"`
	Local string
	stamps
}

func builder(t *testing.T) *Builder {
	t.Helper()
	m, err := ParseMeta(reflect.TypeOf(item{}))
	if err != nil {
		t.Fatal(err)
	}
	d, _ := dialect.Get(dialect.SQLite)
	b, err := New("items", m, d)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func check(t *testing.T, got string, args []any, want string, wantArgs ...any) {
	t.Helper()
	if got != want {
		t.Errorf("sql\n got  %s\n want %s", got, want)
	}
	if len(args) != len(wantArgs) || len(args) > 0 && !reflect.DeepEqual(args, wantArgs) {
		t.Errorf("args %#v, want %#v", args, wantArgs)
	}
}

func TestSelect(t *testing.T) {
	q, a, err := builder(t).Select(ListOptions{
		Where:   []Cond{Eq("name", "x"), Or(IsNull("code"), In("id", 1, 2))},
		OrderBy: []Order{Desc("created_at"), Asc("id")}, Limit: 10, Offset: 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	check(t, q, a, `SELECT "id", "name", "code", "created_at" FROM "items" WHERE "name" = ? AND ("code" IS NULL OR "id" IN (?, ?)) ORDER BY "created_at" DESC, "id" LIMIT 10 OFFSET 20`, "x", 1, 2)
}

func TestOffsetWithoutLimitAndEmptyIn(t *testing.T) {
	q, a, err := builder(t).Select(ListOptions{Where: []Cond{In[int]("id")}, Offset: 5})
	if err != nil {
		t.Fatal(err)
	}
	check(t, q, a, `SELECT "id", "name", "code", "created_at" FROM "items" WHERE 1 = 0 LIMIT 9223372036854775807 OFFSET 5`)
}

func TestInsertAutoKey(t *testing.T) {
	b := builder(t)
	q, a, gen := b.Insert(reflect.ValueOf(item{Name: "n", Code: "c", stamps: stamps{"now"}}))
	check(t, q, a, `INSERT INTO "items" ("name", "code", "created_at") VALUES (?, ?, ?)`, "n", "c", "now")
	if !gen {
		t.Error("zero auto key must be generated")
	}
	if _, a, gen = b.Insert(reflect.ValueOf(item{ID: 7})); gen || len(a) != 4 {
		t.Error("explicit key must be inserted")
	}
}

func TestUpdateSkipsImmutable(t *testing.T) {
	q, a, err := builder(t).Update(reflect.ValueOf(item{ID: 3, Name: "n", Code: "c"}))
	if err != nil {
		t.Fatal(err)
	}
	check(t, q, a, `UPDATE "items" SET "name" = ? WHERE "id" = ?`, "n", int64(3))
}

func TestUpsert(t *testing.T) {
	q, a, err := builder(t).Upsert(reflect.ValueOf(item{ID: 1, Name: "n"}), []string{"id"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	check(t, q, a, `INSERT INTO "items" ("id", "name", "code", "created_at") VALUES (?, ?, ?, ?) ON CONFLICT ("id") DO UPDATE SET "name" = excluded."name"`, int64(1), "n", "", "")
}

func TestRejects(t *testing.T) {
	b := builder(t)
	evil := `name; DROP TABLE items`
	for label, err := range map[string]error{
		"where":     third(b.Select(ListOptions{Where: []Cond{Eq(evil, 1)}})),
		"order":     third(b.Select(ListOptions{OrderBy: []Order{Asc(evil)}})),
		"nil value": third(b.Count([]Cond{Eq("name", nil)})),
		"nil cond":  third(b.Count([]Cond{nil})),
		"empty or":  third(b.Delete([]Cond{Or()})),
		"update pk": third(b.UpdateColumns(1, map[string]any{"id": 2})),
		"immutable": third(b.UpdateColumns(1, map[string]any{"code": "z"})),
		"no values": third(b.UpdateColumns(1, nil)),
		"negative":  third(b.Select(ListOptions{Limit: -1})),
	} {
		if err == nil {
			t.Errorf("%s: accepted", label)
		}
	}
	if _, _, err := b.Delete(nil); !errors.Is(err, ErrUnfiltered) {
		t.Errorf("unfiltered delete: %v", err)
	}
}

func third(_ string, _ []any, err error) error { return err }

func TestMetaErrors(t *testing.T) {
	for _, v := range []any{
		0,
		struct {
			Name string `db:"name"`
		}{},
		struct {
			A int `db:"a" repo:"pk"`
			B int `db:"b" repo:"pk"`
		}{},
		struct {
			ID int `db:"id;drop"`
		}{},
		struct {
			ID int `db:"id" repo:"typo"`
		}{},
	} {
		if _, err := ParseMeta(reflect.TypeOf(v)); err == nil {
			t.Errorf("%T accepted", v)
		}
	}
}
