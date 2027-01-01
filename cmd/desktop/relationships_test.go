// 亲属关系与生效日期测试。Family links and effective dates tests.

package main

import (
	"path/filepath"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/person"
)

func TestRelationshipLifecycle(t *testing.T) {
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
	closeDB := start()
	const password = "synthetic relation example"
	key := a.Create(password, password).Token
	add := func(name string) string {
		r := a.SavePerson(key, person.Profile{Name: name})
		if r.Person == nil {
			t.Fatal(r.Code)
		}
		return r.Person.ID
	}
	x, y, z := add("知夏"), add("知夏"), add("望月")
	link := person.Relationship{FromID: x, ToID: y, Kind: "parent", Status: "uncertain"}
	denied := func(token string) {
		t.Helper()
		if a.Relationships(token, x) != (Reply{Code: "locked"}) || a.SaveRelationship(token, link) != (Reply{Code: "locked"}) {
			t.Fatal("unauthorized relationship access")
		}
	}
	denied("")
	denied("fake")
	save := func(r person.Relationship) person.Relationship {
		t.Helper()
		reply := a.SaveRelationship(key, r)
		if reply.Code != "ok" || reply.Relationship == nil || reply.Relationship.ID == "" {
			t.Fatal(reply.Code)
		}
		return *reply.Relationship
	}
	expect := func(id string, want person.Relationship) {
		t.Helper()
		result := a.Relationships(key, id)
		if result.Relationships == nil || len(*result.Relationships) != 1 || (*result.Relationships)[0] != want {
			t.Fatal("incorrect relationship")
		}
	}
	for _, tc := range []struct{ field, value, code string }{
		{"to", x, "selfLink"}, {"to", "missing", "missingPerson"}, {"kind", "owner", "badRelationship"},
		{"status", "admin", "badRelationship"}, {"start", "2023-02-29", "badPeriod"},
	} {
		bad := link
		switch tc.field {
		case "to":
			bad.ToID = tc.value
		case "kind":
			bad.Kind = tc.value
		case "status":
			bad.Status = tc.value
		case "start":
			bad.Start = tc.value
		}
		if r := a.SaveRelationship(key, bad); r != (Reply{Code: tc.code}) {
			t.Fatalf("%s: %s", tc.field, r.Code)
		}
	}
	first := save(link)
	expect(x, first)
	expect(y, first)
	if a.SaveRelationship(key, link).Code != "duplicateLink" {
		t.Fatal("duplicate link")
	}
	second := save(person.Relationship{FromID: y, ToID: z, Kind: "adoptive", Status: "confirmed", Start: "约 1990 年"})
	if a.SaveRelationship(key, person.Relationship{FromID: z, ToID: x, Kind: "step", Status: "uncertain"}).Code != "ancestorCycle" {
		t.Fatal("cycle accepted")
	}
	third := save(person.Relationship{FromID: x, ToID: z, Kind: "spouse", Status: "confirmed"})
	third.FromID, third.ToID, third.Kind = z, x, "parent"
	if a.SaveRelationship(key, third).Code != "ancestorCycle" {
		t.Fatal("cyclic update accepted")
	}
	third.Kind, third.Start, third.End = "formerSpouse", "1992", "1998"
	changed := save(third)
	if changed.ID != third.ID || changed.Revision != 2 {
		t.Fatal("failed edit changed prior revision")
	}
	if a.SaveRelationship(key, third).Code != "conflict" {
		t.Fatal("stale write")
	}
	if a.SaveRelationship(key, person.Relationship{FromID: changed.ToID, ToID: changed.FromID, Kind: changed.Kind, Status: "uncertain", Start: changed.Start, End: changed.End}).Code != "duplicateLink" {
		t.Fatal("reversed duplicate")
	}
	a.Lock()
	denied(key)
	closeDB()
	closeDB = start()
	defer closeDB()
	denied(key)
	key = a.Unlock(password).Token
	list := a.Relationships(key, y)
	if list.Relationships == nil || len(*list.Relationships) != 2 {
		t.Fatal("lost links")
	}
	got := map[person.Relationship]bool{}
	for _, r := range *list.Relationships {
		got[r] = true
	}
	if !got[first] || !got[second] {
		t.Fatal("lost uncertainty, direction or date")
	}
	first.FromID, first.ToID, first.Status = y, x, "confirmed"
	revised := save(first)
	if revised.ID != first.ID || revised.FromID != y || revised.ToID != x {
		t.Fatal("could not reverse a link")
	}
}
