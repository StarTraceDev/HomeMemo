// 人物档案的查询和编辑测试。Person lookup and editing tests.

package database

import (
	"github.com/StarTraceDev/HomeMemo/internal/person"
	"testing"
)

func TestPersonSaveAtomic(t *testing.T) {
	settings, _ := fixture(t)
	ctx := t.Context()
	db, err := Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	archive := scalar(t, db.sql, "SELECT id FROM archive")
	p, err := db.SavePerson(ctx, archive, person.Profile{Name: "知夏", BirthPlace: "春山", Birth: "约 1990 年"})
	if err != nil {
		t.Fatal(err)
	}
	placeID := scalar(t, db.sql, "SELECT id FROM person_place")
	if scalar(t, db.sql, "SELECT json_extract(birth,'$.precision') FROM person") != "circa-year" || scalar(t, db.sql, "SELECT death IS NULL FROM person") != "1" {
		t.Fatal("precision lost")
	}
	_, err = db.sql.Exec("CREATE TRIGGER fail_place BEFORE INSERT ON person_place WHEN NEW.kind='death' BEGIN SELECT RAISE(ABORT,'test'); END")
	if err != nil {
		t.Fatal(err)
	}
	p.Name = "知秋"
	p.BirthPlace = "春山镇"
	p.DeathPlace = "秋山镇"
	if _, err = db.SavePerson(ctx, archive, p); err == nil {
		t.Fatal("unexpected success")
	}
	if scalar(t, db.sql, "SELECT name FROM person") != "知夏" || scalar(t, db.sql, "SELECT name FROM person_place") != "春山" {
		t.Fatal("partial save")
	}
	p.DeathPlace = ""
	if _, err = db.SavePerson(ctx, archive, p); err != nil {
		t.Fatal(err)
	}
	if scalar(t, db.sql, "SELECT id FROM person_place") != placeID {
		t.Fatal("place id changed")
	}
}
