// 验证回收站、共享原件、快照和故障恢复。Exercise retention and shared-file safety using synthetic data.
package database

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/story"
	"github.com/google/uuid"
)

func TestTrashLifecycle(t *testing.T) {
	ctx := t.Context()
	settings, _ := fixture(t)
	db, err := Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	archive := scalar(t, db.sql, "SELECT id FROM archive")
	owner := strings.Repeat("a", 32)
	digest := strings.Repeat("c", 64)
	first, second := uuid.NewString(), uuid.NewString()
	run := func(q string, args ...any) {
		t.Helper()
		if _, err := db.sql.Exec(q, args...); err != nil {
			t.Fatal(q, err)
		}
	}
	run("INSERT INTO account(id,archive_id,role,profile,salt,verifier) VALUES(?,?,'admin','argon2id-v19-m65536-t3-p1',randomblob(16),randomblob(32))", owner, archive)
	run("INSERT INTO blob VALUES(?,10,'jpeg',2,2,0)", digest)
	for _, id := range []string{first, second} {
		run("INSERT INTO asset(id,owner_id,digest,original_name) VALUES(?,?,?,'photo.jpg')", id, owner, digest)
	}
	person := uuid.NewString()
	run("INSERT INTO person(id,archive_id,name,aliases,bio,notes) VALUES(?,?,'测试','[]','','')", person, archive)
	run("INSERT INTO portrait VALUES(?,'adult',?)", person, first)
	run("INSERT INTO residence VALUES(?,?,'家','','',?)", uuid.NewString(), person, first)
	folder, _ := db.StoragePath()
	original := filepath.Join(folder, "originals", digest)
	preview := filepath.Join(folder, "renditions", digest+"-thumb-v1")
	for _, path := range []string{original, preview} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	e, err := db.SaveStory(ctx, archive, owner, story.Entry{Title: "测试", Body: "正文", Assets: []string{first, second}, Tags: []string{"旧事"}})
	if err != nil {
		t.Fatal(err)
	}
	e, err = db.SaveStory(ctx, archive, owner, e)
	if err != nil {
		t.Fatal(err)
	}
	change := func(action, kind, id string) []TrashItem {
		t.Helper()
		items, err := db.Trash(ctx, archive, owner, TrashRequest{action, kind, id, true})
		if err != nil {
			t.Fatal(action, kind, err)
		}
		return items
	}
	if _, err = db.Trash(ctx, archive, owner, TrashRequest{"move", "asset", first, false}); err == nil {
		t.Fatal("confirmation required")
	}
	if len(change("move", "story", e.ID)) != 1 {
		t.Fatal("missing story")
	}
	if _, err = db.SaveStory(ctx, archive, owner, e); err == nil {
		t.Fatal("edited recycled story")
	}
	if err = rebuildSearch(ctx, db.sql); err != nil {
		t.Fatal(err)
	}
	if scalar(t, db.sql, "SELECT count(*) FROM search_fts WHERE kind='story'") != "0" {
		t.Fatal("reindexed deleted story")
	}
	if _, err = db.Trash(ctx, archive, "another", TrashRequest{"restore", "story", e.ID, true}); err == nil {
		t.Fatal("wrong owner")
	}
	change("restore", "story", e.ID)
	if scalar(t, db.sql, "SELECT count(*) FROM search_fts WHERE kind='story'") != "1" {
		t.Fatal("missing index")
	}
	change("move", "asset", first)
	lib, err := db.Stories(ctx, archive, owner)
	if err != nil || len(lib.Stories) != 1 || len(lib.Stories[0].Assets) != 1 || db.HasAsset(ctx, owner, first) {
		t.Fatal("visibility", lib, err)
	}
	change("restore", "asset", first)
	lib, err = db.Stories(ctx, archive, owner)
	if err != nil || len(lib.Stories[0].Assets) != 2 || lib.Stories[0].Assets[0] != first {
		t.Fatal("links", lib, err)
	}
	change("move", "asset", first)
	change("purge", "asset", first)
	if scalar(t, db.sql, "SELECT count(*) FROM story_asset WHERE position=0") != "2" || scalar(t, db.sql, "SELECT photo FROM residence") != "" || scalar(t, db.sql, "SELECT count(*) FROM portrait") != "0" {
		t.Fatal("links not repaired")
	}
	if _, err = os.Stat(original); err != nil {
		t.Fatal("shared original", err)
	}
	run("INSERT INTO snapshot_item VALUES(?,?)", uuid.NewString(), digest)
	change("move", "asset", second)
	if _, err = db.Trash(ctx, archive, owner, TrashRequest{"purge", "asset", second, true}); !errors.Is(err, ErrTrashPending) {
		t.Fatal("pinned", err)
	}
	run("DELETE FROM snapshot_item")
	change("purge", "asset", second)
	for _, path := range []string{original, preview} {
		if _, err = os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("file retained", path, err)
		}
	}
	change("move", "story", e.ID)
	run("UPDATE trash SET deleted_at=1")
	if _, err = db.Trash(ctx, archive, owner, TrashRequest{"restore", "story", e.ID, true}); err == nil {
		t.Fatal("expired")
	}
	if len(change("list", "", "")) != 0 || scalar(t, db.sql, "SELECT count(*) FROM story_revision") != "0" || scalar(t, db.sql, "SELECT count(*) FROM tag") != "0" {
		t.Fatal("expired story retained")
	}
}
