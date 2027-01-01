// 家庭故事和有序附件测试。Family stories and ordered attachments tests.

package database

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/story"
	"github.com/StarTraceDev/HomeMemo/migrations"
)

func TestStoryMigrationAndRevisions(t *testing.T) {
	ctx := t.Context()
	settings, path := fixture(t)
	previous := migrations.SQL()[:6]
	old, err := open(ctx, writer(t, settings), previous)
	if err != nil {
		t.Fatal(err)
	}
	archive := scalar(t, old.sql, "SELECT id FROM archive")
	const owner = "0123456789abcdef0123456789abcdef"
	const id = "01234567-89ab-cdef-0123-456789abcdef"
	if _, err := old.sql.Exec(`INSERT INTO account(id,archive_id,role,profile,salt,verifier) VALUES(?,?,'admin','argon2id-v19-m65536-t3-p1',randomblob(16),randomblob(32))`, owner, archive); err != nil {
		t.Fatal(err)
	}
	if _, err := old.sql.Exec(`INSERT INTO blob VALUES(lower(hex(zeroblob(32))),100,'wav',0,0);
 INSERT INTO asset(id,owner_id,digest,original_name) SELECT ?,?,digest,'demo.wav' FROM blob`, id, owner); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	files, err := filepath.Glob(filepath.Join(filepath.Dir(path), "before-v6-*.sqlite"))
	if err != nil || len(files) != 1 {
		t.Fatal("missing snapshot")
	}
	backup, err := connect(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	if v, err := validate(ctx, backup, archive, previous); err != nil || v != 6 || scalar(t, backup, "SELECT id FROM asset") != id {
		t.Fatal("invalid v6 snapshot")
	}
	e := story.Entry{Title: "老屋", Body: "第一个版本", Place: "山村", Date: "约 1990 年", Assets: []string{id}}
	saved, err := db.SaveStory(ctx, archive, owner, e)
	if err != nil {
		t.Fatal(err)
	}
	if scalar(t, db.sql, "SELECT json_extract(occurred,'$.precision') FROM story_revision") != "circa-year" {
		t.Fatal("lost precision")
	}
	other, err := db.Stories(ctx, archive, "other")
	if err != nil || len(other.Media) != 0 || len(other.Stories) != 0 {
		t.Fatal("private story")
	}
	if _, err := db.SaveStory(ctx, archive, "other", saved); !errors.Is(err, story.ErrConflict) {
		t.Fatal("wrong owner")
	}
	for _, bad := range []story.Entry{
		{Title: "a", Body: "b", People: []string{id}},
		{Title: "a", Body: "b", Narrator: id},
		{Title: "a", Body: "b", Assets: []string{id, id}},
	} {
		if _, err := db.SaveStory(ctx, archive, owner, bad); !errors.Is(err, story.ErrReference) {
			t.Fatal("invalid reference", err)
		}
	}
	if scalar(t, db.sql, "SELECT count(*) FROM story") != "1" {
		t.Fatal("partial story")
	}
	results := make(chan error, 2)
	for _, text := range []string{"新版甲", "新版乙"} {
		go func() {
			edit := saved
			edit.Body = text
			edit.Place = "山村旧宅"
			edit.Date = ""
			edit.Assets = nil
			_, err := db.SaveStory(ctx, archive, owner, edit)
			results <- err
		}()
	}
	a, b := <-results, <-results
	if !(a == nil && errors.Is(b, story.ErrConflict) || b == nil && errors.Is(a, story.ErrConflict)) {
		t.Fatalf("concurrent revisions: %v %v", a, b)
	}
	for query, want := range map[string]string{
		"SELECT count(*) FROM story_revision":                                              "2",
		"SELECT body FROM story_revision WHERE revision=1":                                 e.Body,
		"SELECT count(DISTINCT place_id) FROM story_revision":                              "1",
		"SELECT json_extract(occurred,'$.precision') FROM story_revision WHERE revision=2": "unknown",
		"SELECT asset_id FROM story_asset WHERE revision=1":                                id,
		"SELECT count(*) FROM story_asset WHERE revision=2":                                "0",
		"SELECT count(*) FROM asset":                                                       "1",
	} {
		if scalar(t, db.sql, query) != want {
			t.Fatal(query)
		}
	}
}
