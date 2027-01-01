// 分组时间线与检索结果测试。Timeline groups and search results tests.

package main

import (
	"path/filepath"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/story"
	"github.com/StarTraceDev/HomeMemo/internal/timeline"
)

func TestTimelineSearchPermissions(t *testing.T) {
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
	const pass = "synthetic archive administrator"
	const phrase = "synthetic viewer passphrase"
	token := a.Create(pass, pass).Token
	me := a.SavePerson(token, person.Profile{Name: "晚辈"}).Person
	viewer := a.SavePerson(token, person.Profile{Name: "成员"}).Person
	grandma := a.SavePerson(token, person.Profile{Name: "林秀兰", Aliases: []string{"奶奶"}}).Person
	if a.BindOwner(token, me.ID, true).Code != "ok" || a.VerifyMember(token, viewer.ID, "viewer", phrase, phrase, true).Code != "ok" {
		t.Fatal("member setup")
	}
	save := func(e story.Entry) story.Entry {
		t.Helper()
		r := a.SaveStory(token, e)
		if r.Code != "ok" || r.Story == nil {
			t.Fatal("save story", r.Code)
		}
		return *r.Story
	}
	shared := save(story.Entry{Title: "公开故事", Body: "奶奶做的饭", Date: "约 1990 年", People: []string{grandma.ID}, Tags: []string{"厨房"}})
	hidden := save(story.Entry{Title: "私密故事", Body: "奶奶的信", Date: "1991", People: []string{grandma.ID}, Tags: []string{"厨房", "秘密"}})
	linked := save(story.Entry{Title: "只关联人物", Body: "院子里", Narrator: grandma.ID, Tags: []string{"院子"}})
	share := func(id string, rule audience.Rule) {
		t.Helper()
		item := audience.Selection{Kind: "story", ID: id, Rule: rule}
		preview := a.PreviewAudience(token, item)
		if preview.Code != "ok" || preview.Selection == nil {
			t.Fatal("preview", preview.Code)
		}
		if r := a.SaveAudience(token, *preview.Selection, true); r.Code != "ok" {
			t.Fatal("save audience", r.Code)
		}
	}
	toViewer := audience.Rule{Mode: "people", Add: []string{viewer.ID}}
	share(shared.ID, toViewer)
	share(linked.ID, toViewer)
	lib := a.Stories(token).Library
	if lib == nil || len(lib.Stories) != 3 || len(lib.Stories[0].Tags) != 1 {
		t.Fatal("tags not returned in library")
	}

	admin := a.Timeline(token, "family", "")
	if admin.Code != "ok" || admin.Timeline == nil || admin.Timeline.Total != 3 || len(admin.Timeline.Groups) != 2 || len(admin.Timeline.Unknown) != 1 {
		t.Fatalf("admin timeline: %+v", admin)
	}
	if admin.Timeline.Groups[0].Year != 1990 || admin.Timeline.Groups[0].Entries[0].Date != "约 1990 年" {
		t.Fatalf("date precision: %+v", admin.Timeline.Groups)
	}
	byPerson := a.Timeline(token, "person", grandma.ID)
	if byPerson.Code != "ok" || byPerson.Timeline.Total != 3 {
		t.Fatalf("person timeline: %+v", byPerson)
	}
	search := a.Search(token, timeline.Query{Text: "奶奶"})
	if search.Code != "ok" || search.Search == nil || len(search.Search.People) != 1 || search.Search.Total != 3 {
		t.Fatalf("admin search: %+v", search)
	}
	if r := a.Search(token, timeline.Query{Text: "奶奶", Tag: "秘密"}); r.Code != "ok" || r.Search.Total != 1 || r.Search.Stories[0].ID != hidden.ID {
		t.Fatalf("combined admin search: %+v", r)
	}
	if r := a.Search(token, timeline.Query{Text: "高"}); r.Code != "ok" || len(r.Search.People) != 0 || r.Search.Total != 0 {
		t.Fatalf("single character miss: %+v", r)
	}
	if r := a.Search(token, timeline.Query{Text: "a\nb"}); r.Code != "badQuery" {
		t.Fatalf("invalid query code: %s", r.Code)
	}
	if r := a.Timeline(token, "person", "missing"); r.Code != "badQuery" {
		t.Fatalf("invalid person code: %s", r.Code)
	}

	a.Lock()
	unlock := a.UnlockMember("viewer", phrase)
	if unlock.Code != "ok" {
		t.Fatal(unlock.Code)
	}
	key := unlock.Token
	memberView := a.Timeline(key, "family", "")
	if memberView.Code != "ok" || memberView.Timeline == nil || memberView.Timeline.Total != 2 || len(memberView.Timeline.Unknown) != 1 || memberView.Timeline.Unknown[0].ID != linked.ID {
		t.Fatalf("member timeline: %+v", memberView)
	}
	memberSearch := a.Search(key, timeline.Query{Text: "奶奶"})
	if memberSearch.Code != "ok" || memberSearch.Search == nil || memberSearch.Search.Total != 1 || len(memberSearch.Search.People) != 0 || memberSearch.Search.Stories[0].ID != shared.ID {
		t.Fatalf("member search: %+v", memberSearch)
	}
	if counts := memberSearch.Search.Tags; len(counts) != 1 || counts[0].Name != "厨房" || counts[0].Count != 1 {
		t.Fatalf("member tag counts: %+v", counts)
	}
	if r := a.Search(key, timeline.Query{Tag: "秘密"}); r.Code != "ok" || r.Search.Total != 0 || len(r.Search.Stories) != 0 {
		t.Fatalf("hidden tag leaked: %+v", r)
	}
	if r := a.Timeline(key, "person", grandma.ID); r.Code != "badQuery" {
		t.Fatalf("member person scope accepted: %s", r.Code)
	}
	if r := a.Search(key, timeline.Query{Person: grandma.ID}); r.Code != "badQuery" {
		t.Fatalf("member person filter accepted: %s", r.Code)
	}
	// 管理员撤权后，成员重新登录即看到同步减少的结果与计数。
	a.Lock()
	adminAgain := a.Unlock(pass)
	if adminAgain.Code != "ok" {
		t.Fatal(adminAgain.Code)
	}
	token = adminAgain.Token
	share(shared.ID, audience.Rule{Mode: "private"})
	a.Lock()
	unlock = a.UnlockMember("viewer", phrase)
	if unlock.Code != "ok" {
		t.Fatal(unlock.Code)
	}
	key = unlock.Token
	revoked := a.Search(key, timeline.Query{Text: "奶奶"})
	if revoked.Code != "ok" || revoked.Search.Total != 0 || len(revoked.Search.Tags) != 0 {
		t.Fatalf("revoked search: %+v", revoked)
	}
	remaining := a.Timeline(key, "family", "")
	if remaining.Code != "ok" || remaining.Timeline.Total != 1 || len(remaining.Timeline.Tags) != 1 || remaining.Timeline.Tags[0].Name != "院子" {
		t.Fatalf("revoked timeline: %+v", remaining)
	}
	a.Lock()
	if r := a.Search(key, timeline.Query{Text: "奶奶"}); r.Code != "locked" {
		t.Fatalf("old session: %s", r.Code)
	}
	if r := a.Timeline(key, "family", ""); r.Code != "locked" {
		t.Fatalf("old session timeline: %s", r.Code)
	}
}
