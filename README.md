# Fondasi: Go + Svelte starter kit

Go API + Svelte 5 SPA with accounts and security built in: the starting point for new apps on the
[platform](https://github.com/ss2k26/app). `bin/platform new-app <name> go` downloads this repo into `htdocs/<name>`,
renames `fondasi` to your app name and creates `app.env` with fresh secrets.

## Features
- **Login**: sign in with **username or email**; usernames are unique, case-insensitive (3-30 chars: a-z 0-9 . _ -), changeable in the profile. Argon2id (+ optional pepper), opaque server-side sessions (`__Host-` cookie, HttpOnly, Secure), idle + absolute timeouts, session list / revoke.
- **Account lockout & rate limiting**: per-IP token buckets (global + stricter on auth routes), failed-login counters per account with captcha escalation, then lock.
- **Captcha**: built-in proof-of-work (no third party, no tracking) or Cloudflare Turnstile / hCaptcha / reCAPTCHA. Modes: `off`, `adaptive`, `always`.
- **2FA**: TOTP (RFC 6238, replay-protected) + 10 single-use recovery codes.
- **E-mail**: verification and password reset with single-use hashed tokens carried in the URL fragment.
- **Hardening**: CSRF token bound to the session, Origin / Fetch-Metadata checks, JSON-only API, body limits, CSP / HSTS / frame / referrer headers, no user enumeration, audit log, trusted-proxy aware client IP.
- **Database**: **SQLite** (default: one file in a volume, no server, pure Go), **MySQL**, **MariaDB** or **PostgreSQL**: one set of repositories (`sqlx`, generic `BaseRepo[T]`), a dialect per engine, [Goose](https://github.com/pressly/goose) migrations.

## Layout (clean architecture, dependencies point inward)
```
backend/
  cmd/server                      composition root (flags: -healthcheck -migrate -migrate-status -migrate-down -create-user)
  internal/domain                 entities, errors
  internal/usecase                Auth service + ports (interfaces)
  internal/delivery/httpapi       handlers, middleware, SPA serving
  internal/infrastructure         config, persistence/ (see below), security, captcha, ratelimit, mailer, webui
frontend/                         Svelte 5 (runes) + Vite + Tailwind v4 + shadcn-svelte style components
app.env.example                   every setting, documented (copied to app.env, git-ignored)
Dockerfile                        node build -> go build -> distroless (static, non-root)
```

## On the platform
```bash
bin/platform new-app myapp go          # downloads this kit, creates htdocs/myapp/app.env + stacks/apps/myapp/compose.yml
bin/platform build-app myapp && bin/platform up myapp
# first user (no e-mail needed): put FONDASI_PASSWORD=... in htdocs/myapp/app.env, restart, then
bin/platform exec myapp app /server -create-user -email you@example.com -name You -username you
# afterwards remove FONDASI_PASSWORD from app.env
```
Settings and secrets live in **`htdocs/myapp/app.env`** next to the code; the stack folder only holds `compose.yml` and the routing `.env`.
Migrations run on start. SQLite data is in the Docker volume `myapp_data` (`/data`).

## Local development (no Docker)
Needs Go 1.25.7+ (an older Go with the default `GOTOOLCHAIN=auto` downloads it).
```bash
cd backend && go mod tidy && DB_DRIVER=memory APP_ENV=development go run ./cmd/server     # :8080, data lost on exit
#   or a real file: DB_DRIVER=sqlite SQLITE_PATH=./dev.db APP_ENV=development COOKIE_SECURE=false ...
cd frontend && npm install && npm run dev                                                  # :5173, proxies /api
```
`go test -race ./...` in `backend/`; `npm run test:pow` checks the captcha solver.

## SPA hosting
`SPA_MODE=embedded` (default, one binary) · `dir` (files in `data/spa/<app>`) · `external` (CDN / web hosting; set `CORS_ALLOWED_ORIGINS`, `COOKIE_SAMESITE`, and publish `/config.json` with `{"apiUrl":"https://api.example.com"}` next to the built SPA, or build with `VITE_API_URL`). The `__Host-` cookie requires HTTPS and no Domain, so keep the SPA and API on the same site where possible.

## Which database?
SQLite is the right default for one container: no extra service, a backup is one file, and it comfortably serves thousands of users.
Choose MySQL, MariaDB or PostgreSQL when you run several replicas or want a shared database server.
Switching engines later means exporting the data yourself: the schemas are equivalent but data is not copied.

Create the database and user first:
```sql
-- MySQL / MariaDB
CREATE DATABASE fondasi CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;
CREATE USER 'fondasi'@'%' IDENTIFIED BY 'change-me';
GRANT ALL PRIVILEGES ON fondasi.* TO 'fondasi'@'%';
-- PostgreSQL
CREATE ROLE fondasi LOGIN PASSWORD 'change-me';
CREATE DATABASE fondasi OWNER fondasi ENCODING 'UTF8' TEMPLATE template0;
```

Backup (SQLite, while running): `docker exec` is not available in the distroless image, so back up the volume:
`docker run --rm -v myapp_data:/data -v "$PWD":/b alpine tar czf /b/myapp-data.tgz -C /data .` (stop the app first for a perfectly consistent copy; WAL files are in the same folder).

## Persistence layer
```
internal/infrastructure/persistence/
  dialect/      per engine: driver, DSN, pool, quoting, upsert, duplicate-key detection      (standard library only)
  sqlbuild/     struct tags -> SQL, filters, ordering; column names are whitelisted           (standard library only)
  database/     sqlx pool + dialect, "?" rebinding, transactions carried by context
  migrations/   Goose SQL files: sqlite/, mysql/ (also MariaDB), postgres/
  migrator/     Goose Provider, locking between replicas, adoption of the old schema_migrations
  repository/   BaseRepo[T] (CRUD) + one specific repository per entity
  memory/       in-process store for use-case and HTTP tests
```
Dependencies: `repository` -> `database` -> `dialect`. The use cases only see the interfaces in `usecase/ports.go`.

### BaseRepo[T]
| Group | Methods |
| --- | --- |
| Create | `Create`, `CreateMany` (transaction), `Upsert` |
| Read | `FindByID`, `FindOne`, `List`, `Paginate`, `Count`, `Exists` |
| Update / delete | `Update`, `UpdateColumns`, `Delete`, `DeleteWhere` (refuses an empty filter) |

A missing row is `domain.ErrNotFound`, a violated unique key is `domain.ErrConflict`.
Filters: `Eq NotEq Gt Gte Lt Lte Like In IsNull NotNull And Or`. Values are always parameters and unknown column names are
rejected, but still choose which columns a client may filter or sort by (do not let it probe `password_hash`).
Tags: `db:"column"`, plus `repo:"pk"`, `repo:"pk,auto"` (integer key generated by the database), `repo:"immutable"`
(never updated). Composite keys and soft delete are not covered: write those queries in the specific repository.

### Adding an entity
1. Migration with the same file name in all three directories, e.g. `00003_add_products.sql`:
   ```sql
   -- +goose Up
   CREATE TABLE products (id BIGINT ... , sku VARCHAR(40) NOT NULL UNIQUE, name VARCHAR(120) NOT NULL);
   -- +goose Down
   DROP TABLE products;
   ```
   Key column per engine: `INTEGER PRIMARY KEY AUTOINCREMENT` (SQLite), `BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY`
   (MySQL/MariaDB), `BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY` (PostgreSQL).
2. Row type and specific repository. Embed `BaseRepo` to expose all CRUD methods and add only the other SQL:
   ```go
   type Product struct {
       ID   int64  `db:"id" repo:"pk,auto"`
       SKU  string `db:"sku" repo:"immutable"`
       Name string `db:"name"`
   }

   type ProductRepo struct{ *BaseRepo[Product] }

   func NewProductRepo(db *database.DB) *ProductRepo {
       return &ProductRepo{MustBaseRepo[Product](db, "products")}
   }

   // custom SQL: portable, "?" placeholders; DB().Get / Select / Exec rebind them and join the transaction in ctx
   func (r *ProductRepo) SearchByName(ctx context.Context, term string) ([]Product, error) {
       var out []Product
       err := r.DB().Select(ctx, &out,
           `SELECT id, sku, name FROM products WHERE LOWER(name) LIKE LOWER(?) ORDER BY name LIMIT 50`, "%"+term+"%")
       return out, err
   }
   ```
   The built-in repositories keep `BaseRepo` in a private field instead, because they translate between row types and
   domain entities and expose only the methods of their port.
3. Add it to `repository/store.go`.

Custom SQL is not translated by `BaseRepo`: it returns raw driver errors (`sql.ErrNoRows`, unique violations). Do not use
a literal `?` in a query (it is rebound to `$n` on PostgreSQL). When engines need different SQL, add a method to
`dialect.Dialect` instead of testing the driver name inside repositories.

Transactions across repositories (give the callback's `ctx` to every call):
```go
err := db.InTx(ctx, func(ctx context.Context) error {
    if err := users.Create(ctx, u); err != nil { return err }
    return audit.Add(ctx, event)
})
```

### Migrations (Goose)
They are embedded in the binary and run on start (`AUTO_MIGRATE=true`). Manually: `server -migrate`,
`server -migrate-status`, `server -migrate-down` (one step; down migrations drop data). Replicas that start together are
serialised by a lock (MySQL/MariaDB named lock, PostgreSQL advisory lock). Never edit an applied migration; add a new one.
MySQL and MariaDB commit DDL immediately, so a migration that fails halfway there must be repaired by hand: keep them small.

**Upgrading from the previous kit** (own `schema_migrations` runner): back up first. On start, the applied versions are
copied into `goose_db_version`, then only the missing ones run. `schema_migrations` is left untouched. After the upgrade,
going back to the old binary is only safe while no newer migration has been added.

### Tests
```bash
make deps              # once: go mod tidy (creates go.sum, commit it)
make test              # unit tests + repository tests on SQLite
make test-all-db       # starts MySQL, MariaDB and PostgreSQL with Docker and runs the repository tests on them too
```

## Notes
- Upgrading a MySQL database from an earlier version: migration `00002_username.sql` gives current users a placeholder username (`user` + 10 characters of their id); change it in the profile or with `UPDATE users SET username='...' WHERE email='...'`.
- Failed-login counters follow the account, so alternating between username and email gives no extra attempts.
- Captcha tokens are single use; the UI re-solves after each submit.
- 2FA setup shows the secret and an `otpauth://` link (no QR image).
- Commit `backend/go.sum` and `frontend/package-lock.json` after the first successful build. Dependency versions in `go.mod` / `package.json` were not resolved offline: `go mod tidy` and `npm install` fix them.
