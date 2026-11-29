// Integration tests against real databases. SQLite always runs (a temporary file). The servers run when their DSN is
// set; use an EMPTY throw-away database, because the tests migrate it up and then all the way down:
//
//	TEST_POSTGRES_DSN='postgres://fondasi:fondasi@127.0.0.1:5432/fondasi_test?sslmode=disable'
//	TEST_MYSQL_DSN='fondasi:fondasi@tcp(127.0.0.1:3306)/fondasi_test?parseTime=true&loc=UTC&clientFoundRows=true'
//	TEST_MARIADB_DSN='fondasi:fondasi@tcp(127.0.0.1:3307)/fondasi_test?parseTime=true&loc=UTC&clientFoundRows=true'
package repository_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"fondasi/internal/domain"
	"fondasi/internal/infrastructure/persistence/database"
	"fondasi/internal/infrastructure/persistence/dialect"
	"fondasi/internal/infrastructure/persistence/migrator"
	"fondasi/internal/infrastructure/persistence/repository"
	"fondasi/internal/infrastructure/persistence/sqlbuild"
)

func TestEngines(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		contract(t, database.Options{Driver: "sqlite", Params: dialect.Params{Path: filepath.Join(t.TempDir(), "test.db")}})
	})
	for driver, env := range map[string]string{"postgres": "TEST_POSTGRES_DSN", "mysql": "TEST_MYSQL_DSN", "mariadb": "TEST_MARIADB_DSN"} {
		t.Run(driver, func(t *testing.T) {
			dsn := os.Getenv(env)
			if dsn == "" {
				t.Skip(env + " not set")
			}
			contract(t, database.Options{Driver: driver, DSN: dsn})
		})
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func is(t *testing.T, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("got %v, want %v", err, target)
	}
}

func contract(t *testing.T, o database.Options) {
	ctx := context.Background()
	db, err := database.Open(o)
	ok(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ok(t, db.Ping(ctx))

	m, err := migrator.New(db, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ok(t, err)
	ok(t, m.Up(ctx))
	ok(t, m.Up(ctx)) // nothing pending
	status, err := m.Status(ctx)
	ok(t, err)
	t.Cleanup(func() { // proves that every Down section works, and leaves the database empty
		for range status {
			if err := m.Down(ctx); err != nil {
				t.Error(err)
				return
			}
		}
	})

	s := repository.NewStore(db)
	now := time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC)
	user := &domain.User{ID: "0123456789abcdef0123456789abcdef", Email: "a@example.com", Username: "alice", Name: "Alice ✓",
		PasswordHash: "h", CreatedAt: now, UpdatedAt: now}

	t.Run("users", func(t *testing.T) {
		ok(t, s.Users.Create(ctx, user))
		clash := *user
		clash.ID, clash.Email = "1123456789abcdef0123456789abcdef", "b@example.com"
		is(t, s.Users.Create(ctx, &clash), domain.ErrConflict)
		_, err := s.Users.ByEmail(ctx, "nobody@example.com")
		is(t, err, domain.ErrNotFound)

		got, err := s.Users.ByUsername(ctx, "alice")
		ok(t, err)
		if got.Name != user.Name || got.EmailVerifiedAt != nil || got.TOTPEnabled || !got.CreatedAt.Equal(now) {
			t.Fatalf("round trip: %+v", got)
		}
		got.EmailVerifiedAt, got.TOTPEnabled, got.TOTPLastStep = &now, true, 1<<40
		ok(t, s.Users.Update(ctx, got))
		ok(t, s.Users.Update(ctx, got)) // an unchanged row is still found (clientFoundRows on MySQL)
		got, err = s.Users.ByID(ctx, user.ID)
		ok(t, err)
		if got.EmailVerifiedAt == nil || !got.EmailVerifiedAt.Equal(now) || !got.TOTPEnabled || got.TOTPLastStep != 1<<40 {
			t.Fatalf("update: %+v", got)
		}
		missing := *got
		missing.ID, missing.Username = "ffffffffffffffffffffffffffffffff", "ghost"
		is(t, s.Users.Update(ctx, &missing), domain.ErrNotFound)
	})

	t.Run("sessions", func(t *testing.T) {
		for i, id := range []string{"s1", "s2", "s3"} {
			at := now.Add(time.Duration(i) * time.Minute)
			ok(t, s.Sessions.Create(ctx, &domain.Session{ID: id, UserID: user.ID, TokenHash: "hash-" + id, CSRFToken: "c",
				CreatedAt: at, LastSeenAt: at, ExpiresAt: now.Add(time.Hour)}))
		}
		list, err := s.Sessions.ListByUser(ctx, user.ID)
		ok(t, err)
		if len(list) != 3 || list[0].ID != "s3" {
			t.Fatalf("list: %v", list)
		}
		ok(t, s.Sessions.Touch(ctx, "s1", now.Add(30*time.Minute)))
		n, err := s.Sessions.DeleteExpired(ctx, now.Add(31*time.Minute), 10*time.Minute) // s2, s3 are idle
		ok(t, err)
		if n != 2 {
			t.Fatalf("expired: %d", n)
		}
		_, err = s.Sessions.ByTokenHash(ctx, "hash-s1")
		ok(t, err)
		ok(t, s.Sessions.DeleteByUser(ctx, user.ID, ""))
		ok(t, s.Sessions.Delete(ctx, "s1")) // idempotent
	})

	t.Run("tokens", func(t *testing.T) {
		tok := &domain.OneTimeToken{ID: "t1", UserID: user.ID, Purpose: domain.PurposeVerifyEmail, TokenHash: "th",
			ExpiresAt: now.Add(time.Hour), CreatedAt: now}
		ok(t, s.Tokens.Create(ctx, tok))
		first, err := s.Tokens.MarkUsed(ctx, "t1", now)
		ok(t, err)
		again, err := s.Tokens.MarkUsed(ctx, "t1", now)
		ok(t, err)
		if !first || again {
			t.Fatal("a token must be usable exactly once")
		}
		got, err := s.Tokens.ByHash(ctx, domain.PurposeVerifyEmail, "th")
		ok(t, err)
		if got.UsedAt == nil {
			t.Fatal("used_at missing")
		}
		n, err := s.Tokens.DeleteExpired(ctx, now.Add(2*time.Hour))
		ok(t, err)
		if n != 1 {
			t.Fatalf("expired: %d", n)
		}
		ok(t, s.Tokens.DeleteByUser(ctx, user.ID, domain.PurposeVerifyEmail))
	})

	t.Run("recovery and rollback", func(t *testing.T) {
		codes := []*domain.RecoveryCode{{ID: "r1", UserID: user.ID, CodeHash: "c1"}, {ID: "r2", UserID: user.ID, CodeHash: "c2"}}
		ok(t, s.Recovery.Replace(ctx, user.ID, codes))
		used, err := s.Recovery.Consume(ctx, user.ID, "c1", now)
		ok(t, err)
		left, err := s.Recovery.CountUnused(ctx, user.ID)
		ok(t, err)
		if !used || left != 1 {
			t.Fatalf("used=%v left=%d", used, left)
		}
		dup := []*domain.RecoveryCode{{ID: "r3", UserID: user.ID}, {ID: "r3", UserID: user.ID}}
		is(t, s.Recovery.Replace(ctx, user.ID, dup), domain.ErrConflict)
		if left, err = s.Recovery.CountUnused(ctx, user.ID); err != nil || left != 1 {
			t.Fatalf("a failed Replace must keep the old codes: %d, %v", left, err)
		}
		boom := errors.New("boom")
		is(t, db.InTx(ctx, func(ctx context.Context) error {
			ok(t, s.Recovery.Replace(ctx, user.ID, nil)) // joins the outer transaction
			return boom
		}), boom)
		if left, _ = s.Recovery.CountUnused(ctx, user.ID); left != 1 {
			t.Fatalf("outer rollback: %d", left)
		}
	})

	t.Run("audit", func(t *testing.T) {
		ok(t, s.Audit.Add(ctx, &domain.AuditEvent{ID: "a1", Action: "login_failed", CreatedAt: now}))
		ok(t, s.Audit.Add(ctx, &domain.AuditEvent{ID: "a2", UserID: user.ID, Action: "login_ok", CreatedAt: now}))
	})

	t.Run("generic base repo", func(t *testing.T) { genericRepo(t, db) })
}

type note struct {
	ID    int64  `db:"id" repo:"pk,auto"`
	Slug  string `db:"slug" repo:"immutable"`
	Title string `db:"title"`
}

// genericRepo covers what the application tables do not: generated keys, upsert and pagination.
func genericRepo(t *testing.T, db *database.DB) {
	ctx := context.Background()
	key := map[string]string{
		dialect.SQLite:   "INTEGER PRIMARY KEY AUTOINCREMENT",
		dialect.MySQL:    "BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY",
		dialect.MariaDB:  "BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY",
		dialect.Postgres: "BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY",
	}[db.Dialect().Name()]
	_, err := db.Exec(ctx, "CREATE TABLE repo_test_notes (id "+key+", slug VARCHAR(50) NOT NULL UNIQUE, title VARCHAR(100) NOT NULL)")
	ok(t, err)
	defer db.Exec(ctx, "DROP TABLE repo_test_notes") //nolint:errcheck

	r := repository.MustBaseRepo[note](db, "repo_test_notes")
	a := &note{Slug: "a", Title: "A"}
	ok(t, r.Create(ctx, a))
	ok(t, r.CreateMany(ctx, []*note{{Slug: "b", Title: "B"}, {Slug: "c", Title: "C"}}))
	if a.ID == 0 {
		t.Fatal("generated id missing")
	}
	ok(t, r.Upsert(ctx, &note{Slug: "a", Title: "A2"}, []string{"slug"}))
	ok(t, r.UpdateColumns(ctx, a.ID, map[string]any{"title": "A3"}))
	got, err := r.FindByID(ctx, a.ID)
	ok(t, err)
	if got.Title != "A3" {
		t.Fatalf("title %q", got.Title)
	}
	ok(t, r.Upsert(ctx, &note{Slug: "a", Title: "A4"}, []string{"slug"}))
	if got, err = r.FindOne(ctx, sqlbuild.Eq("slug", "a")); err != nil || got.Title != "A4" || got.ID != a.ID {
		t.Fatalf("upsert: %+v %v", got, err)
	}
	page, err := r.Paginate(ctx, 2, 2, sqlbuild.ListOptions{OrderBy: []sqlbuild.Order{sqlbuild.Desc("slug")}})
	ok(t, err)
	if page.Total != 3 || page.TotalPages != 2 || len(page.Items) != 1 || page.Items[0].Slug != "a" {
		t.Fatalf("page: %+v", page)
	}
	rest, err := r.List(ctx, sqlbuild.ListOptions{OrderBy: []sqlbuild.Order{sqlbuild.Asc("slug")}, Offset: 1})
	ok(t, err)
	found, err := r.Exists(ctx, sqlbuild.Or(sqlbuild.Like("title", "B%"), sqlbuild.In("slug", "zz")))
	ok(t, err)
	if len(rest) != 2 || !found {
		t.Fatalf("offset=%d exists=%v", len(rest), found)
	}
	ok(t, r.Delete(ctx, a.ID))
	is(t, r.Delete(ctx, a.ID), domain.ErrNotFound)
	_, err = r.DeleteWhere(ctx)
	is(t, err, sqlbuild.ErrUnfiltered)
}
