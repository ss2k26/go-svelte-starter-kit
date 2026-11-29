// Package migrator applies the embedded migrations with Goose (github.com/pressly/goose/v3, Provider API).
package migrator

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"fondasi/internal/infrastructure/persistence/database"
	"fondasi/internal/infrastructure/persistence/dialect"
	"fondasi/internal/infrastructure/persistence/migrations"
)

// Migrator runs the migrations of one database.
type Migrator struct {
	db     *database.DB
	goose  goose.Dialect
	locker lock.SessionLocker // nil for SQLite (one process owns the file)
	p      *goose.Provider
	log    *slog.Logger
}

// New prepares the Goose provider for the engine of db.
func New(db *database.DB, log *slog.Logger) (*Migrator, error) {
	m := &Migrator{db: db, log: log}
	var err error
	switch db.Dialect().Name() {
	case dialect.SQLite:
		m.goose = goose.DialectSQLite3
	case dialect.MySQL, dialect.MariaDB:
		m.goose, m.locker = goose.DialectMySQL, mysqlLocker{}
	case dialect.Postgres:
		m.goose = goose.DialectPostgres
		if m.locker, err = lock.NewPostgresSessionLocker(); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("migrator: no Goose dialect for %q", db.Dialect().Name())
	}
	fsys, err := migrations.FS(db.Dialect().MigrationDir())
	if err != nil {
		return nil, err
	}
	var opts []goose.ProviderOption
	if m.locker != nil { // serialises replicas that start together
		opts = append(opts, goose.WithSessionLocker(m.locker))
	}
	if m.p, err = goose.NewProvider(m.goose, db.SQL(), fsys, opts...); err != nil {
		return nil, fmt.Errorf("migrator: %w", err)
	}
	return m, nil
}

// Up applies all pending migrations.
func (m *Migrator) Up(ctx context.Context) error {
	if err := m.adoptLegacy(ctx); err != nil {
		return fmt.Errorf("migrator: adopting schema_migrations: %w", err)
	}
	results, err := m.p.Up(ctx)
	for _, r := range results {
		m.log.Info("migration applied", "version", r.Source.Version, "file", r.Source.Path, "took", r.Duration.String())
	}
	return err
}

// Down rolls back the latest applied migration. It can destroy data: for development and planned rollbacks.
func (m *Migrator) Down(ctx context.Context) error {
	if err := m.adoptLegacy(ctx); err != nil {
		return fmt.Errorf("migrator: adopting schema_migrations: %w", err)
	}
	r, err := m.p.Down(ctx)
	if err != nil {
		return err
	}
	m.log.Info("migration rolled back", "version", r.Source.Version, "file", r.Source.Path)
	return nil
}

// Status lists every migration with its state.
func (m *Migrator) Status(ctx context.Context) ([]*goose.MigrationStatus, error) {
	if err := m.adoptLegacy(ctx); err != nil {
		return nil, fmt.Errorf("migrator: adopting schema_migrations: %w", err)
	}
	return m.p.Status(ctx)
}
