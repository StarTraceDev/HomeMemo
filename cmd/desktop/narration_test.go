// 录音随故事原子发布测试。Check that a failed story edit never creates a recording.
package main

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/story"
)

func TestNarrationCommit(t *testing.T) {
	root := t.TempDir()
	settings := filepath.Join(root, "config")
	if err := location.Save(settings, filepath.Join(root, "archive"), ""); err != nil {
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
	const pass = "synthetic story test"
	token := a.Create(pass, pass).Token
	wav := append([]byte("RIFF0000WAVE"), make([]byte, 64)...)
	in := database.UploadInfo{Name: "voice.wav", Size: int64(len(wav)), Digest: fmt.Sprintf("%x", sha256.Sum256(wav))}
	if a.Narration("", "", in, 0, "").Code != "locked" {
		t.Fatal("signed out upload")
	}
	started := a.Narration(token, "", in, 0, "")
	if started.Code != "ok" {
		t.Fatal(started.Code)
	}
	id := started.Upload.ID
	if r := a.Narration(token, id, in, 0, base64.StdEncoding.EncodeToString(wav)); r.Code != "ok" {
		t.Fatal(r.Code)
	}
	e := story.Entry{Title: "recorded", Body: "synthetic", Narration: id, Assets: []string{"00000000-0000-0000-0000-000000000000"}}
	if a.SaveStory(token, e).Code == "ok" || len(*a.Recordings(token).Recordings) != 0 {
		t.Fatal("partial publication")
	}
	e.Assets = nil
	saved := a.SaveStory(token, e)
	if saved.Code != "ok" || len(saved.Story.Assets) != 1 || saved.Story.Narration != "" || len(*a.Recordings(token).Recordings) != 1 {
		t.Fatal(saved.Code)
	}
	if a.PlayRecording(token, saved.Story.Assets[0]).Code != "ok" {
		t.Fatal("recording not playable")
	}
}
