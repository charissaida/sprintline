// Package migrations menanam berkas migrasi kedua database ke dalam binary.
package migrations

import "embed"

//go:embed sqlite/*.sql postgres/*.sql
var FS embed.FS
