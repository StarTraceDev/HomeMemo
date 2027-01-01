// 支系授权及操作记录测试。Branch permissions and audit history tests.

package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/story"
)

func TestBranchManagement(t *testing.T) {
	settings := filepath.Join(t.TempDir(), "settings")
	if err := location.Save(settings, filepath.Join(t.TempDir(), "archive"), ""); err != nil {
		t.Fatal(err)
	}
	w, err := location.Acquire(settings)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(t.Context(), w)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var a Access
	a.attach(db)
	defer a.detach()
	const password = "synthetic administrator sample"
	const phrase = "synthetic viewer example"
	token := a.Create(password, password).Token
	ids := []string{}
	for range 5 {
		ids = append(ids, a.SavePerson(token, person.Profile{Name: "合成人物", Notes: "秘密"}).Person.ID)
	}
	a.BindOwner(token, ids[0], true)
	a.SaveStory(token, story.Entry{Title: "秘密", Body: "秘密正文"})
	for i, name := range []string{"alpha", "beta"} {
		if r := a.VerifyMember(token, ids[i+1], name, phrase, phrase, true); r.Code != "ok" {
			t.Fatal(r.Code)
		}
	}
	links := []person.Relationship{}
	for _, edge := range [][2]int{{0, 1}, {0, 2}, {1, 3}, {2, 4}} {
		r := a.SaveRelationship(token, person.Relationship{Kind: "parent", Status: "confirmed", FromID: ids[edge[0]], ToID: ids[edge[1]]})
		links = append(links, *r.Relationship)
	}
	root := ids[1]
	assign := func(from, to string) string { return a.AssignBranch(token, root, from, to, true).Code }
	if a.AssignBranch(token, root, "", root, false).Code == "ok" || assign("", root) != "ok" {
		t.Fatal("confirmation")
	}
	token = a.UnlockMember("alpha", phrase).Token
	list := a.BranchLinks(token).Branch
	if list == nil || len(*list) != 1 || (*list)[0].ID != links[2].ID {
		t.Fatal("scope")
	}
	if assign(root, ids[2]) == "ok" || a.Audiences(token).Code == "ok" || len(a.Shared(token).Library.Stories) != 0 {
		t.Fatal("elevation")
	}
	edit := func(r person.Relationship) string {
		return a.BranchDates(token, root, r.ID, r.Revision, "约 1990 年", "").Code
	}
	if edit(links[3]) == "ok" || edit(links[0]) == "ok" || edit(links[2]) != "ok" || edit(links[2]) == "ok" {
		t.Fatal("dates")
	}
	token = a.Unlock(password).Token
	if assign(root, ids[4]) == "ok" || assign("", ids[2]) == "ok" || assign(root, ids[2]) != "ok" {
		t.Fatal("handover")
	}
	offers := a.Offers(token, "", "list", false).Offers
	if offers == nil || len(*offers) != 1 {
		t.Fatal("missing offer")
	}
	// 撤销后旧邀请不能因再次提名而复活。A replacement offer must not revive an earlier invitation.
	revoked := (*offers)[0].ID
	if a.Offers(token, revoked, "cancel", true).Code != "ok" || assign(root, ids[2]) != "ok" {
		t.Fatal("withdraw and nominate")
	}
	offers = a.Offers(token, "", "list", false).Offers
	if offers == nil || len(*offers) != 1 || (*offers)[0].ID == revoked || (*offers)[0].Count != 1 {
		t.Fatal("replacement scope")
	}
	id := (*offers)[0].ID
	if a.Offers(token, id, "accept", true).Code == "ok" {
		t.Fatal("self acceptance")
	}
	token = a.UnlockMember("alpha", phrase).Token
	if a.Offers(token, id, "accept", true).Code == "ok" || len(*a.BranchLinks(token).Branch) != 1 {
		t.Fatal("premature transfer")
	}
	token = a.UnlockMember("beta", phrase).Token
	if a.Offers(token, revoked, "accept", true).Code == "ok" || len(*a.BranchLinks(token).Branch) != 0 {
		t.Fatal("revoked invitation")
	}
	if a.Offers(token, id, "accept", false).Code == "ok" || a.Offers(token, id, "accept", true).Code != "ok" || a.Offers(token, id, "accept", true).Code == "ok" {
		t.Fatal("acceptance")
	}
	token = a.Unlock(password).Token
	d := a.Audiences(token).Directory
	if len(d.Events) != 3 || len(d.Managers) != 1 || d.Managers[0].Manager != ids[2] {
		t.Fatal("audit")
	}
	data, _ := json.Marshal(d.Events)
	for _, s := range []string{"秘密", "1990", "合成人物", password, phrase, token} {
		if strings.Contains(string(data), s) {
			t.Fatal("audit leak")
		}
	}
	token = a.UnlockMember("alpha", phrase).Token
	links[2].Revision++
	if edit(links[2]) == "ok" {
		t.Fatal("old role")
	}
	token = a.UnlockMember("beta", phrase).Token
	if edit(links[2]) != "ok" {
		t.Fatal("new role")
	}
	token = a.Unlock(password).Token
	if assign(ids[2], "") != "ok" {
		t.Fatal("revoke")
	}
	token = a.UnlockMember("beta", phrase).Token
	if len(*a.BranchLinks(token).Branch) != 0 {
		t.Fatal("revoked")
	}
}
