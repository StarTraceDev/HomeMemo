// 备份解密和解包校验测试。Backup decryption and extraction checks tests.

package backup

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestUnpackBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		kind                   byte
		duplicate, badHash, ok bool
	}{
		{"manifest.json", tar.TypeReg, false, false, true},
		{"../outside", tar.TypeReg, false, false, false},
		{"records/../manifest.json", tar.TypeReg, false, false, false},
		{"records\\file", tar.TypeReg, false, false, false},
		{"C:/data", tar.TypeReg, false, false, false},
		{"index.html", tar.TypeSymlink, false, false, false},
		{"index.html", tar.TypeLink, false, false, false},
		{"records/person.json", tar.TypeReg, true, false, false},
		{"index.html", tar.TypeReg, false, true, false},
	} {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		put := func(name string, kind byte, text string) {
			header := &tar.Header{Name: name, Typeflag: kind, Mode: 0600, Size: int64(len(text))}
			if kind != tar.TypeReg {
				header.Linkname = "outside"
			}
			if err := tw.WriteHeader(header); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write([]byte(text)); err != nil {
				t.Fatal(err)
			}
		}
		put(tc.name, tc.kind, "")
		if tc.duplicate {
			put(tc.name, tc.kind, "")
		}
		hash := sha256.Sum256(nil)
		if tc.badHash {
			hash[0]++
		}
		put("SHA256SUMS", tar.TypeReg, fmt.Sprintf("%x  %s\n", hash, tc.name))
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		stage := filepath.Join(dir, "stage")
		if err := os.Mkdir(stage, 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := unpack(t.Context(), &buf, stage); (err == nil) != tc.ok {
			t.Fatalf("unexpected result for %q: %v", tc.name, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "outside")); !os.IsNotExist(err) {
			t.Fatal("escaped")
		}
	}
}
