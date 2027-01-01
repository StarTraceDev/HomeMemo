// 人物档案的查询和编辑测试。Person lookup and editing tests.

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/person"
)

func TestPersonLifecycle(t *testing.T) {
	root := t.TempDir()
	settings := filepath.Join(root, "settings")
	if err := location.Save(settings, filepath.Join(root, "archive"), ""); err != nil {
		t.Fatal(err)
	}
	var a Access
	start := func() func() {
		w, err := location.Acquire(settings)
		if err != nil {
			t.Fatal(err)
		}
		db, err := database.Open(t.Context(), w)
		if err != nil {
			t.Fatal(err)
		}
		a.attach(db)
		return func() {
			a.detach()
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
	stop := start()
	p := person.Profile{Name: "叶知夏", Aliases: []string{"小夏", "阿夏"}, Birth: "约 1990 年", BirthPlace: "云山镇", Notes: "虚构资料"}
	denied := func(token string) {
		t.Helper()
		if a.People(token) != (Reply{Code: "locked"}) || a.SavePerson(token, p) != (Reply{Code: "locked"}) {
			t.Fatal("unprotected people")
		}
	}
	denied("")
	const password = "virtual archive profile test"
	key := a.Create(password, password).Token
	denied("wrong")
	if r := a.People(key); r.Code != "ok" || r.People == nil || len(*r.People) != 0 {
		t.Fatal("expected empty directory")
	}
	for _, bad := range []person.Profile{{Name: "   "}, {Name: "例", Birth: "2023-02-29"}, {Name: "例", Birth: "2001", Death: "1999"}, {Name: "例", Aliases: []string{"a\nb"}}, {Name: strings.Repeat("文", 121)}} {
		if r := a.SavePerson(key, bad); r.Code == "ok" || r.Person != nil {
			t.Fatal("invalid profile accepted")
		}
	}
	save := func(data person.Profile) person.Profile {
		t.Helper()
		r := a.SavePerson(key, data)
		if r.Code != "ok" || r.Person == nil || r.Person.ID == "" {
			t.Fatalf("save failed %s", r.Code)
		}
		return *r.Person
	}
	first := save(p)
	second := save(person.Profile{Name: p.Name})
	if first.ID == second.ID {
		t.Fatal("names merged")
	}
	edited := first
	edited.Aliases = []string{"夏夏"}
	p = save(edited)
	if p.ID != first.ID || p.Revision <= first.Revision {
		t.Fatal("unstable identity")
	}
	if a.SavePerson(key, first).Code != "conflict" {
		t.Fatal("stale write accepted")
	}
	a.Lock()
	denied(key)
	stop()
	stop = start()
	defer stop()
	denied(key)
	key = a.Unlock(password).Token
	r := a.People(key)
	if r.People == nil || len(*r.People) != 2 {
		t.Fatal("lost people")
	}
	for _, got := range *r.People {
		switch got.ID {
		case p.ID:
			if len(got.Aliases) != 1 || got.Aliases[0] != "夏夏" || got.Birth != p.Birth || got.Death != "" || got.BirthPlace != p.BirthPlace || got.Notes != p.Notes {
				t.Fatal("profile did not round trip")
			}
		case second.ID:
			if got.Name != p.Name || len(got.Aliases) > 0 || got.Birth != "" || got.Death != "" {
				t.Fatal("changed other person")
			}
		default:
			t.Fatal("lost identity")
		}
	}
}
