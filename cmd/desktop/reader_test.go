// 只读阅读包导出测试。Offline reading copy export tests.

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/reader"
	"github.com/StarTraceDev/HomeMemo/internal/story"
)

func TestReaderAccess(t *testing.T) {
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
	var a Access
	a.attach(db)
	defer a.detach()
	const pass = "synthetic local reading package"
	token := a.Create(pass, pass).Token
	e := a.SaveStory(token, story.Entry{Title: "虚构样例", Body: "文字"}).Story
	dest := t.TempDir()
	calls := 0
	a.pickReader = func() (string, error) { calls++; return dest, nil }
	req := reader.Request{Stories: []reader.Choice{{ID: e.ID, Revision: e.Revision}}}
	if a.ExportReader("", req).Code != "locked" || a.ExportReader(token, req).Code != "readerSelection" || calls != 0 {
		t.Fatal("unauthorized dialog")
	}
	req.Confirmed = true
	result := a.ExportReader(token, req)
	if result.Code != "ok" || result.ReaderFolder == "" {
		t.Fatal(result.Code)
	}
	if _, err := os.Stat(filepath.Join(dest, result.ReaderFolder, "index.html")); err != nil {
		t.Fatal(err)
	}
	a.pickReader = func() (string, error) { return filepath.Join(folder, "database"), nil }
	if a.ExportReader(token, req).Code != "readerDestination" {
		t.Fatal("archive destination")
	}
	a.pickReader = func() (string, error) { return "", nil }
	if a.ExportReader(token, req).Code != "cancelled" {
		t.Fatal("cancel")
	}
	a.pickReader = func() (string, error) { a.SaveStory(token, *e); return dest, nil }
	if a.ExportReader(token, req).Code != "readerSelection" {
		t.Fatal("stale revision")
	}
	a.pickReader = func() (string, error) { a.Lock(); return dest, nil }
	if a.ExportReader(token, req).Code != "locked" {
		t.Fatal("lock while picking")
	}
	if entries, _ := os.ReadDir(dest); len(entries) != 1 {
		t.Fatal("extra files")
	}
}
