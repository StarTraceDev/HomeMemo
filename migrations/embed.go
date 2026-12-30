// Package migrations contains the ordered, immutable HomeMemo schema changes.
package migrations

import _ "embed"

//go:embed 001_archive.sql
var archive string

// SQL returns the migration scripts in order, starting with schema version 1.
func SQL() []string { return []string{archive} }
