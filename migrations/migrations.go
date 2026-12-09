// Package migrations embeds the SQL migration files so the single
// binary is self-contained: the database schema applies correctly
// regardless of the process working directory or installation layout
// (previously migrations were located on the filesystem at runtime
// and silently skipped when not found, leaving a table-less DB).
package migrations

import "embed"

// FS contains all *.up.sql / *.down.sql migration files in this
// directory, keyed by file name at the FS root.
//
//go:embed *.sql
var FS embed.FS
