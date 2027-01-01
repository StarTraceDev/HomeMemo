// 分期肖像与照片关联测试。Portraits by life stage and photo references tests.

package database

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/migrations"
)

func TestPortraitMigration(t *testing.T) {
	ctx := t.Context()
	settings, path := fixture(t)
	previous := migrations.SQL()[:10]
	old, err := open(ctx, writer(t, settings), previous)
	if err != nil {
		t.Fatal(err)
	}
	archive := scalar(t, old.sql, "SELECT id FROM archive")
	p, err := old.SavePerson(ctx, archive, person.Profile{Name: "合成人物"})
	if err != nil {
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
	people, err := db.People(ctx, archive)
	if err != nil || len(people) != 1 || people[0].ID != p.ID || len(people[0].Portraits) != 0 {
		t.Fatal("migration changed profile", err)
	}
	files, err := filepath.Glob(filepath.Join(filepath.Dir(path), "before-v10-*.sqlite"))
	if err != nil || len(files) != 1 {
		t.Fatal("missing rollback copy", err)
	}
	rollback, err := connect(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer rollback.Close()
	if v, err := validate(ctx, rollback, archive, previous); err != nil || v != 10 || scalar(t, rollback, "SELECT id FROM person") != p.ID {
		t.Fatal("rollback failed", err)
	}
	for _, stage := range []string{"other", "senior"} {
		p.Portraits = map[string]string{stage: "8db38a76-fb0c-43ab-93f8-90b9eb12fc88"}
		if _, err := db.SavePerson(ctx, archive, p); !errors.Is(err, person.ErrFields) {
			t.Fatal("invalid link accepted", err)
		}
	}
}
