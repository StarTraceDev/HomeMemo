// 分组时间线与检索结果测试。Timeline groups and search results tests.

package database

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
	"github.com/StarTraceDev/HomeMemo/internal/backup"
	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/story"
	"github.com/StarTraceDev/HomeMemo/internal/timeline"
	"github.com/StarTraceDev/HomeMemo/migrations"
)

func tagCounts(tags []timeline.TagCount) map[string]int {
	out := map[string]int{}
	for _, tag := range tags {
		out[tag.Name] = tag.Count
	}
	return out
}

func storyTitles(stories []timeline.Story) []string {
	out := make([]string, 0, len(stories))
	for _, s := range stories {
		out = append(out, s.Title)
	}
	return out
}

func TestTimelineTagsAndSearch(t *testing.T) {
	ctx := t.Context()
	settings, _ := fixture(t)
	db, err := Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	archive := scalar(t, db.sql, "SELECT id FROM archive")
	owner := strings.Repeat("c", 32)
	if _, err := db.sql.Exec("INSERT INTO account(id,archive_id,role,profile,salt,verifier) VALUES(?,?,'admin','argon2id-v19-m65536-t3-p1',randomblob(16),randomblob(32))", owner, archive); err != nil {
		t.Fatal(err)
	}
	grandma, err := db.SavePerson(ctx, archive, person.Profile{Name: "林秀兰", Aliases: []string{"奶奶"}})
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.SavePerson(ctx, archive, person.Profile{Name: "高建国", Aliases: []string{"外公"}})
	if err != nil {
		t.Fatal(err)
	}
	save := func(e story.Entry) story.Entry {
		t.Helper()
		saved, err := db.SaveStory(ctx, archive, owner, e)
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
	s1 := save(story.Entry{Title: "老宅厨房", Body: "奶奶在灶台边做饭", Date: "约 1990 年", Place: "老宅厨房", Narrator: grandma.ID, People: []string{grandma.ID}, Tags: []string{"老宅", "厨房", "老宅"}})
	s2 := save(story.Entry{Title: "春天", Body: "一家人在院子里合影", Date: "1980-1990", Place: "院子", Tags: []string{"老宅"}})
	s3 := save(story.Entry{Title: "未记日期", Body: "只记得一首歌", Tags: []string{"歌"}})
	s4 := save(story.Entry{Title: "农历新年", Body: "包饺子", Date: "农历腊月", Tags: []string{"春节"}})
	s5 := save(story.Entry{Title: "精确一天", Body: "去照相馆", Date: "1990-05-06", Tags: []string{"厨房"}})
	if s3.ID == "" || s4.ID == "" || s5.ID == "" {
		t.Fatal("missing stories")
	}
	if !slices.Equal(s1.Tags, []string{"老宅", "厨房"}) {
		t.Fatalf("tags not normalized: %v", s1.Tags)
	}

	view, err := db.Timeline(ctx, archive, owner, "family", "")
	if err != nil || view.Total != 5 || len(view.Groups) != 2 {
		t.Fatalf("family timeline: %+v %v", view, err)
	}
	if view.Groups[0].Year != 1980 || view.Groups[1].Year != 1990 || !slices.Equal(storyTitles(view.Groups[1].Entries), []string{"精确一天", "老宅厨房"}) {
		t.Fatalf("timeline order: %+v", view.Groups)
	}
	if got := view.Groups[1].Entries[1]; got.Date != "约 1990 年" || got.Precision != "circa-year" || got.Year != 1990 {
		t.Fatalf("circa date changed: %+v", got)
	}
	if len(view.Unknown) != 2 || view.Unknown[0].Title != "未记日期" || view.Unknown[1].Title != "农历新年" {
		t.Fatalf("unknown bucket: %+v", view.Unknown)
	}
	if counts := tagCounts(view.Tags); counts["老宅"] != 2 || counts["厨房"] != 2 || counts["春节"] != 1 {
		t.Fatalf("tag counts: %v", counts)
	}
	one, err := db.Timeline(ctx, archive, owner, "person", grandma.ID)
	if err != nil || one.Total != 1 || one.Groups[0].Entries[0].ID != s1.ID {
		t.Fatalf("person timeline: %+v %v", one, err)
	}
	if _, err := db.Timeline(ctx, archive, owner, "person", "missing"); !errors.Is(err, timeline.ErrQuery) {
		t.Fatal("unknown person accepted", err)
	}
	if _, err := db.Timeline(ctx, archive, owner, "team", ""); !errors.Is(err, timeline.ErrQuery) {
		t.Fatal("unknown scope accepted", err)
	}

	search := func(q timeline.Query) timeline.Results {
		t.Helper()
		r, err := db.Search(ctx, archive, owner, q)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	byAlias := search(timeline.Query{Text: "奶奶"})
	if len(byAlias.People) != 1 || byAlias.People[0].ID != grandma.ID || !slices.Equal(storyTitles(byAlias.Stories), []string{"老宅厨房"}) || byAlias.Total != 1 {
		t.Fatalf("alias search: %+v", byAlias)
	}
	if counts := tagCounts(byAlias.Tags); counts["老宅"] != 1 || counts["厨房"] != 1 {
		t.Fatalf("search facets: %v", counts)
	}
	if r := search(timeline.Query{Text: "高"}); len(r.People) != 1 || r.People[0].ID != other.ID || r.Total != 0 {
		t.Fatalf("single character search: %+v", r)
	}
	if r := search(timeline.Query{Text: "老宅厨房"}); !slices.Equal(storyTitles(r.Stories), []string{"老宅厨房"}) {
		t.Fatalf("four character search: %+v", r)
	}
	combined := search(timeline.Query{Text: "奶奶", Tag: "老宅"})
	if combined.Total != 1 || combined.Stories[0].ID != s1.ID || len(combined.People) != 1 {
		t.Fatalf("combined filter: %+v", combined)
	}
	if r := search(timeline.Query{Text: "奶奶", Tag: "春节"}); r.Total != 0 || len(r.Stories) != 0 {
		t.Fatalf("tag mismatch: %+v", r)
	}
	if r := search(timeline.Query{Tag: "厨房"}); r.Total != 2 || len(r.People) != 0 || len(r.Stories) != 2 {
		t.Fatalf("tag filter: %+v", r)
	}
	if r := search(timeline.Query{Person: grandma.ID}); r.Total != 1 || r.Stories[0].ID != s1.ID || len(r.People) != 0 {
		t.Fatalf("person filter: %+v", r)
	}
	if r := search(timeline.Query{Person: other.ID, Tag: "老宅"}); r.Total != 0 {
		t.Fatalf("person tag filter: %+v", r)
	}
	if r := search(timeline.Query{Text: "，。"}); r.Total != 0 || len(r.People) != 0 {
		t.Fatalf("punctuation search: %+v", r)
	}
	if _, err := db.Search(ctx, archive, owner, timeline.Query{Text: strings.Repeat("长", 201)}); !errors.Is(err, timeline.ErrQuery) {
		t.Fatal("long query accepted", err)
	}
	if _, err := db.Search(ctx, archive, owner, timeline.Query{Person: "missing"}); !errors.Is(err, timeline.ErrQuery) {
		t.Fatal("unknown person filter accepted", err)
	}

	// 修订故事标签与人物别名后，旧词不再命中，索引随权威表更新。
	s1.Tags = []string{"新居"}
	if _, err := db.SaveStory(ctx, archive, owner, s1); err != nil {
		t.Fatal(err)
	}
	if r := search(timeline.Query{Tag: "老宅"}); r.Total != 1 || r.Stories[0].ID != s2.ID {
		t.Fatalf("stale tag: %+v", r)
	}
	if r := search(timeline.Query{Text: "新居"}); r.Total != 1 || r.Stories[0].ID != s1.ID {
		t.Fatalf("new tag not indexed: %+v", r)
	}
	if n := scalar(t, db.sql, "SELECT count(*) FROM tag WHERE name='厨房'"); n != "1" {
		t.Fatal("used tag removed", n)
	}
	grandma.Aliases = []string{"外婆"}
	if _, err := db.SavePerson(ctx, archive, grandma); err != nil {
		t.Fatal(err)
	}
	if r := search(timeline.Query{Text: "外婆"}); len(r.People) != 1 || r.People[0].ID != grandma.ID || r.Total != 1 {
		t.Fatalf("alias update: %+v", r)
	}
	if r := search(timeline.Query{Text: "奶奶"}); len(r.People) != 0 || r.Total != 1 {
		t.Fatalf("stale alias: %+v", r)
	}
}

func TestSharedSearchFiltersAndRevocation(t *testing.T) {
	ctx := t.Context()
	settings, _ := fixture(t)
	db, err := Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	archive := scalar(t, db.sql, "SELECT id FROM archive")
	owner := strings.Repeat("d", 32)
	if _, err := db.sql.Exec("INSERT INTO account(id,archive_id,role,profile,salt,verifier) VALUES(?,?,'admin','argon2id-v19-m65536-t3-p1',randomblob(16),randomblob(32))", owner, archive); err != nil {
		t.Fatal(err)
	}
	me, _ := db.SavePerson(ctx, archive, person.Profile{Name: "晚辈"})
	viewer, _ := db.SavePerson(ctx, archive, person.Profile{Name: "成员"})
	grandma, _ := db.SavePerson(ctx, archive, person.Profile{Name: "林秀兰", Aliases: []string{"奶奶"}})
	if err := db.BindOwner(ctx, owner, me.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.VerifyMember(ctx, owner, viewer.ID, "viewer", make([]byte, 16), make([]byte, 32)); err != nil {
		t.Fatal(err)
	}
	shared, err := db.SaveStory(ctx, archive, owner, story.Entry{Title: "公开故事", Body: "奶奶做的饭", Date: "约 1990 年", People: []string{grandma.ID}, Tags: []string{"厨房"}})
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := db.SaveStory(ctx, archive, owner, story.Entry{Title: "私密故事", Body: "奶奶的信", Date: "1991", Tags: []string{"厨房", "信件"}})
	if err != nil {
		t.Fatal(err)
	}
	linkedOnly, err := db.SaveStory(ctx, archive, owner, story.Entry{Title: "只关联人物", Body: "院子里", Narrator: grandma.ID, Tags: []string{"院子"}})
	if err != nil {
		t.Fatal(err)
	}
	share := func(storyID string, rule audience.Rule, revision int) audience.Selection {
		t.Helper()
		item := audience.Selection{Kind: "story", ID: storyID, Rule: rule, Revision: revision}
		preview, err := db.Audience(ctx, owner, item, false)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := db.Audience(ctx, owner, preview, true)
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
	first := share(shared.ID, audience.Rule{Mode: "people", Add: []string{viewer.ID}}, 0)
	share(linkedOnly.ID, audience.Rule{Mode: "people", Add: []string{viewer.ID}}, 0)

	view, err := db.SharedTimeline(ctx, viewer.ID, "family", "")
	if err != nil || view.Total != 2 || !slices.Equal(storyTitles(view.Unknown), []string{"只关联人物"}) {
		t.Fatalf("shared timeline: %+v %v", view, err)
	}
	if _, err := db.SharedTimeline(ctx, viewer.ID, "person", grandma.ID); !errors.Is(err, timeline.ErrQuery) {
		t.Fatal("member person scope accepted", err)
	}
	result, err := db.SharedSearch(ctx, viewer.ID, timeline.Query{Text: "奶奶"})
	if err != nil || result.Total != 1 || result.Stories[0].ID != shared.ID || len(result.People) != 0 {
		t.Fatalf("shared search: %+v %v", result, err)
	}
	if counts := tagCounts(result.Tags); len(counts) != 1 || counts["厨房"] != 1 {
		t.Fatalf("shared facets leak hidden tags: %v", counts)
	}
	if r, err := db.SharedSearch(ctx, viewer.ID, timeline.Query{Tag: "厨房"}); err != nil || r.Total != 1 || r.Stories[0].ID != shared.ID {
		t.Fatalf("shared tag filter: %+v %v", r, err)
	}
	if _, err := db.SharedSearch(ctx, viewer.ID, timeline.Query{Person: grandma.ID}); !errors.Is(err, timeline.ErrQuery) {
		t.Fatal("member person filter accepted", err)
	}
	// 撤权后结果与标签计数立即同步，未共享故事不出现。
	revoked := share(shared.ID, audience.Rule{Mode: "private"}, first.Revision)
	if len(revoked.Approved) != 0 {
		t.Fatalf("not revoked: %+v", revoked)
	}
	after, err := db.SharedSearch(ctx, viewer.ID, timeline.Query{Text: "奶奶"})
	if err != nil || after.Total != 0 || len(after.Stories) != 0 || len(after.Tags) != 0 || len(after.People) != 0 {
		t.Fatalf("revoked search leaked: %+v %v", after, err)
	}
	afterTimeline, err := db.SharedTimeline(ctx, viewer.ID, "family", "")
	if err != nil || afterTimeline.Total != 1 || len(afterTimeline.Tags) != 1 || afterTimeline.Tags[0].Name != "院子" {
		t.Fatalf("revoked timeline leaked: %+v %v", afterTimeline, err)
	}
	_ = hidden
}

func TestSearchRebuildAfterUpgradeAndExchange(t *testing.T) {
	ctx := t.Context()
	settings, path := fixture(t)
	old, err := open(ctx, writer(t, settings), migrations.SQL()[:12])
	if err != nil {
		t.Fatal(err)
	}
	archive := scalar(t, old.sql, "SELECT id FROM archive")
	owner := strings.Repeat("e", 32)
	if _, err := old.sql.Exec("INSERT INTO account(id,archive_id,role,profile,salt,verifier) VALUES(?,?,'admin','argon2id-v19-m65536-t3-p1',randomblob(16),randomblob(32))", owner, archive); err != nil {
		t.Fatal(err)
	}
	personID, storyID := "01234567-89ab-cdef-0123-456789abcdef", "11234567-89ab-cdef-0123-456789abcdef"
	if _, err := old.sql.Exec(`INSERT INTO person(id,archive_id,name,aliases,bio,notes) VALUES(?,?,'林秀兰','["奶奶"]','','')`, personID, archive); err != nil {
		t.Fatal(err)
	}
	if _, err := old.sql.Exec(`INSERT INTO story(id,owner_id,revision) VALUES(?,?,1); INSERT INTO story_revision(story_id,revision,author_id,title,body,occurred,place) VALUES(?,1,?,'老宅厨房','奶奶做的饭','{"original":"约 1990 年","calendar":"gregorian","precision":"circa-year","year":1990}','老宅'); INSERT INTO story_person VALUES(?,1,0,?)`, storyID, owner, storyID, owner, storyID, personID); err != nil {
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
	files, err := filepath.Glob(filepath.Join(filepath.Dir(path), "before-v12-*.sqlite"))
	if err != nil || len(files) != 1 {
		t.Fatal("missing v12 snapshot")
	}
	if scalar(t, db.sql, "PRAGMA user_version") != strconv.Itoa(len(migrations.SQL())) {
		t.Fatal("schema not upgraded")
	}
	result, err := db.Search(ctx, archive, owner, timeline.Query{Text: "奶奶"})
	if err != nil || len(result.People) != 1 || result.Total != 1 || result.Stories[0].ID != storyID {
		t.Fatalf("rebuilt index: %+v %v", result, err)
	}
	// 交换格式 6 包含标签，预检接受并保留标签计数。
	if _, err := db.SaveStory(ctx, archive, owner, story.Entry{ID: storyID, Revision: 1, Title: "老宅厨房", Body: "奶奶做的饭", Date: "约 1990 年", Place: "老宅", People: []string{personID}, Tags: []string{"厨房", "老宅"}}); err != nil {
		t.Fatal(err)
	}
	p := &backup.Payload{Dir: t.TempDir(), Files: map[string]string{}}
	if err := db.Exchange(ctx, archive, p.Dir, testWriter(func(name string, data []byte) error {
		if name == "SHA256SUMS" {
			return nil
		}
		file := filepath.Join(p.Dir, strings.ReplaceAll(name, "/", "-"))
		p.Files[name] = file
		return os.WriteFile(file, data, 0600)
	})); err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Format int            `json:"format"`
		Counts map[string]int `json:"counts"`
	}
	raw, _ := os.ReadFile(p.Files["manifest.json"])
	if err := json.Unmarshal(raw, &manifest); err != nil || manifest.Format != 8 || manifest.Counts["tag"] != 2 || manifest.Counts["story_tag"] != 2 {
		t.Fatalf("format 8 manifest: %+v %v", manifest, err)
	}
	if _, err := Preflight(ctx, p); err != nil {
		t.Fatal("preflight format 8", err)
	}
}
