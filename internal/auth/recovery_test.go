// 恢复码只可用一次，未确认的轮换不影响旧码。Verify one-use recovery and interrupted rotation.
package auth

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/location"
)

func TestRecoveryRotation(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	settings := filepath.Join(dir, "settings")
	if err := location.Save(settings, filepath.Join(dir, "data"), ""); err != nil {
		t.Fatal(err)
	}
	s, db := openService(t, settings)
	token, err := s.Create(ctx, example, example)
	if err != nil {
		t.Fatal(err)
	}
	issue := func() string {
		t.Helper()
		code, err := s.Recovery(ctx, token, "issue", example)
		if err != nil || len(code) < 26 {
			t.Fatal("issue", err)
		}
		return code
	}
	activate := func(code string) {
		t.Helper()
		if _, err := s.Recovery(ctx, token, "activate", code); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Archive(ctx, token); !errors.Is(err, ErrLocked) {
			t.Fatal("stale session", err)
		}
		token, err = s.Unlock(ctx, example)
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err = s.Recovery(ctx, "", "issue", example); !errors.Is(err, ErrLocked) {
		t.Fatal(err)
	}
	first := issue()
	s.Lock()
	token, err = s.Unlock(ctx, example)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Recovery(ctx, token, "activate", first); !errors.Is(err, ErrDenied) {
		t.Fatal("pending code survived lock")
	}
	first = issue()
	if _, err = s.Recovery(ctx, token, "activate", "wrong"); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
	activate(first)
	second := issue()
	s.now = func() time.Time { return time.Now().Add(11 * time.Minute) }
	if _, err = s.Recovery(ctx, token, "activate", second); !errors.Is(err, ErrDenied) {
		t.Fatal("expired", err)
	}
	const next = "synthetic replacement password"
	if err = s.Recover(ctx, first, next, "wrong"); !errors.Is(err, ErrMismatch) {
		t.Fatal(err)
	}
	if err = s.Recover(ctx, first, next, next); err != nil {
		t.Fatal("pending rotation displaced active code", err)
	}
	if _, err = s.Archive(ctx, token); !errors.Is(err, ErrLocked) {
		t.Fatal("session retained")
	}
	if _, err = s.Unlock(ctx, example); !errors.Is(err, ErrDenied) {
		t.Fatal("previous password retained")
	}
	if err = s.Recover(ctx, first, next, next); !errors.Is(err, ErrDenied) {
		t.Fatal("reuse")
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	s, _ = openService(t, settings)
	token, err = s.Unlock(ctx, next)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		code, err := s.Recovery(ctx, token, "issue", next)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.Recovery(ctx, token, "activate", code); err != nil {
			t.Fatal(err)
		}
		token, err = s.Unlock(ctx, next)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.Recover(ctx, second, example, example); !errors.Is(err, ErrDenied) {
			t.Fatal("old code accepted")
		}
		second = code
	}
	if err = s.Recover(ctx, second, example, example); err != nil {
		t.Fatal(err)
	}
}
