// Package migrations contains the ordered, immutable HomeMemo schema changes.
package migrations

import _ "embed"

//go:embed 001_archive.sql
var archive string

//go:embed 002_account.sql
var account string

//go:embed 003_person.sql
var person string

//go:embed 004_relationship.sql
var relationship string

//go:embed 005_photo.sql
var photo string

//go:embed 006_recording.sql
var recording string

// SQL returns the migration scripts in order, starting with schema version 1.
func SQL() []string { return []string{archive, account, person, relationship, photo, recording} }
