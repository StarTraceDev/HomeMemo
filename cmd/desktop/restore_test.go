// 备份恢复与目录切换测试。Backup restoration and folder activation tests.

package main

import (
	"crypto/sha256"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
	"github.com/StarTraceDev/HomeMemo/internal/backup"
	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/story"
	"github.com/StarTraceDev/HomeMemo/internal/timeline"
)

func TestRestoreRoundTrip(t *testing.T) {
	const pass = "synthetic credentials first"
	const fresh = "other synthetic credentials"
	const phrase = "private example archive key"
	stores := map[*Access]*database.DB{}
	open := func(settings string) *Access {
		w, err := location.Acquire(settings)
		if err != nil {
			t.Fatal(err)
		}
		db, err := database.Open(t.Context(), w)
		if err != nil {
			t.Fatal(err)
		}
		a := &Access{}
		a.attach(db)
		stores[a] = db
		t.Cleanup(func() { a.detach(); db.Close() })
		return a
	}
	newSite := func() string {
		base := t.TempDir()
		settings := filepath.Join(base, "settings")
		if err := location.Save(settings, filepath.Join(base, "archive"), ""); err != nil {
			t.Fatal(err)
		}
		return settings
	}
	a := open(newSite())
	tok := a.Create(pass, pass).Token
	x := a.SavePerson(tok, person.Profile{Name: "桃子", Birth: "约 1930 年"}).Person.ID
	y := a.SavePerson(tok, person.Profile{Name: "桃子"}).Person.ID
	if r := a.SaveRelationship(tok, person.Relationship{FromID: x, ToID: y, Kind: "parent", Status: "uncertain"}); r.Code != "ok" {
		t.Fatal(r.Code)
	}
	wav := filepath.Join(t.TempDir(), "故事.wav")
	if err := os.WriteFile(wav, syntheticWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	a.pickRecording = func() (string, error) { return wav, nil }
	id := a.ImportRecording(tok).Recording.ID
	photoPath := filepath.Join(t.TempDir(), "portrait.png")
	f, err := os.Create(photoPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewGray(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	a.pickPhoto = func() (string, error) { return photoPath, nil }
	portrait := a.ImportPhoto(tok).Photo.ID
	profile := (*a.People(tok).People)[0]
	profile.Portraits = map[string]string{"adult": portrait, "youth": id}
	if a.SavePerson(tok, profile).Code != "badFields" {
		t.Fatal("recording as portrait")
	}
	if len((*a.People(tok).People)[0].Portraits) != 0 {
		t.Fatal("partial save")
	}
	profile.Portraits = map[string]string{"adult": portrait}
	profile.Homes = []person.Home{{Name: "合成旧居", Period: "1950-1960", Address: "虚构地址", Photo: id}}
	if a.SavePerson(tok, profile).Code != "badFields" {
		t.Fatal("recording accepted as house photo")
	}
	profile.Homes[0].Photo = portrait
	if a.SavePerson(tok, profile).Code != "ok" || (*a.People(tok).People)[0].Portraits["adult"] != portrait {
		t.Fatal("portrait missing")
	}
	if a.SavePerson(tok, profile).Code != "conflict" {
		t.Fatal("stale portrait edit")
	}
	e := a.SaveStory(tok, story.Entry{Title: "合成故事", Body: "记录", Date: "约 1960 年", Narrator: x, People: []string{y}, Assets: []string{id}, Tags: []string{"旧居", "口述"}}).Story
	e.Body = "修订记录"
	if r := a.SaveStory(tok, *e); r.Code != "ok" {
		t.Fatal(r.Code)
	}
	if r := a.BindOwner(tok, x, true); r.Code != "ok" {
		t.Fatal(r.Code)
	}
	if r := a.VerifyMember(tok, y, "member", pass, pass, true); r.Code != "ok" {
		t.Fatal(r.Code)
	}
	if a.AssignBranch(tok, y, "", y, true).Code != "ok" {
		t.Fatal("assign")
	}
	preview := a.PreviewAudience(tok, audience.Selection{Kind: "story", ID: e.ID, Rule: audience.Rule{Mode: "people", Add: []string{y}}})
	if preview.Selection == nil || a.SaveAudience(tok, *preview.Selection, true).Code != "ok" {
		t.Fatal("share")
	}
	homeID := (*a.People(tok).People)[0].Homes[0].ID
	for _, kind := range []string{"home", "address"} {
		grant := a.PreviewAudience(tok, audience.Selection{Kind: kind, ID: homeID, Rule: audience.Rule{Mode: "people", Add: []string{y}}})
		if grant.Selection == nil || len(grant.Selection.Approved) != 1 || a.SaveAudience(tok, *grant.Selection, true).Code != "ok" {
			t.Fatal("home grant", kind)
		}
	}
	keys, dest := t.TempDir(), t.TempDir()
	a.pickKey = func() (string, error) { return keys, nil }
	key := a.CreateBackupKey(tok, phrase, phrase)
	if key.Code != "ok" {
		t.Fatal(key.Code)
	}
	export := func(app *Access, token string) string {
		app.pickBackup = func() (string, error) { return dest, nil }
		r := app.ExportBackup(token, key.PublicKey, true)
		if r.Code != "ok" {
			t.Fatal(r.Code)
		}
		return filepath.Join(dest, r.BackupFolder)
	}
	code := a.Recovery(tok, "issue", pass).RecoveryCode
	if code == "" || a.Recovery(tok, "activate", code).Code != "ok" {
		t.Fatal("recovery setup")
	}
	tok = a.Unlock(pass).Token
	deleted := a.SaveStory(tok, story.Entry{Title: "回收站样例", Body: "不可出现在普通列表"}).Story
	if deleted == nil || a.Trash(tok, database.TrashRequest{Action: "move", Kind: "story", ID: deleted.ID, Confirm: true}).Code != "ok" {
		t.Fatal("trash setup")
	}
	original := export(a, tok)
	identity := filepath.Join(keys, key.BackupFolder, "key.age")
	picker := func() (string, string, error) { return original, identity, nil }
	a.pickRestore = picker
	if r := a.RestoreBackup(strings.Repeat("1", 64), phrase, fresh, fresh); r.Code != "restoreOccupied" {
		t.Fatal(r.Code)
	}
	settings := newSite()
	b := open(settings)
	b.pickRestore = picker
	report := b.CheckBackup("", phrase)
	if report.Code != "ok" {
		t.Fatal(report.Code)
	}
	restore := func(hash string) Reply { return b.RestoreBackup(hash, phrase, fresh, fresh) }
	if r := restore(strings.Repeat("0", 64)); r.Code != "restoreChanged" {
		t.Fatal(r.Code)
	}
	second := export(a, tok)
	// 关闭原实例，只用交接介质继续。No access to the source service during recovery.
	archiveID := a.Archive(tok).Archive
	people, links, library := a.People(tok).People, a.Relationships(tok, x).Relationships, a.Stories(tok).Library
	a.detach()
	if err := stores[a].Close(); err != nil {
		t.Fatal(err)
	}
	replacement := original + "-original"
	if err := os.Rename(original, replacement); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(second, original); err != nil {
		t.Fatal(err)
	}
	if r := restore(report.Inspection.Hash); r.Code != "restoreChanged" {
		t.Fatal("replaced ciphertext", r.Code)
	}
	if err := os.Rename(original, second); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, original); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(filepath.Dir(settings), "HomeMemo Restored")
	if err := os.Mkdir(existing, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(existing, "keep")
	if err := os.WriteFile(marker, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := restore(report.Inspection.Hash); r.Code != "restoreOccupied" {
		t.Fatal(r.Code)
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "untouched" {
		t.Fatal("overwritten")
	}
	if err := os.Rename(existing, existing+" old"); err != nil {
		t.Fatal(err)
	}
	if r := restore(report.Inspection.Hash); r.Code != "ok" {
		t.Fatal(r.Code)
	}
	if r := b.Unlock(pass); r.Code != "denied" {
		t.Fatal("previous credentials usable", r.Code)
	}
	b.detach()
	c := open(settings)
	if c.Recover(code, pass, pass).Code != "denied" {
		t.Fatal("old recovery credential restored")
	}
	token := c.Unlock(fresh).Token
	trash := c.Trash(token, database.TrashRequest{Action: "list"}).TrashItems
	if trash == nil || len(*trash) != 1 || (*trash)[0].ID != deleted.ID {
		t.Fatal("trash lost")
	}
	stream := c.PlayRecording(token, id).Stream
	if stream == "" {
		t.Fatal("recording unavailable")
	}
	res := httptest.NewRecorder()
	c.media(http.NotFoundHandler()).ServeHTTP(res, httptest.NewRequest("GET", stream, nil))
	if res.Code != 200 || sha256.Sum256(res.Body.Bytes()) != sha256.Sum256(syntheticWAV()) {
		t.Fatal("restored audio mismatch")
	}
	if token == "" || archiveID != c.Archive(token).Archive {
		t.Fatal("archive mismatch")
	}
	d := c.Audiences(token).Directory
	if d == nil || len(d.Managers) != 1 || len(d.Events) != 1 || d.Managers[0].Manager != y || d.Owner != x || len(d.Rules) != 3 || len(d.Members) != 1 || d.Members[0].Active {
		t.Fatal("missing authority or retained old viewer credential")
	}
	if c.UnlockMember("member", pass).Code == "ok" {
		t.Fatal("restored viewer bypassed re-verification")
	}
	if !reflect.DeepEqual(people, c.People(token).People) || !reflect.DeepEqual(links, c.Relationships(token, x).Relationships) || !reflect.DeepEqual(library, c.Stories(token).Library) {
		t.Fatal("different after reopening")
	}
	if found := c.Search(token, timeline.Query{Text: "口述"}); found.Code != "ok" || found.Search == nil || found.Search.Total != 1 || len(found.Search.Stories) != 1 || found.Search.Stories[0].Date != "约 1960 年" {
		t.Fatalf("search index not rebuilt after restore: %+v", found)
	}
	if line := c.Timeline(token, "family", ""); line.Code != "ok" || line.Timeline == nil || line.Timeline.Total != 1 || len(line.Timeline.Groups) != 1 || line.Timeline.Groups[0].Year != 1960 {
		t.Fatalf("restored timeline: %+v", line)
	}
	records := func(folder string) map[string]string {
		p, err := backup.Inspect(t.Context(), folder, identity, phrase)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		files := map[string]string{}
		for name, path := range p.Files {
			if name == "manifest.json" {
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			files[name] = string(data)
		}
		return files
	}
	if !reflect.DeepEqual(records(original), records(export(c, token))) {
		t.Fatal("round trip changed content")
	}
	// 旧客户端的编辑不能清除肖像，明确解除关联也不能删除照片。
	restored := (*c.People(token).People)[0]
	if len(restored.Homes) != 1 || restored.Homes[0].Photo != portrait {
		t.Fatal("residence lost")
	}
	restored.Homes = nil
	restored.Portraits = nil
	edited := c.SavePerson(token, restored)
	if edited.Person == nil || len(edited.Person.Homes) != 1 || edited.Person.Portraits["adult"] != portrait {
		t.Fatal("omitted link lost")
	}
	edited.Person.Portraits = map[string]string{}
	if c.SavePerson(token, *edited.Person).Code != "ok" || len((*c.People(token).People)[0].Portraits) != 0 || c.PhotoPreview(token, portrait, false).Code != "ok" {
		t.Fatal("unlink changed original")
	}

}
