package dialect

import (
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

// mysqlDialect targets MySQL 8.0.19+ with github.com/go-sql-driver/mysql.
type mysqlDialect struct{}

func (mysqlDialect) Name() string             { return MySQL }
func (mysqlDialect) DriverName() string       { return "mysql" }
func (mysqlDialect) DollarPlaceholders() bool { return false }
func (mysqlDialect) Quote(s string) string    { return quoteWith("`", s) }
func (mysqlDialect) DefaultPort() string      { return "3306" }
func (mysqlDialect) UseReturning() bool       { return false }
func (mysqlDialect) MigrationDir() string     { return "mysql" }

// DSN: UTC, utf8mb4 and sane timeouts. clientFoundRows=true makes RowsAffected count the matched rows, like the
// other engines: without it an UPDATE that changes nothing reports 0 and would look like "not found".
func (mysqlDialect) DSN(p Params) string {
	q := url.Values{}
	q.Set("parseTime", "true")
	q.Set("loc", "UTC")
	q.Set("charset", "utf8mb4")
	q.Set("clientFoundRows", "true")
	q.Set("timeout", "5s")
	q.Set("readTimeout", "30s")
	q.Set("writeTimeout", "30s")
	return fmt.Sprintf("%s:%s@tcp(%s)/%s?%s", p.User, p.Password, net.JoinHostPort(p.Host, p.Port), p.Name, q.Encode())
}

func (mysqlDialect) Pool() Pool { return Pool{MaxOpen: 10, MaxIdle: 5, MaxLifetime: 30 * time.Minute} }

// IsDuplicate matches error 1062 without importing the driver.
func (mysqlDialect) IsDuplicate(err error) bool {
	return err != nil && strings.Contains(err.Error(), "Error 1062")
}

// UpsertClause uses the row alias syntax. MySQL applies it on a conflict with ANY unique key of the table,
// not only the one in conflict. An empty update is a no-op assignment of the key (unlike INSERT IGNORE it
// does not hide other errors).
func (d mysqlDialect) UpsertClause(conflict, update []string) string {
	if len(update) == 0 {
		return d.keepExisting(conflict[0])
	}
	return " AS new_row" + d.duplicateKey(update, func(c string) string { return "new_row." + d.Quote(c) })
}

func (d mysqlDialect) keepExisting(key string) string {
	return " ON DUPLICATE KEY UPDATE " + d.Quote(key) + " = " + d.Quote(key)
}

func (d mysqlDialect) duplicateKey(update []string, incoming func(string) string) string {
	set := make([]string, len(update))
	for i, c := range update {
		set[i] = d.Quote(c) + " = " + incoming(c)
	}
	return " ON DUPLICATE KEY UPDATE " + strings.Join(set, ", ")
}

func (mysqlDialect) TableExistsQuery() string {
	return "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = ?"
}

// mariadbDialect is MariaDB 10.6+: same driver and schema as MySQL, but it has no row alias in upserts.
type mariadbDialect struct{ mysqlDialect }

func (mariadbDialect) Name() string { return MariaDB }

func (d mariadbDialect) UpsertClause(conflict, update []string) string {
	if len(update) == 0 {
		return d.keepExisting(conflict[0])
	}
	return d.duplicateKey(update, func(c string) string { return "VALUES(" + d.Quote(c) + ")" })
}
