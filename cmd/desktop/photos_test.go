// 照片导入、列表与预览测试。Photo import, listing and previews tests.

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/photo"
)

func TestMain(m *testing.M) {
	if photo.ProbeMode() {
		os.Exit(photo.Probe())
	}
	os.Exit(m.Run())
}

func TestPhotoImport(t *testing.T) {
	root := t.TempDir()
	settings, folder := filepath.Join(root, "settings"), filepath.Join(root, "档案")
	if err := location.Save(settings, folder, ""); err != nil {
		t.Fatal(err)
	}
	var a Access
	open := func() func() {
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
	stop := open()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 640, 480))); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "夏日 合照.png")
	write := func(path string, b []byte) {
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(src, buf.Bytes())
	path := ""
	calls := 0
	a.pickPhoto = func() (string, error) { calls++; return path, nil }
	if a.ImportPhoto("").Code != "locked" || calls != 0 {
		t.Fatal("unauthorized picker")
	}
	const pass = "synthetic photo import password"
	token := a.Create(pass, pass).Token
	if a.ImportPhoto(token).Code != "cancelled" {
		t.Fatal("cancel")
	}
	path = filepath.Join(root, "bad.png")
	write(path, buf.Bytes()[:35])
	if r := a.ImportPhoto(token); r.Code != "invalidPhoto" {
		t.Fatal(r.Code)
	}
	path = src
	first := a.ImportPhoto(token)
	if first.Code != "ok" || first.Photo == nil || first.Photo.Reused || first.Photo.Name != filepath.Base(src) {
		t.Fatal(first.Code)
	}
	path = filepath.Join(root, "副本.png")
	write(path, buf.Bytes())
	second := a.ImportPhoto(token)
	if second.Code != "ok" || !second.Photo.Reused || first.Photo.ID == second.Photo.ID {
		t.Fatal("deduplication")
	}
	original := filepath.Join(folder, "originals", fmt.Sprintf("%x", sha256.Sum256(buf.Bytes())))
	if r := a.PhotoPreview("", first.Photo.ID, false); r.Code != "locked" || r.Image != "" {
		t.Fatal("anonymous preview")
	}
	if r := a.PhotoPreview(token, "../"+first.Photo.ID, false); r.Code == "ok" || r.Image != "" {
		t.Fatal("invalid ID")
	}
	check := func(id string, large bool, w int) string {
		r := a.PhotoPreview(token, id, large)
		b, err := base64.StdEncoding.DecodeString(r.Image)
		if r.Code != "ok" || err != nil {
			t.Fatal(r.Code)
		}
		img, err := jpeg.Decode(bytes.NewReader(b))
		if err != nil || img.Bounds().Dx() != w || img.Bounds().Dy() != w*3/4 {
			t.Fatal("preview size")
		}
		return r.Image
	}
	thumb := check(first.Photo.ID, false, 192)
	cache := filepath.Join(folder, "renditions")
	files, err := os.ReadDir(cache)
	if err != nil || len(files) != 1 {
		t.Fatal("expected one thumbnail")
	}
	file := filepath.Join(cache, files[0].Name())
	before, _ := os.Stat(file)
	if check(second.Photo.ID, false, 192) != thumb {
		t.Fatal("duplicate thumbnail")
	}
	after, _ := os.Stat(file)
	if !os.SameFile(before, after) {
		t.Fatal("republished thumbnail")
	}
	write(file, []byte("broken"))
	if check(first.Photo.ID, false, 192) != thumb {
		t.Fatal("cache repair")
	}
	write(original, []byte("broken"))
	if r := a.PhotoPreview(token, first.Photo.ID, true); r.Code == "ok" || r.Image != "" {
		t.Fatal("damaged original")
	}
	write(original, buf.Bytes())
	check(first.Photo.ID, true, 640)
	for _, file := range []string{src, path, original} {
		b, err := os.ReadFile(file)
		if err != nil || !bytes.Equal(b, buf.Bytes()) {
			t.Fatal("bytes changed")
		}
	}
	a.pickPhoto = func() (string, error) { a.Lock(); return path, nil }
	if a.ImportPhoto(token).Code != "locked" || a.Photos(token).Code != "locked" {
		t.Fatal("expired picker session")
	}
	if r := a.PhotoPreview(token, first.Photo.ID, false); r.Code != "locked" || r.Image != "" {
		t.Fatal("locked cached preview")
	}
	stop()
	stop = open()
	defer stop()
	token = a.Unlock(pass).Token
	photos := a.Photos(token)
	if photos.Photos == nil || len(*photos.Photos) != 2 {
		t.Fatal("lost media")
	}
	a.pickPhoto = func() (string, error) { return src, nil }
	write(original, []byte("damaged"))
	if a.ImportPhoto(token).Code != "damagedPhoto" {
		t.Fatal("accepted damaged duplicate")
	}
	if b, _ := os.ReadFile(original); string(b) != "damaged" {
		t.Fatal("overwrote existing file")
	}
	entries, err := os.ReadDir(filepath.Dir(original))
	if err != nil || len(entries) != 1 {
		t.Fatal("temporary file leak")
	}
}

func TestPhotoPublicationRejectsChangedBytes(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "demo.png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := photo.Prepare(t.Context(), folder, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	names, err := filepath.Glob(filepath.Join(folder, "originals", ".import-*"))
	if err != nil || len(names) != 1 {
		t.Fatal("missing staged photo")
	}
	buf.Bytes()[0] ^= 1
	if err := os.WriteFile(names[0], buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Publish(t.Context()); err != photo.ErrDamaged {
		t.Fatalf("changed photo accepted: %v", err)
	}
}
