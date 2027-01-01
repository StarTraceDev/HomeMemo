// 一致性档案交换与校验测试。Consistent archive exchange and validation tests.

package auth

import (
	"errors"
	"github.com/StarTraceDev/HomeMemo/internal/backup"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"io"
	"path/filepath"
	"testing"
)

// countingWriter 在写入第一份载荷前锁定会话，用于验证后续输出被拒绝。
type countingWriter struct {
	calls *int
	lock  func()
}

func (w countingWriter) File(string, []byte) error {
	*w.calls++
	w.lock()
	return nil
}

func (w countingWriter) Stream(string, int64, io.Reader) error {
	*w.calls++
	w.lock()
	return nil
}

func TestExchangeAccess(t *testing.T) {
	settings := filepath.Join(t.TempDir(), "settings")
	if err := location.Save(settings, filepath.Join(t.TempDir(), "archive"), ""); err != nil {
		t.Fatal(err)
	}
	s, _ := openService(t, settings)
	ctx := t.Context()
	token, err := s.Create(ctx, example, example)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	sink := countingWriter{&calls, s.Lock}
	var _ backup.Writer = sink
	if err := s.Exchange(ctx, "wrong", t.TempDir(), sink); !errors.Is(err, ErrLocked) || calls != 0 {
		t.Fatal("unauthorized output", err)
	}
	if err := s.Exchange(ctx, token, t.TempDir(), sink); !errors.Is(err, ErrLocked) || calls != 1 {
		t.Fatal("output after lock", err)
	}
}
