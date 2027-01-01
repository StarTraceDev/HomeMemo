// 录音导入与受控播放测试。Recording import and authorized playback tests.

package database

import (
	"path/filepath"
	"testing"

	"github.com/StarTraceDev/HomeMemo/migrations"
)

func TestRecordingMigration(t *testing.T) {
	settings, path := fixture(t)
	ctx := t.Context()
	previous := migrations.SQL()[:5]
	db, err := open(ctx, writer(t, settings), previous)
	if err != nil {
		t.Fatal(err)
	}
	archive := scalar(t, db.sql, "SELECT id FROM archive")
	const owner = "0123456789abcdef0123456789abcdef"
	const id = "01234567-89ab-cdef-0123-456789abcdef"
	if _, err := db.sql.Exec(`INSERT INTO account(id,archive_id,role,profile,salt,verifier) VALUES(?,?,'admin','argon2id-v19-m65536-t3-p1',randomblob(16),randomblob(32))`, owner, archive); err != nil {
		t.Fatal(err)
	}
	if _, err := db.sql.Exec(`INSERT INTO blob VALUES(lower(hex(zeroblob(32))),100,'png',40,20);
 INSERT INTO asset(rowid,id,owner_id,digest,original_name) SELECT 77,?,?,digest,'sample.png' FROM blob`, id, owner); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	list, err := db.Photos(ctx, owner)
	if err != nil || len(list) != 1 || list[0].ID != id || list[0].Width != 40 || scalar(t, db.sql, "SELECT rowid FROM asset") != "77" {
		t.Fatal("photo changed")
	}
	if _, _, err := db.OpenRecording(ctx, owner, id); err == nil {
		t.Fatal("photo played as recording")
	}
	files, err := filepath.Glob(filepath.Join(filepath.Dir(path), "before-v5-*.sqlite"))
	if err != nil || len(files) != 1 {
		t.Fatal("missing v5 snapshot")
	}
	backup, err := connect(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	if v, err := validate(ctx, backup, archive, previous); err != nil || v != 5 || scalar(t, backup, "SELECT id FROM asset") != id {
		t.Fatal("invalid v5 rollback")
	}
}
