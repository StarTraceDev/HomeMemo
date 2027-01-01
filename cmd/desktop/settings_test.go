// 存储位置选择与迁移授权测试。Storage selection and relocation authorization tests.

package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/person"
)

func TestStorageSettings(t *testing.T) {
	base := t.TempDir()
	config, old := filepath.Join(base, "settings"), filepath.Join(base, "original")
	if err := location.Save(config, old, ""); err != nil {
		t.Fatal(err)
	}
	open := func() *database.DB {
		w, err := location.Acquire(config)
		if err != nil {
			t.Fatal(err)
		}
		db, err := database.Open(t.Context(), w)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	a := &Access{}
	a.attach(open())
	defer a.detach()
	const pass = "synthetic desktop settings"
	key := a.Create(pass, pass).Token
	calls := 0
	dest := ""
	a.settings = func(path string, english bool) (string, error) {
		calls++
		if path != old || !english {
			t.Fatal("wrong window context")
		}
		return dest, nil
	}
	if a.Settings("bad", true).Code != "locked" || calls != 0 {
		t.Fatal("unauthorized dialog")
	}
	if a.Settings(key, true).Code != "cancelled" || calls != 1 {
		t.Fatal("cancel")
	}
	profile := a.SavePerson(key, person.Profile{Name: "合成人物"}).Person
	path := filepath.Join(base, "example.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewGray(image.Rect(0, 0, 3, 3))); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	a.pickPhoto = func() (string, error) { return path, nil }
	asset := a.ImportPhoto(key).Photo.ID
	dest = old
	if a.Settings(key, true).Code == "ok" {
		t.Fatal("nested target accepted")
	}
	dest = t.TempDir()
	if err := os.Mkdir(filepath.Join(dest, "HomeMemo Data"), 0700); err != nil {
		t.Fatal(err)
	}
	if a.Settings(key, true).Code != "occupied" {
		t.Fatal("reused existing directory")
	}
	if got, err := location.Load(config); err != nil || got.Path != old {
		t.Fatal("changed on failure")
	}
	dest = t.TempDir()
	files, err := filepath.Glob(filepath.Join(old, "originals", "*"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	original, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(files[0], []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if a.Settings(key, true).Code == "ok" {
		t.Fatal("corrupt source accepted")
	}
	if got, err := location.Load(config); err != nil || got.Path != old {
		t.Fatal("changed after failure")
	}
	if err = os.WriteFile(files[0], original, 0600); err != nil {
		t.Fatal(err)
	}
	if r := a.Settings(key, true); r.Code != "ok" {
		t.Fatal(r.Code)
	}
	expected, err := filepath.EvalSymlinks(filepath.Join(dest, "HomeMemo Data"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := location.Load(config); err != nil || got.Path != expected {
		t.Fatal(got, err)
	}
	if a.People(key).Code != "locked" {
		t.Fatal("session survived relocation")
	}
	key = a.Unlock(pass).Token
	if a.PhotoPreview(key, asset, true).Code != "ok" || (*a.People(key).People)[0].ID != profile.ID {
		t.Fatal("lost data")
	}
	if _, err := os.Stat(files[0]); err != nil {
		t.Fatal("old folder removed")
	}
	a.settings = func(string, bool) (string, error) { a.Lock(); return t.TempDir(), nil }
	if a.Settings(key, false).Code != "locked" {
		t.Fatal("stale session")
	}
	a.detach()
	a.attach(open())
	if a.PhotoPreview(a.Unlock(pass).Token, asset, false).Code != "ok" {
		t.Fatal("restart failed")
	}
}

func TestMovingRejectsCommands(t *testing.T) {
	a := &Access{}
	a.moving.Store(true)
	for _, r := range []Reply{a.Begin(), a.People(""), a.SavePerson("", person.Profile{}), a.Lock()} {
		if r.Code != "storageBusy" {
			t.Fatal(r.Code)
		}
	}
}
