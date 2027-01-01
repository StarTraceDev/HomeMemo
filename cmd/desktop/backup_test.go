// 加密归档导出测试。Encrypted archive export tests.

package main

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/story"
)

func TestBackup(t *testing.T) {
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
	if a.SaveStory(token, story.Entry{Title: "虚构样例", Body: "枇杷树"}).Code != "ok" {
		t.Fatal("story")
	}
	identity, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	recipient := identity.Recipient().String()
	dest := t.TempDir()
	calls := 0
	a.pickBackup = func() (string, error) { calls++; return dest, nil }
	if a.ExportBackup("", recipient, true).Code != "locked" || a.ExportBackup(token, recipient, false).Code != "backupConfirm" || a.ExportBackup(token, identity.String(), true).Code != "backupKey" || calls != 0 {
		t.Fatal("unauthorized picker")
	}
	r := a.ExportBackup(token, recipient, true)
	if r.Code != "ok" || r.BackupFolder == "" {
		t.Fatal(r.Code)
	}
	dir := filepath.Join(dest, r.BackupFolder)
	data, err := os.ReadFile(filepath.Join(dir, "archive.tar.age"))
	if err != nil || bytes.Contains(data, []byte("枇杷树")) {
		t.Fatal("ciphertext", err)
	}
	sum, err := os.ReadFile(filepath.Join(dir, "SHA256SUMS"))
	if err != nil || string(sum) != fmt.Sprintf("%x  archive.tar.age\n", sha256.Sum256(data)) {
		t.Fatal("outer checksum")
	}
	other, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := age.Decrypt(bytes.NewReader(data), other); err == nil {
		t.Fatal("wrong key")
	}
	plain, err := age.Decrypt(bytes.NewReader(data), identity)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := io.ReadAll(plain)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(bytes.NewReader(payload))
	files := map[string]string{}
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		files[header.Name] = string(content)
	}
	if !strings.Contains(files["records/story_revision.json"], "枇杷树") || files["README.txt"] == "" || files["index.html"] == "" {
		t.Fatal("missing data")
	}
	for name, content := range files {
		if name != "SHA256SUMS" && !strings.Contains(files["SHA256SUMS"], fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(content)), name)) {
			t.Fatal(name)
		}
	}
	a.pickBackup = func() (string, error) { return folder, nil }
	if a.ExportBackup(token, recipient, true).Code != "readerDestination" {
		t.Fatal("archive destination")
	}
	a.pickBackup = func() (string, error) { return "", nil }
	if a.ExportBackup(token, recipient, true).Code != "cancelled" {
		t.Fatal("cancel")
	}
	a.pickBackup = func() (string, error) { a.Lock(); return dest, nil }
	if a.ExportBackup(token, recipient, true).Code != "locked" {
		t.Fatal("locked while choosing")
	}
	if entries, err := os.ReadDir(dest); err != nil || len(entries) != 1 {
		t.Fatal("leaked output")
	}
}
