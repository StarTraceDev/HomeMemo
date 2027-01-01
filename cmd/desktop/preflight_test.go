// 备份检查与恢复前验证测试。Backup inspection and restore validation tests.

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/story"
)

func TestPreflightAccess(t *testing.T) {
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
	const pass = "synthetic login passphrase"
	const phrase = "another synthetic key passphrase"
	token := a.Create(pass, pass).Token
	if r := a.SaveStory(token, story.Entry{Title: "旧房子", Body: "合成故事", Date: "约 1990 年"}); r.Code != "ok" {
		t.Fatal(r.Code)
	}
	keys, dest := t.TempDir(), t.TempDir()
	a.pickKey = func() (string, error) { return keys, nil }
	a.pickBackup = func() (string, error) { return dest, nil }
	key := a.CreateBackupKey(token, phrase, phrase)
	if key.Code != "ok" {
		t.Fatal(key.Code)
	}
	result := a.ExportBackup(token, key.PublicKey, true)
	if result.Code != "ok" {
		t.Fatal(result.Code)
	}
	folder := filepath.Join(dest, result.BackupFolder)
	calls := 0
	a.pickRestore = func() (string, string, error) {
		calls++
		return folder, filepath.Join(keys, key.BackupFolder, "key.age"), nil
	}
	if r := a.CheckBackup("", phrase); r.Code != "locked" || calls != 0 {
		t.Fatal(r.Code)
	}
	if r := a.CheckBackup(token, "incorrect"); r.Code != "restoreKey" {
		t.Fatal(r.Code)
	}
	if r := a.CheckBackup(token, phrase); r.Code != "ok" || r.Inspection == nil || r.Inspection.Counts["story"] != 1 {
		t.Fatal(r.Code)
	}
	if err := os.WriteFile(filepath.Join(folder, "SHA256SUMS"), []byte("bad\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := a.CheckBackup(token, phrase); r.Code != "restoreInvalid" {
		t.Fatal(r.Code)
	}
	if r := a.Stories(token); r.Code != "ok" || len(r.Library.Stories) != 1 {
		t.Fatal("current archive changed")
	}
}
