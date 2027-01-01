// 账户验证和会话生命周期测试。Authentication and session lifetime tests.

package auth

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
)

const example = "  虚构四季的山间小屋和门口的那棵树  "

func openService(t *testing.T, settings string) (*Service, *database.DB) {
	t.Helper()
	w, err := location.Acquire(settings)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(t.Context(), w)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return New(db), db
}

func TestAccess(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	settings := filepath.Join(dir, "settings")
	if err := location.Save(settings, filepath.Join(dir, "data"), ""); err != nil {
		t.Fatal(err)
	}
	s, db := openService(t, settings)
	if exists, err := s.Initialized(ctx); err != nil || exists {
		t.Fatal("unexpected administrator")
	}
	for _, value := range []string{"", strings.Repeat("家", 14), strings.Repeat(" ", 16), strings.Repeat("a", 257)} {
		if token, err := s.Create(ctx, value, value); token != "" || !errors.Is(err, ErrPassword) {
			t.Fatal("invalid password accepted")
		}
	}
	if _, err := s.Create(ctx, example, "other"); !errors.Is(err, ErrMismatch) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var tokens [2]string
	var errs [2]error
	for i := range 2 {
		wg.Go(func() { tokens[i], errs[i] = s.Create(ctx, example, example) })
	}
	wg.Wait()
	first := tokens[0] + tokens[1]
	if first == "" || !((errs[0] == nil && errors.Is(errs[1], ErrExists)) || (errs[1] == nil && errors.Is(errs[0], ErrExists))) {
		t.Fatal("expected one creator")
	}
	id, err := s.Archive(ctx, first)
	if err != nil || id == "" {
		t.Fatal("missing archive")
	}
	denied := func(token string) {
		t.Helper()
		if got, err := s.Archive(ctx, token); got != "" || !errors.Is(err, ErrLocked) {
			t.Fatal("unauthorized read")
		}
	}
	denied("")
	denied("fake")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Archive(ctx, first); got != "" || err == nil {
		t.Fatal("closed database still accessible")
	}
	s, _ = openService(t, settings)
	denied(first)
	if exists, err := s.Initialized(ctx); err != nil || !exists {
		t.Fatal("lost administrator")
	}
	if _, err := s.Create(ctx, example, example); !errors.Is(err, ErrExists) {
		t.Fatal(err)
	}
	now := time.Now()
	s.now = func() time.Time { return now }
	for range 5 {
		if token, err := s.Unlock(ctx, strings.TrimSpace(example)); token != "" || !errors.Is(err, ErrDenied) {
			t.Fatal("wrong password accepted")
		}
	}
	if _, err := s.Unlock(ctx, example); !errors.Is(err, ErrWait) {
		t.Fatal("missing cooldown")
	}
	now = now.Add(time.Minute)
	second, err := s.Unlock(ctx, example)
	if err != nil || second == first {
		t.Fatal("missing fresh session")
	}
	if got, err := s.Archive(ctx, second); got != id || err != nil {
		t.Fatal("archive changed")
	}
	s.Lock()
	denied(second)
	third, err := s.Unlock(ctx, example)
	if err != nil || third == second {
		t.Fatal("session reused")
	}
	denied(second)
	fourth, err := s.Unlock(ctx, example)
	if err != nil || fourth == third {
		t.Fatal("session not rotated")
	}
	denied(third)
	if got, err := s.Archive(ctx, fourth); got != id || err != nil {
		t.Fatal("cannot read after unlock")
	}
}

func TestArchiveIsolation(t *testing.T) {
	ctx := t.Context()
	var previous *database.Administrator
	var token string
	for _, name := range []string{"one", "two"} {
		root := t.TempDir()
		settings := filepath.Join(root, "settings")
		if err := location.Save(settings, filepath.Join(root, name), ""); err != nil {
			t.Fatal(err)
		}
		s, db := openService(t, settings)
		current, err := s.Create(ctx, example, example)
		if err != nil {
			t.Fatal(err)
		}
		a, err := db.Administrator(ctx)
		if err != nil || a == nil || len(a.Salt) != 16 || len(a.Verifier) != 32 {
			t.Fatal("invalid credential record")
		}
		if previous != nil {
			if a.ID == previous.ID || a.ArchiveID == previous.ArchiveID || bytes.Equal(a.Salt, previous.Salt) || bytes.Equal(a.Verifier, previous.Verifier) {
				t.Fatal("credential material reused")
			}
			if got, err := s.Archive(ctx, token); got != "" || !errors.Is(err, ErrLocked) {
				t.Fatal("cross-archive access")
			}
			if added, err := db.AddAdministrator(ctx, *previous); err != nil || added != nil {
				t.Fatal("duplicate administrator not rejected")
			}
		}
		previous, token = a, current
	}
}
