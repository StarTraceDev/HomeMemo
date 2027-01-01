// 一致性档案交换与校验测试。Consistent archive exchange and validation tests.

package database

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/StarTraceDev/HomeMemo/migrations"
	"github.com/google/uuid"
)

// testWriter 模拟归档写入器：流式原件整体读入后按普通文件记录，便于逐项核对。
type testWriter func(name string, data []byte) error

func (w testWriter) File(name string, data []byte) error { return w(name, data) }

func (w testWriter) Stream(name string, size int64, r io.Reader) error {
	data, err := io.ReadAll(io.LimitReader(r, size+1))
	if err != nil {
		return err
	}
	if int64(len(data)) != size {
		return io.ErrUnexpectedEOF
	}
	return w(name, data)
}

func TestExchange(t *testing.T) {
	settings, path := fixture(t)
	ctx := t.Context()
	db, err := open(ctx, writer(t, settings), migrations.SQL()[:7])
	if err != nil {
		t.Fatal(err)
	}
	archive := scalar(t, db.sql, "select id from archive")
	owner := strings.Repeat("a", 32)
	if _, err = db.sql.Exec("insert into account(id,archive_id,role,profile,salt,verifier) values(?,?,'admin','argon2id-v19-m65536-t3-p1',randomblob(16),randomblob(32))", owner, archive); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	originals := filepath.Join(filepath.Dir(filepath.Dir(path)), "originals")
	if err := os.MkdirAll(originals, 0700); err != nil {
		t.Fatal(err)
	}
	add := func(data string) string {
		digest := fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
		file := filepath.Join(originals, digest)
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := db.sql.Exec("insert or ignore into blob(digest,size,format,width,height) values(?,?,'wav',0,0)", digest, len(data)); err != nil {
			t.Fatal(err)
		}
		if _, err := db.sql.Exec("insert into asset(id,owner_id,digest,original_name) values(?,?,?,'测试.wav')", uuid.NewString(), owner, digest); err != nil {
			t.Fatal(err)
		}
		return file
	}
	original := add("first")
	add("first")
	dest := t.TempDir()
	storyID := uuid.NewString()
	if _, err := db.sql.Exec("insert into story(id,owner_id,revision) values(?,?,2)", storyID, owner); err != nil {
		t.Fatal(err)
	}
	for v := 1; v <= 2; v++ {
		if _, err := db.sql.Exec(`insert into story_revision(story_id,revision,author_id,title,body,occurred,place) values(?,?,?,'厨房','<script>test</script>','{"precision":"year","year":1990}','老宅')`, storyID, v, owner); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{}
	emit := func(name string, data []byte) error {
		if len(files) == 0 {
			if scalar(t, db.sql, "select count(*) from snapshot_item") != "1" {
				t.Fatal("unprotected original")
			}
			if err := db.Exchange(ctx, archive, dest, testWriter(func(string, []byte) error { return nil })); !errors.Is(err, ErrExchangeBusy) {
				t.Fatal("second export", err)
			}
			add("later")
		}
		files[name] = string(data)
		return nil
	}
	if err := db.Exchange(ctx, archive, dest, testWriter(emit)); err != nil {
		t.Fatal(err)
	}
	if strings.Count(files["records/asset.json"], "测试.wav") != 2 || strings.Contains(files["records/account.json"], "verifier") || strings.Contains(files["records/account.json"], "salt") || !strings.Contains(files["records/account.json"], owner) {
		t.Fatal("inconsistent or unsafe exchange records")
	}
	if strings.Count(files["SHA256SUMS"], "  originals/") != 1 {
		t.Fatal("duplicate or late original")
	}
	if !strings.Contains(files["index.html"], "厨房") || !strings.Contains(files["browse/story-1.html"], "&lt;script&gt;") || strings.Count(files["records/story_revision.json"], "1990") != 2 || !json.Valid([]byte(files["schema/story_revision.json"])) {
		t.Fatal("reading pages or schema missing")
	}
	for name, data := range files {
		if name != "SHA256SUMS" && !strings.Contains(files["SHA256SUMS"], fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(data)), name)) {
			t.Fatal(name)
		}
	}
	clear(files)
	save := func(name string, data []byte) error { files[name] = string(data); return nil }
	if err := db.Exchange(ctx, archive, dest, testWriter(save)); err != nil || strings.Count(files["SHA256SUMS"], "  originals/") != 2 {
		t.Fatal("next snapshot", err)
	}
	if err := db.Exchange(ctx, archive, dest, testWriter(func(string, []byte) error { return syscall.ENOSPC })); !StorageFull(err) {
		t.Fatal("full destination", err)
	}
	if scalar(t, db.sql, "select count(*) from snapshot_item") != "0" {
		t.Fatal("pins after disk failure")
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := db.Exchange(cancelCtx, archive, dest, testWriter(func(string, []byte) error { cancel(); return nil })); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := os.Rename(original, original+".missing"); err != nil {
		t.Fatal(err)
	}
	clear(files)
	if err := db.Exchange(ctx, archive, dest, testWriter(save)); err == nil || !strings.Contains(err.Error(), filepath.Base(original)) || files["SHA256SUMS"] != "" {
		t.Fatal("missing original", err)
	}
	if scalar(t, db.sql, "select count(*) from snapshot_item") != "0" {
		t.Fatal("leaked pins")
	}
	if err := db.Exchange(ctx, "wrong", dest, testWriter(save)); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

func TestExchangeRecoveryAndVolumes(t *testing.T) {
	ctx := t.Context()
	settings, path := fixture(t)
	db, err := Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	archive := scalar(t, db.sql, "SELECT id FROM archive")
	for range batchSize + 1 {
		if _, err := db.sql.Exec("INSERT INTO person(id,archive_id,name,aliases,bio,notes) VALUES(?,?,'同名','[]','','')", uuid.NewString(), archive); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string][]byte{}
	dest := t.TempDir()
	save := func(name string, data []byte) error { files[name] = data; return nil }
	if err := db.Exchange(ctx, archive, dest, testWriter(save)); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"records/person.json": batchSize, "records/person-000001.json": 1} {
		var got []map[string]any
		if err := json.Unmarshal(files[name], &got); err != nil || len(got) != want {
			t.Fatal(name, err)
		}
	}
	digest := strings.Repeat("a", 64)
	if _, err := db.sql.Exec("INSERT INTO blob(digest,size,format,width,height) VALUES(?,4,'wav',0,0)", digest); err != nil {
		t.Fatal(err)
	}
	if _, err := db.sql.Exec("INSERT INTO snapshot_item VALUES(?,?)", uuid.NewString(), digest); err != nil {
		t.Fatal(err)
	}
	if _, err := db.sql.Exec("DELETE FROM blob"); err == nil {
		t.Fatal("lost protected blob")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if scalar(t, db.sql, "SELECT count(*) FROM snapshot_item") != "0" {
		t.Fatal("interrupted references")
	}
	dir := filepath.Join(filepath.Dir(filepath.Dir(path)), "originals")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, digest), []byte("fake"), 0600); err != nil {
		t.Fatal(err)
	}
	clear(files)
	if err := db.Exchange(ctx, archive, dest, testWriter(save)); err == nil || !strings.Contains(err.Error(), digest) || files["SHA256SUMS"] != nil {
		t.Fatal("same-length corruption", err)
	}
}
