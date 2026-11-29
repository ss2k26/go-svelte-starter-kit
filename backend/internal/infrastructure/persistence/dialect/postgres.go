package dialect

import (
	"errors"
	"net"
	"net/url"
	"time"
)

// postgresDialect targets PostgreSQL 13+ with github.com/jackc/pgx/v5/stdlib (driver "pgx").
type postgresDialect struct{}

func (postgresDialect) Name() string             { return Postgres }
func (postgresDialect) DriverName() string       { return "pgx" }
func (postgresDialect) DollarPlaceholders() bool { return true }
func (postgresDialect) Quote(s string) string    { return quoteWith(`"`, s) }
func (postgresDialect) DefaultPort() string      { return "5432" }
func (postgresDialect) UseReturning() bool       { return true }
func (postgresDialect) MigrationDir() string     { return "postgres" }

func (postgresDialect) DSN(p Params) string {
	mode := p.SSLMode
	if mode == "" {
		mode = "prefer"
	}
	q := url.Values{}
	q.Set("sslmode", mode)
	q.Set("connect_timeout", "5")
	q.Set("timezone", "UTC")
	u := url.URL{Scheme: "postgres", User: url.UserPassword(p.User, p.Password), Host: net.JoinHostPort(p.Host, p.Port),
		Path: "/" + p.Name, RawQuery: q.Encode()}
	return u.String()
}

func (postgresDialect) Pool() Pool {
	return Pool{MaxOpen: 10, MaxIdle: 5, MaxLifetime: 30 * time.Minute}
}

// IsDuplicate matches SQLSTATE 23505 (unique_violation); *pgconn.PgError has this method.
func (postgresDialect) IsDuplicate(err error) bool {
	var e interface{ SQLState() string }
	return errors.As(err, &e) && e.SQLState() == "23505"
}

func (d postgresDialect) UpsertClause(conflict, update []string) string {
	return onConflict(d.Quote, conflict, update)
}

func (postgresDialect) TableExistsQuery() string {
	return "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = ?"
}
