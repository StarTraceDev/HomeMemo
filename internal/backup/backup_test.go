// 加密归档导出测试。Encrypted archive export tests.

package backup

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
)

func TestProtectedKey(t *testing.T) {
	dest := t.TempDir()
	const phrase = "独立的虚构解密材料用于测试且无真实用途"
	p, key, err := StageKey(dest, phrase)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	dir, err := p.Publish()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dest, dir)
	data, err := os.ReadFile(filepath.Join(path, "key.age"))
	if err != nil || bytes.Contains(data, []byte("AGE-SECRET-KEY")) {
		t.Fatal("unprotected identity", err)
	}
	password, err := age.NewScryptIdentity(phrase)
	if err != nil {
		t.Fatal(err)
	}
	r, err := age.Decrypt(bytes.NewReader(data), password)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := age.ParseHybridIdentity(strings.TrimSpace(string(raw)))
	if err != nil || secret.Recipient().String() != key {
		t.Fatal("key mismatch")
	}
	recipient, err := Recipient(key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Stage(t.Context(), path, recipient, func(Writer) error { return nil }); !errors.Is(err, ErrSeparate) {
		t.Fatal("key folder reused", err)
	}
	if _, err := Stage(t.Context(), dest, recipient, func(out Writer) error {
		if err := out.File("partial", []byte("synthetic")); err != nil {
			return err
		}
		return context.Canceled
	}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(dest); err != nil || len(entries) != 1 {
		t.Fatal("partial export left behind")
	}
}
