// 亲属关系与生效日期测试。Family links and effective dates tests.

package database

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/migrations"
)

func TestRelationshipMigration(t *testing.T) {
	settings, path := fixture(t)
	ctx := t.Context()
	old := migrations.SQL()[:3]
	db, err := open(ctx, writer(t, settings), old)
	if err != nil {
		t.Fatal(err)
	}
	archive := scalar(t, db.sql, "SELECT id FROM archive")
	var ids []string
	for range 2 {
		p, err := db.SavePerson(ctx, archive, person.Profile{Name: "知夏"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if scalar(t, db.sql, "SELECT count(*) FROM relationship") != "0" {
		t.Fatal("inferred relationship")
	}
	files, err := filepath.Glob(filepath.Join(filepath.Dir(path), "before-v3-*.sqlite"))
	if err != nil || len(files) != 1 {
		t.Fatal("missing snapshot")
	}
	backup, err := connect(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	if v, err := validate(ctx, backup, archive, old); err != nil || v != 3 || scalar(t, backup, "SELECT count(*) FROM person") != "2" {
		t.Fatal("invalid snapshot")
	}
	var wg sync.WaitGroup
	var errs [2]error
	for i := range 2 {
		wg.Go(func() {
			_, errs[i] = db.SaveRelationship(ctx, archive, person.Relationship{FromID: ids[i], ToID: ids[1-i], Kind: "parent", Status: "confirmed"})
		})
	}
	wg.Wait()
	if errs[0] != nil {
		errs[0], errs[1] = errs[1], errs[0]
	}
	if errs[0] != nil || !errors.Is(errs[1], person.ErrCycle) || scalar(t, db.sql, "SELECT count(*) FROM relationship") != "1" {
		t.Fatal("concurrent cycle")
	}
}

func TestRelationshipPathsAndPeriods(t *testing.T) {
	settings, _ := fixture(t)
	ctx := t.Context()
	db, err := Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	archive := scalar(t, db.sql, "SELECT id FROM archive")
	var ids []string
	for _, name := range []string{"甲", "乙", "丙", "丁", "戊"} {
		p, err := db.SavePerson(ctx, archive, person.Profile{Name: name})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	link := func(from, to int, kind, start, end string, want error) {
		t.Helper()
		r := person.Relationship{FromID: ids[from], ToID: ids[to], Kind: kind, Status: "uncertain", Start: start, End: end}
		if _, err := db.SaveRelationship(ctx, archive, r); !errors.Is(err, want) {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	link(0, 1, "biological", "", "", nil)
	link(0, 2, "step", "", "", nil)
	link(1, 3, "foster", "1990", "1999", nil)
	link(2, 3, "adoptive", "", "", nil)
	link(3, 0, "parent", "", "", person.ErrCycle)
	link(1, 2, "halfSibling", "", "", nil)
	link(2, 1, "halfSibling", "", "", person.ErrDuplicate)
	link(0, 4, "formerSpouse", "1971", "1969", person.ErrPeriod)
	link(0, 4, "formerSpouse", "1971", "1981", nil)
	link(4, 0, "formerSpouse", "1990", "1992", nil)
	link(0, 4, "spouse", "2000", "", nil)
	link(1, 4, "unknown", "", "", nil)
	if scalar(t, db.sql, "SELECT count(*) FROM relationship") != "9" {
		t.Fatal("unexpected relationship count")
	}
	if scalar(t, db.sql, "SELECT count(*) FROM account") != "0" {
		t.Fatal("relationship granted access")
	}
}
