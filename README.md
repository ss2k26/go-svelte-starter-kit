# go-svelte-starter-kit (famku)

Go API + Svelte 5 SPA with accounts and security built in: the starting point for new apps on the
[platform](https://github.com/ss2k26/app). `bin/platform new-app <name> go` downloads this repo into `htdocs/<name>`,
renames `famku` to your app name and creates `app.env` with fresh secrets.

## Features
- **Login**: sign in with **username or email**; usernames are unique, case-insensitive (3-30 chars: a-z 0-9 . _ -), changeable in the profile. Argon2id (+ optional pepper), opaque server-side sessions (`__Host-` cookie, HttpOnly, Secure), idle + absolute timeouts, session list / revoke.
- **Account lockout & rate limiting**: per-IP token buckets (global + stricter on auth routes), failed-login counters per account with captcha escalation, then lock.
- **Captcha**: built-in proof-of-work (no third party, no tracking) or Cloudflare Turnstile / hCaptcha / reCAPTCHA. Modes: `off`, `adaptive`, `always`.
- **2FA**: TOTP (RFC 6238, replay-protected) + 10 single-use recovery codes.
- **E-mail**: verification and password reset with single-use hashed tokens carried in the URL fragment.
- **Hardening**: CSRF token bound to the session, Origin / Fetch-Metadata checks, JSON-only API, body limits, CSP / HSTS / frame / referrer headers, no user enumeration, audit log, trusted-proxy aware client IP.
- **Database**: **SQLite** (default: one file in a volume, no server, pure Go) or **MySQL / MariaDB**; same repository code, separate schema per engine.

## Layout (clean architecture, dependencies point inward)
```
backend/
  cmd/server                      composition root (flags: -healthcheck -migrate -create-user)
  internal/domain                 entities, errors
  internal/usecase                Auth service + ports (interfaces)
  internal/delivery/httpapi       handlers, middleware, SPA serving
  internal/infrastructure         config, persistence/{sqldb,sqlite,mysql,memory}, security, captcha, ratelimit, mailer, webui
frontend/                         Svelte 5 (runes) + Vite + Tailwind v4 + shadcn-svelte style components
app.env.example                   every setting, documented (copied to app.env, git-ignored)
Dockerfile                        node build -> go build -> distroless (static, non-root)
```

## On the platform
```bash
bin/platform new-app myapp go          # downloads this kit, creates htdocs/myapp/app.env + stacks/apps/myapp/compose.yml
bin/platform build-app myapp && bin/platform up myapp
# first user (no e-mail needed): put FAMKU_PASSWORD=... in htdocs/myapp/app.env, restart, then
bin/platform exec myapp app /server -create-user -email you@example.com -name You -username you
# afterwards remove FAMKU_PASSWORD from app.env
```
Settings and secrets live in **`htdocs/myapp/app.env`** next to the code; the stack folder only holds `compose.yml` and the routing `.env`.
Migrations run on start. SQLite data is in the Docker volume `myapp_data` (`/data`).

## Local development (no Docker)
```bash
cd backend && go mod tidy && DB_DRIVER=memory APP_ENV=development go run ./cmd/server     # :8080, data lost on exit
#   or a real file: DB_DRIVER=sqlite SQLITE_PATH=./dev.db APP_ENV=development COOKIE_SECURE=false ...
cd frontend && npm install && npm run dev                                                  # :5173, proxies /api
```
`go test -race ./...` in `backend/`; `npm run test:pow` checks the captcha solver.

## SPA hosting
`SPA_MODE=embedded` (default, one binary) · `dir` (files in `data/spa/<app>`) · `external` (CDN / web hosting; set `CORS_ALLOWED_ORIGINS`, `COOKIE_SAMESITE`, and publish `/config.json` with `{"apiUrl":"https://api.example.com"}` next to the built SPA, or build with `VITE_API_URL`). The `__Host-` cookie requires HTTPS and no Domain, so keep the SPA and API on the same site where possible.

## SQLite or MySQL?
SQLite is the right default for one container: no extra service, a backup is one file, and it comfortably serves thousands of users.
Choose MySQL/MariaDB when you run several replicas or want a shared database server (`DB_DRIVER=mysql`, see `app.env.example`).
Switching later means exporting the users yourself: the two schemas are equivalent but the data is not migrated automatically.
Backup (SQLite, while running): `docker exec` is not available in the distroless image, so back up the volume:
`docker run --rm -v myapp_data:/data -v "$PWD":/b alpine tar czf /b/myapp-data.tgz -C /data .` (stop the app first for a perfectly consistent copy; WAL files are in the same folder).

## Notes
- Upgrading a MySQL database from an earlier version: migration `0002_username.sql` gives current users a placeholder username (`user` + 10 characters of their id); change it in the profile or with `UPDATE users SET username='...' WHERE email='...'`.
- Failed-login counters follow the account, so alternating between username and email gives no extra attempts.
- Captcha tokens are single use; the UI re-solves after each submit.
- 2FA setup shows the secret and an `otpauth://` link (no QR image).
- Commit `backend/go.sum` and `frontend/package-lock.json` after the first successful build. Dependency versions in `go.mod` / `package.json` were not resolved offline: `go mod tidy` and `npm install` fix them.
