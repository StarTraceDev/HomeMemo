// 按版本嵌入数据库迁移。Embedded schema migrations in order.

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

//go:embed 007_story.sql
var story string

//go:embed 008_snapshot.sql
var snapshot string

//go:embed 009_audience.sql
var audience string

//go:embed 010_branch.sql
var branch string

//go:embed 011_portrait.sql
var portrait string

//go:embed 012_residence.sql
var residence string

//go:embed 013_tags.sql
var tags string

//go:embed 014_video.sql
var video string

//go:embed 015_upload.sql
var upload string

//go:embed 016_trash.sql
var trash string

//go:embed 017_recovery.sql
var recovery string

//go:embed 018_handover.sql
var handover string

// SQL returns the migration scripts in order, starting with schema version 1.
func SQL() []string {
	return []string{archive, account, person, relationship, photo, recording, story, snapshot, audience, branch, portrait, residence, tags, video, upload, trash, recovery, handover}
}
