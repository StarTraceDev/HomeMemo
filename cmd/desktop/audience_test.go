// 资料受众与授权名单测试。Access lists and sharing rules tests.

package main

import (
	"github.com/StarTraceDev/HomeMemo/internal/reader"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/story"
)

func TestItemAudience(t *testing.T) {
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
	ids := []string{}
	for range 7 {
		ids = append(ids, a.SavePerson(token, person.Profile{Name: "同名"}).Person.ID)
	}
	var relation person.Relationship
	for _, pair := range [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 4}, {0, 5}, {5, 6}} {
		r := a.SaveRelationship(token, person.Relationship{FromID: ids[pair[0]], ToID: ids[pair[1]], Status: "confirmed", Kind: "parent"})
		if r.Code != "ok" {
			t.Fatal(r.Code)
		}
		if pair[1] == 4 {
			relation = *r.Relationship
		}
	}
	if r := a.BindOwner(token, ids[0], false); r.Code == "ok" {
		t.Fatal("missing confirmation")
	}
	if r := a.BindOwner(token, ids[0], true); r.Code != "ok" {
		t.Fatal(r.Code)
	}
	for login, n := range map[string]int{"child": 1, "fifth": 4, "cousin": 6} {
		if r := a.VerifyMember(token, ids[n], login, phrase, phrase, true); r.Code != "ok" {
			t.Fatal(login, r.Code)
		}
	}
	imagePath := filepath.Join(t.TempDir(), "synthetic.png")
	f, err := os.Create(imagePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	f.Close()
	a.pickPhoto = func() (string, error) { return imagePath, nil }
	photo := a.ImportPhoto(token).Photo.ID
	hidden := a.ImportPhoto(token).Photo.ID
	profile := (*a.People(token).People)[0]
	profile.Homes = []person.Home{
		{Name: "老院", Period: "约 1980 年", Address: "合成门牌甲", Photo: hidden},
		{Name: "新居", Period: "2000", Address: "合成门牌乙", Photo: photo},
		{Name: "私密", Address: "不可见"},
	}
	profile.Portraits = map[string]string{"youth": hidden, "adult": photo}
	if a.SavePerson(token, profile).Code != "ok" {
		t.Fatal("portrait save")
	}
	letter := a.SaveStory(token, story.Entry{Title: "近亲信件", Body: "示例", Assets: []string{hidden, photo}}).Story.ID
	share := func(kind, id, mode string, want []string) {
		t.Helper()
		request := audience.Selection{Kind: kind, ID: id, Rule: audience.Rule{Mode: mode}}
		r := a.PreviewAudience(token, request)
		if r.Code != "ok" || r.Selection == nil {
			t.Fatal(r.Code)
		}
		slices.Sort(want)
		if !slices.Equal(r.Selection.Approved, want) {
			t.Fatal(r.Selection.Approved, want)
		}
		if r := a.SaveAudience(token, *r.Selection, true); r.Code != "ok" {
			t.Fatal(r.Code)
		}
		if r := a.SaveAudience(token, *r.Selection, true); r.Code == "ok" {
			t.Fatal("stale approval")
		}
	}
	homes := (*a.People(token).People)[0].Homes
	if len(homes) != 3 {
		t.Fatal("homes")
	}
	share("home", homes[0].ID, "close", []string{ids[1]})
	share("home", homes[1].ID, "close", []string{ids[1]})
	share("address", homes[1].ID, "close", []string{ids[1]})
	share("story", letter, "close", []string{ids[1]})
	share("asset", photo, "descendants", []string{ids[1], ids[4], ids[6]})
	path := filepath.Join(t.TempDir(), "voice.wav")
	if err := os.WriteFile(path, syntheticWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	a.pickRecording = func() (string, error) { return path, nil }
	recording := a.ImportRecording(token).Recording.ID
	share("asset", recording, "close", []string{ids[1]})
	a.Lock()
	login := func(name string) string {
		r := a.UnlockMember(name, phrase)
		if r.Code != "ok" {
			t.Fatal(name, r.Code)
		}
		return r.Token
	}
	a.settings = func(string, bool) (string, error) { t.Fatal("member opened settings"); return "", nil }
	for _, name := range []string{"child", "fifth", "cousin"} {
		key := login(name)
		if a.Settings(key, false).Code != "locked" || a.People(key).People != nil || a.SavePerson(key, profile).Code == "ok" {
			t.Fatal("member accessed portrait links")
		}
		lib := a.Shared(key).Library
		if lib == nil || len(lib.Media) != map[string]int{"child": 2, "cousin": 1, "fifth": 1}[name] {
			t.Fatal("shared photo", name)
		}
		if name == "child" {
			if len(lib.Homes) != 2 || lib.Homes[0].Address != "" || lib.Homes[0].Photo != "" || lib.Homes[1].Address != "合成门牌乙" || lib.Homes[1].Photo != photo {
				t.Fatal("incorrect residence scope")
			}
		} else if len(lib.Homes) != 0 {
			t.Fatal("private residence exposed")
		}
		play := a.PlayRecording(key, recording)
		if (play.Code == "ok") != (name == "child") {
			t.Fatal("recording access", name)
		}
		if name == "child" {
			if len(lib.Stories) != 1 || !slices.Equal(lib.Stories[0].Assets, []string{photo}) {
				t.Fatal("attachment leak")
			}
		} else if len(lib.Stories) != 0 {
			t.Fatal("private letter exposed")
		}
		if a.PhotoPreview(key, photo, false).Code != "ok" || a.PhotoPreview(key, hidden, false).Code == "ok" {
			t.Fatal("direct photo access")
		}
		if a.Archive(key).Code == "ok" || a.People(key).Code == "ok" || a.SaveStory(key, story.Entry{}).Code == "ok" || a.Audiences(key).Code == "ok" {
			t.Fatal("elevated viewer")
		}
		a.Lock()
		if a.Shared(key).Code == "ok" {
			t.Fatal("stale session")
		}
	}
	play := a.PlayRecording(login("child"), recording)
	if play.Code != "ok" {
		t.Fatal("play")
	}
	token = a.Unlock(pass).Token
	if a.playback.lookup().path != "" {
		t.Error("stream survived account switch")
	}
	share("asset", recording, "private", nil)
	member := login("child")
	wout := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, play.Stream, nil)
	req.Header.Set("Range", "bytes=0-99")
	a.media(http.NotFoundHandler()).ServeHTTP(wout, req)
	if wout.Code != 404 || a.PlayRecording(member, recording).Code == "ok" {
		t.Fatal("revoked playback")
	}
	a.pickReader = func() (string, error) { t.Fatal("viewer prompted for export"); return "", nil }
	a.pickBackup = a.pickReader
	if a.ExportReader(member, reader.Request{Confirmed: true, Stories: []reader.Choice{{ID: letter, Revision: 1}}}).Code != "locked" || a.ExportBackup(member, "", true).Code != "locked" {
		t.Fatal("member export")
	}
	token = a.Unlock(pass).Token
	relation.Status = "uncertain"
	r := a.SaveRelationship(token, relation)
	if r.Code != "reviewLoss" || r.Losses == nil || len(*r.Losses) != 1 || (*r.Losses)[0].Person != ids[4] {
		t.Fatal("missing preview", r.Code)
	}
	if a.PhotoPreview(login("fifth"), photo, true).Code != "ok" {
		t.Fatal("preview committed")
	}
	token = a.Unlock(pass).Token
	wrong := slices.Clone(*r.Losses)
	wrong[0].Person = ids[1]
	if a.ConfirmRelationship(token, relation, wrong).Code != "reviewLoss" {
		t.Fatal("stale preview")
	}
	r = a.ConfirmRelationship(token, relation, *r.Losses)
	if r.Code != "ok" {
		t.Fatal(r.Code)
	}
	a.Lock()
	if a.PhotoPreview(login("fifth"), photo, false).Code == "ok" {
		t.Fatal("lost relationship still grants access")
	}
	a.Lock()
	token = a.Unlock(pass).Token
	relation = *r.Relationship
	relation.Status = "confirmed"
	if r := a.SaveRelationship(token, relation); r.Code != "ok" {
		t.Fatal(r.Code)
	}
	a.Lock()
	if a.PhotoPreview(login("fifth"), photo, false).Code == "ok" {
		t.Fatal("grant reinstated without approval")
	}
	a.Lock()
	token = a.Unlock(pass).Token
	stale := a.PreviewAudience(token, audience.Selection{Kind: "address", ID: homes[0].ID, Rule: audience.Rule{Mode: "close"}})
	if stale.Selection == nil {
		t.Fatal(stale.Code)
	}
	changed := (*a.People(token).People)[0]
	changed.Homes[0].Address = "合成新门牌"
	changed.Homes[1].Address = "新门牌"
	updated := a.SavePerson(token, changed)
	if updated.Person == nil || updated.Person.Homes[1].ID != homes[1].ID {
		t.Fatal("unstable residence ID")
	}
	if a.SaveAudience(token, *stale.Selection, true).Code == "ok" {
		t.Fatal("saved outdated address preview")
	}
	share("address", homes[0].ID, "close", []string{ids[1]})
	share("home", homes[0].ID, "private", []string{})
	share("home", homes[0].ID, "close", []string{ids[1]})
	a.Lock()
	after := a.Shared(login("child")).Library
	if after == nil || len(after.Homes) != 2 || after.Homes[0].Address != "" || after.Homes[1].Address != "" {
		t.Fatal("address change leaked")
	}

}
