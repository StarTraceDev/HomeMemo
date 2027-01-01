// 曾居地、房屋照片与地址测试。Residence history, photos and addresses tests.

package database

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/migrations"
)

func TestResidenceUpgrade(t *testing.T) {
	ctx := t.Context()
	settings, path := fixture(t)
	previous := migrations.SQL()[:11]
	old, err := open(ctx, writer(t, settings), previous)
	if err != nil {
		t.Fatal(err)
	}
	archive := scalar(t, old.sql, "SELECT id FROM archive")
	p, err := old.SavePerson(ctx, archive, person.Profile{Name: "同名", BirthPlace: "出生地"})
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
	files, err := filepath.Glob(filepath.Join(filepath.Dir(path), "before-v11-*.sqlite"))
	if err != nil || len(files) != 1 {
		t.Fatal("missing rollback copy", err)
	}
	rollback, err := connect(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer rollback.Close()
	if v, err := validate(ctx, rollback, archive, previous); err != nil || v != 11 || scalar(t, rollback, "SELECT id FROM person") != p.ID {
		t.Fatal("rollback", err)
	}
	list, err := db.People(ctx, archive)
	if err != nil || len(list) != 1 || len(list[0].Homes) != 0 {
		t.Fatal("birthplace inferred", err)
	}
	p.Homes = []person.Home{{Name: "年代不详"}, {Name: "第二处", Period: "1990-2000"}, {Name: "第一处", Period: "约 1970 年"}}
	saved, err := db.SavePerson(ctx, archive, p)
	if err != nil || len(saved.Homes) != 3 || saved.Homes[0].Name != "第一处" || saved.Homes[2].Name != "年代不详" {
		t.Fatal("chronology", err)
	}
	if _, err = db.SavePerson(ctx, archive, person.Profile{Name: "同名", Homes: saved.Homes}); !errors.Is(err, person.ErrFields) {
		t.Fatal("foreign residence accepted")
	}
	saved.Homes[0].Period = "1990-1920"
	if _, err = db.SavePerson(ctx, archive, saved); !errors.Is(err, person.ErrDate) {
		t.Fatal("invalid dates", err)
	}
	saved.Homes = []person.Home{}
	if _, err = db.SavePerson(ctx, archive, saved); err != nil || scalar(t, db.sql, "SELECT count(*) FROM residence") != "0" {
		t.Fatal("remove", err)
	}
}
