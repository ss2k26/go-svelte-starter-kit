// Package migrations embeds the Goose SQL migrations. There is one directory per SQL flavour (mariadb uses mysql).
//
// Adding a migration: create a file with the same version number and name in EVERY directory
// (e.g. 00003_add_products.sql), with "-- +goose Up" and "-- +goose Down" sections. A test checks that the
// directories stay in step.
package migrations

import (
	"embed"
	"io/fs"
)

//go:embed sqlite/*.sql mysql/*.sql postgres/*.sql
var files embed.FS

// FS returns the migrations of one directory (see dialect.Dialect.MigrationDir).
func FS(dir string) (fs.FS, error) { return fs.Sub(files, dir) }
