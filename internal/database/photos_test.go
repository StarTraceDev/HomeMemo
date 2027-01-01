// 照片导入、列表与预览测试。Photo import, listing and previews tests.

package database

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/photo"
	"github.com/StarTraceDev/HomeMemo/migrations"
)

func TestMain(m *testing.M) {
	if photo.ProbeMode() {
		os.Exit(photo.Probe())
	}
	os.Exit(m.Run())
}

func TestPhotoRollback(t *testing.T) {
	settings, path := fixture(t)
	ctx := t.Context()
	previous := migrations.SQL()[:4]
	db, err := open(ctx, writer(t, settings), previous)
	if err != nil {
		t.Fatal(err)
	}
	id := scalar(t, db.sql, "SELECT id FROM archive")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	files, err := filepath.Glob(filepath.Join(filepath.Dir(path), "before-v4-*.sqlite"))
	if err != nil || len(files) != 1 {
		t.Fatal("missing snapshot")
	}
	backup, err := connect(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	if v, err := validate(ctx, backup, id, previous); v != 4 || err != nil {
		t.Fatal("invalid snapshot")
	}
	owner := "0123456789abcdef0123456789abcdef"
	if _, err := db.sql.Exec(`INSERT INTO account(id,archive_id,role,profile,salt,verifier) VALUES(?,?,'admin','argon2id-v19-m65536-t3-p1',randomblob(16),randomblob(32))`, owner, id); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "照片.jpg")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, 800, 1600)), nil), f.Close()); err != nil {
		t.Fatal(err)
	}
	save := func() error {
		s, err := db.StagePhoto(ctx, src)
		if err != nil {
			return err
		}
		defer s.Close()
		_, err = db.CommitPhoto(ctx, owner, s)
		return err
	}
	if _, err := db.sql.Exec(`CREATE TABLE pressure(v BLOB); CREATE TRIGGER force_full BEFORE INSERT ON asset BEGIN INSERT INTO pressure VALUES(zeroblob(1048576)); END;`); err != nil {
		t.Fatal(err)
	}
	pages := scalar(t, db.sql, "PRAGMA page_count")
	if scalar(t, db.sql, "PRAGMA max_page_count="+pages) != pages {
		t.Fatal("page limit")
	}
	if err := save(); !StorageFull(err) {
		t.Fatalf("expected full disk, got %v", err)
	}
	if scalar(t, db.sql, "SELECT count(*) FROM blob") != "0" || scalar(t, db.sql, "SELECT count(*) FROM asset") != "0" {
		t.Fatal("partial records")
	}
	if _, err := db.sql.Exec("PRAGMA max_page_count=100000; DROP TRIGGER force_full"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := save(); err != nil {
			t.Fatal(err)
		}
	}
	if scalar(t, db.sql, "SELECT count(*) FROM blob") != "1" || scalar(t, db.sql, "SELECT count(*) FROM asset") != "2" {
		t.Fatal("lost records")
	}
	asset := scalar(t, db.sql, "SELECT id FROM asset LIMIT 1")
	preview, err := db.PhotoPreview(ctx, owner, asset, true)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(preview))
	if err != nil || cfg.Width != 640 || cfg.Height != 1280 {
		t.Fatal("portrait preview")
	}
	if b, err := db.PhotoPreview(ctx, "another-owner", asset, true); err == nil || len(b) != 0 {
		t.Fatal("cached preview leaked")
	}
}
