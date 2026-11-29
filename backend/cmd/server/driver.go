package main

import (
	_ "github.com/go-sql-driver/mysql" // registers the "mysql" database/sql driver
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver (PostgreSQL)
	_ "modernc.org/sqlite"             // registers the "sqlite" driver (pure Go, no cgo: the static binary and distroless image keep working)
)
