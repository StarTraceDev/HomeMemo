// SQLite档案打开与完整性检查测试。SQLite archive startup and integrity checks tests.

package database

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/migrations"
)

func fixture(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	folder := filepath.Join(base, "家庭 档案 #1%")
	settings := filepath.Join(base, "settings")
	if err := location.Save(settings, folder, ""); err != nil {
		t.Fatal(err)
	}
	return settings, filepath.Join(folder, "database", "homememo.sqlite")
}

func writer(t *testing.T, settings string) *location.Writer {
	t.Helper()
	w, err := location.Acquire(settings)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func scalar(t *testing.T, db *sql.DB, query string) string {
	t.Helper()
	var s string
	if err := db.QueryRow(query).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestOpenReopen(t *testing.T) {
	settings, path := fixture(t)
	f, err := location.Load(settings)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		db, err := Open(t.Context(), writer(t, settings))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := location.Acquire(settings); !errors.Is(err, location.ErrBusy) {
			t.Fatalf("unlocked: %v", err)
		}
		if scalar(t, db.sql, "PRAGMA journal_mode") != "wal" || scalar(t, db.sql, "SELECT id FROM archive") != f.ID {
			t.Fatal("wrong archive or journal")
		}
		if scalar(t, db.sql, "SELECT count(*) FROM schema_migrations") != strconv.Itoa(len(migrations.SQL())) {
			t.Fatal("unexpected migration history")
		}
		db.sql.SetMaxIdleConns(0)
		if scalar(t, db.sql, "PRAGMA foreign_keys") != "1" {
			t.Fatal("foreign keys lost on reconnect")
		}
		if _, err := db.sql.Exec("UPDATE archive SET created_version=999"); err == nil {
			t.Fatal("invalid reference accepted")
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if info, err := os.Stat(path); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		t.Fatal("wrong database permissions")
	}
	if files, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "before-*.sqlite")); len(files) != 0 {
		t.Fatal("unneeded backup")
	}
}

func TestMigrationRollbackAndUpgrade(t *testing.T) {
	settings, path := fixture(t)
	// 固定历史版本，独立模拟成功与失败的后续迁移。
	original := migrations.SQL()[:1:1]
	db, err := open(t.Context(), writer(t, settings), original)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	second := append(original, "ALTER TABLE archive ADD COLUMN note TEXT DEFAULT 'ok';")
	bad := append(second, "UPDATE archive SET created_version=42;")
	if db, err := open(t.Context(), writer(t, settings), bad); err == nil || db != nil {
		t.Fatal("invalid migration succeeded")
	}
	db, err = open(t.Context(), writer(t, settings), original)
	if err != nil {
		t.Fatal(err)
	}
	if scalar(t, db.sql, "SELECT count(*) FROM pragma_table_info('archive') WHERE name='note'") != "0" {
		t.Fatal("partial upgrade")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	backups, err := filepath.Glob(filepath.Join(filepath.Dir(path), "before-*.sqlite"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups %v, %v", backups, err)
	}
	copyDB, err := connect(backups[0])
	if err != nil {
		t.Fatal(err)
	}
	if scalar(t, copyDB, "PRAGMA quick_check") != "ok" || scalar(t, copyDB, "PRAGMA user_version") != "1" {
		t.Fatal("invalid backup")
	}
	if err := copyDB.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		db, err = open(t.Context(), writer(t, settings), second)
		if err != nil {
			t.Fatal(err)
		}
		if scalar(t, db.sql, "SELECT note FROM archive") != "ok" || scalar(t, db.sql, "PRAGMA user_version") != "2" {
			t.Fatal("incorrect upgrade")
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := open(t.Context(), writer(t, settings), original); !errors.Is(err, ErrNewer) {
		t.Fatalf("expected newer version: %v", err)
	}
	if files, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "before-*.sqlite")); len(files) != 2 {
		t.Fatal("backup overwritten or repeated")
	}
}

func TestRejectInvalidStore(t *testing.T) {
	for _, fail := range []string{"missing", "corrupt", "history", "identity", "foreign", "empty", "linked journal"} {
		t.Run(fail, func(t *testing.T) {
			settings, path := fixture(t)
			db, err := Open(t.Context(), writer(t, settings))
			if err != nil {
				t.Fatal(err)
			}
			switch fail {
			case "history":
				_, err = db.sql.Exec("UPDATE schema_migrations SET checksum='wrong'")
			case "identity":
				_, err = db.sql.Exec("UPDATE archive SET id='0123456789abcdef0123456789abcdef'")
			case "foreign":
				_, err = db.sql.Exec("PRAGMA foreign_keys=OFF; UPDATE archive SET created_version=404")
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			switch fail {
			case "missing":
				err = os.Remove(path)
			case "corrupt":
				err = os.WriteFile(path, []byte("not a database"), 0600)
			case "empty":
				err = os.Truncate(path, 0)
			case "linked journal":
				err = os.Symlink(path, path+"-wal")
			}
			if err != nil {
				t.Fatal(err)
			}
			if d, err := Open(t.Context(), writer(t, settings)); err == nil || d != nil {
				t.Fatal("unsafe file accepted")
			}
			if fail == "missing" {
				if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("missing database recreated")
				}
			}
			if err := writer(t, settings).Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRequireLockAndRespectCancellation(t *testing.T) {
	settings, path := fixture(t)
	w := writer(t, settings)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.Context(), w); err == nil {
		t.Fatal("closed writer accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Open(ctx, writer(t, settings)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected database")
	}
	if err := writer(t, settings).Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDoNotReplaceMissingDirectory(t *testing.T) {
	settings, path := fixture(t)
	db, err := Open(t.Context(), writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(path)
	if err := os.Rename(dir, dir+"-moved"); err != nil {
		t.Fatal(err)
	}
	if db, err := Open(t.Context(), writer(t, settings)); err == nil {
		_ = db.Close()
		t.Fatal("silently created an empty archive")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("missing directory recreated")
	}
}

func TestFailedInitializationCanRetry(t *testing.T) {
	settings, path := fixture(t)
	broken := append(migrations.SQL(), "CREATE TABLE partial(id INTEGER); INVALID SQL;")
	if db, err := open(t.Context(), writer(t, settings), broken); db != nil || err == nil {
		t.Fatal("bad migration accepted")
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal("published partial database")
	}
	db, err := Open(t.Context(), writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if scalar(t, db.sql, "SELECT count(*) FROM sqlite_schema WHERE name='partial'") != "0" {
		t.Fatal("debris from failed init")
	}
}

func TestSnapshotIncludesWALAndFailureKeepsSource(t *testing.T) {
	settings, path := fixture(t)
	db, err := Open(t.Context(), writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.sql.Exec("PRAGMA wal_autocheckpoint=0; CREATE TABLE sample(id INTEGER PRIMARY KEY); INSERT INTO sample VALUES(17)")
	if err != nil {
		t.Fatal(err)
	}
	if stat, err := os.Stat(path + "-wal"); err != nil || stat.Size() == 0 {
		t.Fatal("expected committed data in WAL")
	}
	if err := snapshot(t.Context(), db.sql, path, 1); err == nil {
		t.Fatal("file accepted as a backup directory")
	}
	target := t.TempDir()
	if err := snapshot(t.Context(), db.sql, target, 1); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(target)
	if err != nil || len(files) != 1 {
		t.Fatalf("snapshot not standalone: %v %v", files, err)
	}
	backup, err := connect(filepath.Join(target, files[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	if scalar(t, backup, "SELECT id FROM sample") != "17" || scalar(t, db.sql, "SELECT id FROM sample") != "17" {
		t.Fatal("committed data lost")
	}
}

func TestRequireOriginalMarker(t *testing.T) {
	settings, path := fixture(t)
	w := writer(t, settings)
	parent := filepath.Dir(filepath.Dir(path))
	if err := os.Rename(parent, parent+"-old"); err != nil {
		// Windows 可能直接阻止移动正在使用的目录。
		if runtime.GOOS == "windows" && errors.Is(err, os.ErrPermission) {
			_ = w.Close()
			return
		}
		t.Fatal(err)
	}
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(parent+"-old", ".homememo-id"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, ".homememo-id"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if db, err := Open(t.Context(), w); db != nil || err == nil {
		t.Fatal("replaced folder accepted without its own lock")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("replacement folder was written")
	}
}

func TestAdministratorUpgrade(t *testing.T) {
	settings, path := fixture(t)
	ctx := t.Context()
	previous := migrations.SQL()[:1]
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
	if scalar(t, db.sql, "SELECT count(*) FROM account") != "0" || scalar(t, db.sql, "SELECT id FROM archive") != id {
		t.Fatal("wrong initial account state")
	}
	backups, err := filepath.Glob(filepath.Join(filepath.Dir(path), "before-v1-*.sqlite"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("snapshot: %v %v", backups, err)
	}
	restored, err := connect(backups[0])
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if version, err := validate(ctx, restored, id, previous); err != nil || version != 1 {
		t.Fatal("snapshot incompatible with previous schema")
	}
}

func TestProfileUpgrade(t *testing.T) {
	settings, path := fixture(t)
	ctx := t.Context()
	old := migrations.SQL()[:2]
	db, err := open(ctx, writer(t, settings), old)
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
	if scalar(t, db.sql, "SELECT count(*) FROM person") != "0" {
		t.Fatal("unexpected people")
	}
	files, err := filepath.Glob(filepath.Join(filepath.Dir(path), "before-v2-*.sqlite"))
	if err != nil || len(files) != 1 {
		t.Fatal("v2 backup missing")
	}
	backup, err := connect(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	if v, err := validate(ctx, backup, id, old); err != nil || v != 2 {
		t.Fatal("bad rollback copy")
	}
}
