// Command server is the composition root: it wires the layers together and starts the HTTP server.
//
//	server                       run the API (+ SPA depending on SPA_MODE)
//	server -healthcheck          probe /healthz and exit 0/1 (container HEALTHCHECK)
//	server -migrate              apply pending database migrations and exit
//	server -migrate-status       list the migrations and their state, then exit
//	server -migrate-down         roll back the latest migration and exit (can destroy data)
//	server -create-user          create a verified user (reads FONDASI_PASSWORD, -email, -name, -username); works with REGISTRATION_OPEN=false
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"fondasi/internal/delivery/httpapi"
	"fondasi/internal/infrastructure/captcha"
	"fondasi/internal/infrastructure/config"
	"fondasi/internal/infrastructure/mailer"
	"fondasi/internal/infrastructure/persistence/database"
	"fondasi/internal/infrastructure/persistence/dialect"
	"fondasi/internal/infrastructure/persistence/memory"
	"fondasi/internal/infrastructure/persistence/migrator"
	"fondasi/internal/infrastructure/persistence/repository"
	"fondasi/internal/infrastructure/ratelimit"
	"fondasi/internal/infrastructure/security"
	"fondasi/internal/infrastructure/webui"
	"fondasi/internal/usecase"
)

// stores is what the composition root needs from a persistence adapter.
type stores struct {
	users    usecase.UserRepository
	sessions usecase.SessionRepository
	tokens   usecase.TokenRepository
	recovery usecase.RecoveryCodeRepository
	audit    usecase.AuditRepository
	ping     func(context.Context) error
}

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe /healthz and exit")
	migrateUp := flag.Bool("migrate", false, "apply database migrations and exit")
	migrateDown := flag.Bool("migrate-down", false, "roll back the latest migration and exit (can destroy data)")
	migrateStatus := flag.Bool("migrate-status", false, "show the state of the migrations and exit")
	createUser := flag.Bool("create-user", false, "create a verified user (password from FONDASI_PASSWORD)")
	email := flag.String("email", "", "with -create-user")
	name := flag.String("name", "", "with -create-user")
	username := flag.String("username", "", "with -create-user (default: derived from the email)")
	flag.Parse()

	if *healthcheck {
		c := http.Client{Timeout: 3 * time.Second}
		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}
		resp, err := c.Get("http://127.0.0.1:" + port + "/healthz")
		if err != nil || resp.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	for _, w := range cfg.Warnings {
		logger.Warn("configuration", "warning", w)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if *migrateUp || *migrateDown || *migrateStatus {
		if err := runMigrationCommand(ctx, cfg, logger, *migrateUp, *migrateDown, *migrateStatus); err != nil {
			logger.Error("migration", "err", err)
			os.Exit(1)
		}
		return
	}

	st, closeDB := openStore(ctx, cfg, logger)
	defer closeDB()

	// ---- infrastructure adapters ----
	hasher := security.NewArgon2Hasher(security.Argon2Params{MemoryKiB: cfg.Argon2MemoryKiB, Iterations: cfg.Argon2Iterations,
		Parallelism: 1, SaltLen: 16, KeyLen: 32, MaxParallel: 2}, cfg.PasswordPepper)
	captchaProv, err := captcha.New(captcha.Config{Provider: cfg.CaptchaProvider, SiteKey: cfg.CaptchaSiteKey, Secret: cfg.CaptchaSecret,
		Difficulty: cfg.CaptchaDifficulty, HMACKey: cfg.CaptchaHMACKey})
	if err != nil {
		logger.Error("captcha", "err", err)
		os.Exit(2)
	}
	var mail usecase.Mailer = mailer.Log{App: "Fondasi", Logger: logger}
	if cfg.MailDriver == "smtp" {
		mail = &mailer.SMTP{App: "Fondasi", Host: cfg.SMTPHost, Port: cfg.SMTPPort, User: cfg.SMTPUser, Password: cfg.SMTPPass,
			From: cfg.SMTPFrom, TLS: cfg.SMTPTLS, Logger: logger}
	}
	attempts := ratelimit.NewAttempts()
	limiter := ratelimit.NewLimiter()

	// ---- use cases ----
	auth := usecase.NewAuth(usecase.Deps{
		Users: st.users, Sessions: st.sessions, OneTime: st.tokens, Recovery: st.recovery, Audit: st.audit,
		Hasher: hasher, Crypto: security.Tokens{}, TOTP: security.TOTP{}, Mailer: mail, Captcha: captchaProv, Attempts: attempts,
	}, usecase.AuthConfig{
		BaseURL: cfg.PublicURL, Issuer: "Fondasi", RegistrationOpen: cfg.RegistrationOpen, RequireVerifiedEmail: cfg.RequireVerifiedEmail,
		CaptchaMode: cfg.CaptchaMode, CaptchaAfterFailures: cfg.CaptchaAfter, LockAfterFailures: cfg.LockAfterFailures,
		LockDuration: cfg.LockDuration, SessionIdle: cfg.SessionIdle, SessionAbsolute: cfg.SessionAbsolute,
		ResetTTL: 30 * time.Minute, VerifyTTL: 24 * time.Hour,
	})

	if *createUser {
		pw := os.Getenv("FONDASI_PASSWORD")
		u, err := auth.CreateVerifiedUser(ctx, *name, *username, *email, pw)
		if err != nil {
			fmt.Fprintln(os.Stderr, "create-user:", err)
			os.Exit(1)
		}
		fmt.Println("created user", u.Username, u.Email)
		return
	}

	// ---- delivery ----
	var spa fs.FS
	switch cfg.SPAMode {
	case "embedded":
		spa = webui.FS()
	case "dir":
		spa = os.DirFS(cfg.SPADir)
	}
	handler := httpapi.New(httpapi.Deps{Cfg: cfg, Auth: auth, Captcha: captchaProv, Limiter: limiter, Logger: logger, Ready: st.ping, SPA: spa})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second, // below Traefik's 180 s idle timeout
		MaxHeaderBytes:    16 << 10,
	}

	go janitor(ctx, auth, limiter, attempts)
	go func() {
		logger.Info("listening", "addr", srv.Addr, "env", cfg.Env, "store", cfg.Store, "spa_mode", cfg.SPAMode, "captcha", cfg.CaptchaProvider)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server", "err", err)
			stop()
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
	logger.Info("stopped")
}

func openStore(ctx context.Context, cfg *config.Config, logger *slog.Logger) (*stores, func()) {
	if cfg.Store == "memory" {
		logger.Warn("DB_DRIVER=memory: data is lost on restart")
		m := memory.New()
		return &stores{users: m.Users(), sessions: m.Sessions(), tokens: m.Tokens(), recovery: m.Recovery(), audit: m.AuditLog(),
			ping: func(context.Context) error { return nil }}, func() {}
	}
	db, err := openDatabase(ctx, cfg, logger)
	if err != nil {
		logger.Error("database", "err", err)
		os.Exit(1)
	}
	if cfg.AutoMigrate {
		m, err := migrator.New(db, logger)
		if err == nil {
			err = m.Up(ctx)
		}
		if err != nil {
			logger.Error("migration failed", "err", err)
			os.Exit(1)
		}
	}
	s := repository.NewStore(db)
	return &stores{users: s.Users, sessions: s.Sessions, tokens: s.Tokens, recovery: s.Recovery, audit: s.Audit, ping: db.Ping},
		func() { _ = db.Close() }
}

// openDatabase opens the configured engine and waits until it answers.
func openDatabase(ctx context.Context, cfg *config.Config, logger *slog.Logger) (*database.DB, error) {
	if cfg.Store == dialect.SQLite && cfg.DBDSN == "" {
		if err := os.MkdirAll(filepath.Dir(cfg.SQLitePath), 0o700); err != nil {
			return nil, fmt.Errorf("sqlite: cannot create the data directory: %w", err)
		}
		logger.Info("database", "driver", cfg.Store, "path", cfg.SQLitePath)
	} else if cfg.DBDSN != "" {
		logger.Info("database", "driver", cfg.Store, "source", "DB_DSN") // the DSN holds the password: never log it
	} else {
		logger.Info("database", "driver", cfg.Store, "host", cfg.DBHost, "name", cfg.DBName)
	}
	db, err := database.Open(database.Options{Driver: cfg.Store, DSN: cfg.DBDSN, Params: cfg.DBParams(),
		MaxOpenConns: cfg.DBMaxOpenConns, MaxIdleConns: cfg.DBMaxIdleConns, ConnMaxLifetime: cfg.DBConnMaxLifetime})
	if err != nil {
		return nil, err
	}
	// the database container may still be starting: retry for a while (SQLite answers at once)
	for attempt := 1; ; attempt++ {
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		err = db.Ping(c)
		cancel()
		if err == nil {
			return db, nil
		}
		if attempt == 30 {
			break
		}
		logger.Warn("waiting for the database", "err", err)
		select {
		case <-ctx.Done():
			_ = db.Close()
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	_ = db.Close()
	return nil, fmt.Errorf("database unreachable: %w", err)
}

// runMigrationCommand serves -migrate, -migrate-down and -migrate-status.
func runMigrationCommand(ctx context.Context, cfg *config.Config, logger *slog.Logger, up, down, status bool) error {
	n := 0
	for _, f := range []bool{up, down, status} {
		if f {
			n++
		}
	}
	if n != 1 {
		return errors.New("use only one of -migrate, -migrate-down, -migrate-status")
	}
	if cfg.Store == "memory" {
		return errors.New("DB_DRIVER=memory has no migrations")
	}
	db, err := openDatabase(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer db.Close()
	m, err := migrator.New(db, logger)
	if err != nil {
		return err
	}
	switch {
	case up:
		return m.Up(ctx)
	case down:
		return m.Down(ctx)
	}
	list, err := m.Status(ctx)
	if err != nil {
		return err
	}
	for _, s := range list {
		applied := "-"
		if !s.AppliedAt.IsZero() {
			applied = s.AppliedAt.UTC().Format(time.RFC3339)
		}
		fmt.Printf("%-8s %-20s %s\n", s.State, applied, s.Source.Path)
	}
	return nil
}

// janitor removes expired sessions/tokens and idle limiter entries.
func janitor(ctx context.Context, auth *usecase.Auth, l *ratelimit.Limiter, a *ratelimit.Attempts) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			auth.Cleanup(ctx)
			l.Sweep()
			a.Sweep()
		}
	}
}
