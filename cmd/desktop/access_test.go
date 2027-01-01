// 登录、锁定与会话入口测试。Sign-in, locking and session access tests.

package main

import (
	"path/filepath"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
)

func TestDesktopAccess(t *testing.T) {
	var access Access
	if access.Begin().Code != "starting" {
		t.Fatal("expected pending directory setup")
	}
	dir := t.TempDir()
	settings := filepath.Join(dir, "settings")
	if err := location.Save(settings, filepath.Join(dir, "archive"), ""); err != nil {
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
	access.attach(db)
	if access.Begin().Code != "setup" || access.Archive("") != (Reply{Code: "locked"}) {
		t.Fatal("wrong initial state")
	}
	const fixture = "synthetic winter orchard"
	if access.Create(fixture, "other").Code != "mismatch" {
		t.Fatal("missing password confirmation")
	}
	first := access.Create(fixture, fixture)
	if first.Code != "ok" || first.Token == "" || access.Archive(first.Token).Archive == "" {
		t.Fatal("setup failed")
	}
	if access.Create(fixture, fixture).Code != "exists" {
		t.Fatal("account replaced")
	}
	if access.Begin().Code != "locked" || access.Archive(first.Token) != (Reply{Code: "locked"}) {
		t.Fatal("reload retained access")
	}
	if access.Unlock("other") != (Reply{Code: "denied"}) {
		t.Fatal("wrong password")
	}
	second := access.Unlock(fixture)
	if second.Code != "ok" || second.Token == first.Token {
		t.Fatal("failed to unlock")
	}
	if access.Lock().Code != "locked" || access.Archive(second.Token) != (Reply{Code: "locked"}) {
		t.Fatal("old session still valid")
	}
	access.detach()
	if access.Unlock(fixture).Code != "starting" {
		t.Fatal("detached database in use")
	}
}
