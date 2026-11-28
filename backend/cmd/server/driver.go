package main

import (
	_ "github.com/go-sql-driver/mysql" // registers the "mysql" database/sql driver
	_ "modernc.org/sqlite"             // registers the "sqlite" driver (pure Go, no cgo: the static binary and distroless image keep working)
)
