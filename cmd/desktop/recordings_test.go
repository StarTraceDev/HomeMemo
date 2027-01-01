// 录音导入与受控播放测试。Recording import and authorized playback tests.

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
)

func TestRecordingPlayback(t *testing.T) {
	root := t.TempDir()
	settings, folder := filepath.Join(root, "settings"), filepath.Join(root, "archive")
	if err := location.Save(settings, folder, ""); err != nil {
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
	a := &Access{}
	a.attach(db)
	defer a.detach()
	path := filepath.Join(root, "访谈.wav")
	a.pickRecording = func() (string, error) { return path, nil }
	if a.ImportRecording("").Code != "locked" {
		t.Fatal("anonymous import")
	}
	const pass = "synthetic recording fixture"
	key := a.Create(pass, pass).Token
	b := syntheticWAV()
	write := func(name string, data []byte) {
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(path, []byte("unrecognized"))
	if a.ImportRecording(key).Code != "invalidRecording" {
		t.Fatal("accepted unrelated file")
	}
	write(path, b)
	r := a.ImportRecording(key)
	if r.Code != "ok" || r.Recording == nil {
		t.Fatal(r.Code)
	}
	id := r.Recording.ID
	if _, _, err := db.OpenRecording(t.Context(), "other", id); err == nil {
		t.Fatal("wrong owner")
	}
	if r := a.PhotoPreview(key, id, false); r.Code == "ok" {
		t.Fatal("recording shown as photo")
	}
	again := a.ImportRecording(key)
	if again.Code != "ok" || !again.Recording.Reused || again.Recording.ID == id {
		t.Fatal("duplicate")
	}
	if len(*a.Recordings(key).Recordings) != 2 || len(*a.Photos(key).Photos) != 0 {
		t.Fatal("mixed lists")
	}
	if a.PlayRecording("", id).Stream != "" || a.PlayRecording(key, "../bad").Stream != "" {
		t.Fatal("unauthorized")
	}
	url := a.PlayRecording(key, id).Stream
	if url == "" {
		t.Fatal("missing stream")
	}
	handler := a.media(http.NotFoundHandler())
	read := func(rng string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", url, nil)
		req.Header.Set("Range", rng)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	res := read("bytes=4000-4099")
	if res.Code != 206 || !bytes.Equal(res.Body.Bytes(), b[4000:4100]) || res.Header().Get("Content-Range") != "bytes 4000-4099/8044" {
		t.Fatal(res.Code)
	}
	if read("bytes=9000-").Code != 416 {
		t.Fatal("invalid range")
	}
	original := filepath.Join(folder, "originals", fmt.Sprintf("%x", sha256.Sum256(b)))
	for _, name := range []string{path, original} {
		data, err := os.ReadFile(name)
		if err != nil || !bytes.Equal(b, data) {
			t.Fatal("modified recording")
		}
	}
	a.Lock()
	if read("bytes=0-1").Code != 404 || a.Recordings(key).Code != "locked" {
		t.Fatal("revoked stream")
	}
	key = a.Unlock(pass).Token
	if read("bytes=0-1").Code != 404 {
		t.Fatal("stale url")
	}
	// 可识别容器但无法解码时，原件仍可留档，播放错误由系统播放器报告。
	for ext, header := range map[string][]byte{"mp3": {0xff, 0xfb, 0x90, 0xc0}, "m4a": []byte("\x00\x00\x00\x18ftypM4A ")} {
		path = filepath.Join(root, "sample."+ext)
		data := append(header, make([]byte, 64)...)
		write(path, data)
		saved := a.ImportRecording(key)
		if saved.Code != "ok" || saved.Recording == nil {
			t.Fatal(ext, saved.Code)
		}
		url = a.PlayRecording(key, saved.Recording.ID).Stream
		if url == "" || !bytes.Equal(read("bytes=0-").Body.Bytes(), data) {
			t.Fatal("lost original", ext)
		}
	}
	write(original, []byte("damaged"))
	if a.PlayRecording(key, id).Stream != "" {
		t.Fatal("damaged recording")
	}
}

func syntheticWAV() []byte {
	b := make([]byte, 8044)
	copy(b, "RIFF")
	copy(b[8:], "WAVEfmt ")
	copy(b[36:], "data")
	for offset, v := range map[int]uint32{4: 8036, 16: 16, 20: 65537, 24: 8000, 28: 8000, 32: 524289, 40: 8000} {
		binary.LittleEndian.PutUint32(b[offset:], v)
	}
	for i := 44; i < len(b); i++ {
		b[i] = 128
	}
	return b
}
