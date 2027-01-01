// 家庭故事和有序附件测试。Family stories and ordered attachments tests.

package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/story"
)

func TestStoryLifecycle(t *testing.T) {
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
	draft := story.Entry{Title: "那顿饭", Body: "<b>口述</b>\n第二段", Date: "约 1990 年", Place: "老宅厨房"}
	if a.SaveStory("", draft).Code != "locked" || a.Stories("").Code != "locked" {
		t.Fatal("anonymous")
	}
	const password = "fictional family story test"
	token := a.Create(password, password).Token
	personID := a.SavePerson(token, person.Profile{Name: "叶知夏"}).Person.ID
	draft.People = []string{personID}
	draft.Narrator = personID
	path := filepath.Join(root, "demo.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	f.Close()
	a.pickPhoto = func() (string, error) { return path, nil }
	photoID := a.ImportPhoto(token).Photo.ID
	wav := filepath.Join(root, "demo.wav")
	if err := os.WriteFile(wav, append([]byte("RIFF0000WAVE"), make([]byte, 50)...), 0600); err != nil {
		t.Fatal(err)
	}
	a.pickRecording = func() (string, error) { return wav, nil }
	audioID := a.ImportRecording(token).Recording.ID
	draft.Assets = []string{audioID, photoID}
	r := a.SaveStory(token, draft)
	if r.Code != "ok" || r.Story == nil || r.Story.Revision != 1 {
		t.Fatal(r.Code)
	}
	saved := *r.Story
	stop()
	stop = start()
	defer stop()
	token = a.Unlock(password).Token
	list := a.Stories(token).Library
	if list == nil || len(list.Stories) != 1 || len(list.Media) != 2 || !reflect.DeepEqual(list.Stories[0], saved) {
		t.Fatal("lost story on reopen")
	}
	bad := saved
	bad.Body = "不应保存"
	bad.Assets = []string{audioID, "00000000-0000-0000-0000-000000000000"}
	if a.SaveStory(token, bad).Code != "storyReference" || !reflect.DeepEqual(a.Stories(token).Library.Stories[0], saved) {
		t.Fatal("partial save")
	}
	bad = saved
	bad.Date = "1990-02-30"
	if a.SaveStory(token, bad).Code != "badStoryDate" {
		t.Fatal("invalid date")
	}
	changed := saved
	changed.Assets = []string{}
	changed.People = []string{}
	changed.Narrator = ""
	changed.Body = "修订"
	if a.SaveStory(token, changed).Code != "ok" || a.SaveStory(token, saved).Code != "conflict" {
		t.Fatal("stale write")
	}
	latest := a.Stories(token).Library.Stories[0]
	if latest.Revision != 2 || latest.Body != "修订" || len(latest.Assets) != 0 || len(latest.People) != 0 {
		t.Fatal("unlink")
	}
	if a.PhotoPreview(token, photoID, false).Code != "ok" || a.PlayRecording(token, audioID).Code != "ok" {
		t.Fatal("lost original")
	}
	a.Lock()
	if a.Stories(token).Code != "locked" || a.SaveStory(token, latest).Code != "locked" {
		t.Fatal("locked")
	}
}
