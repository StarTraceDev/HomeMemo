// 离线阅读包内容选择测试。Offline reading copy selection tests.

package reader

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/story"
)

func TestReaderSelection(t *testing.T) {
	lib := story.Library{Stories: []story.Entry{
		{ID: "one", Revision: 2, Title: "<script>alert(0)</script>", Body: "<img src=x onerror=alert(1)>\n饭桌", Place: "河边", Date: "约 1990 年", People: []string{"one-person"}, Assets: []string{"audio", "skip"}},
		{ID: "private", Revision: 1, Title: "PRIVATE", Body: "SECRET", People: []string{"absent"}},
	}, Media: []story.Media{{ID: "audio", Format: "wav", Name: "PRIVATE.wav"}, {ID: "skip", Format: "png", Name: "SECRET.png"}}}
	people := []person.Profile{{ID: "one-person", Name: "小禾", Notes: "SECRET"}, {ID: "absent", Name: "PRIVATE"}}
	req := Request{Confirmed: true, Stories: []Choice{{ID: "one", Revision: 2, Assets: []string{"audio"}}}, Audio: map[string]string{"audio": "AAAAAA=="}}
	for _, bad := range []Choice{{ID: "one", Revision: 1}, {ID: "missing", Revision: 1}, {ID: "one", Revision: 2, Assets: []string{"outside"}}} {
		invalid := req
		invalid.Stories = []Choice{bad}
		if _, err := Select(invalid, lib, people); err == nil {
			t.Fatal("invalid choice accepted")
		}
	}
	book, err := Select(req, lib, people)
	if err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	tmp, err := Stage(t.Context(), dest, book, func(id string) ([]byte, error) { return WAV(req.Audio[id]) })
	if err != nil {
		t.Fatal(err)
	}
	defer tmp.Close()
	name, err := tmp.Publish()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(dest, name)
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	all := append(read("index.html"), read("story-1.html")...)
	for _, s := range []string{"SECRET", "PRIVATE", "<script", "<img src=x", "https://", "one-person"} {
		if bytes.Contains(all, []byte(s)) {
			t.Fatal("unsafe export", s)
		}
	}
	for _, s := range []string{"小禾", "1990", "&lt;script&gt;", "media-1.wav", "约 1990 年", "<audio"} {
		if !bytes.Contains(all, []byte(s)) {
			t.Fatal("missing content", s)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(string(read("SHA256SUMS"))), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || fmt.Sprintf("%x", sha256.Sum256(read(fields[1]))) != fields[0] {
			t.Fatal("invalid checksum")
		}
	}
	if _, err := Stage(t.Context(), dest, book, func(string) ([]byte, error) { return nil, os.ErrNotExist }); err == nil {
		t.Fatal("missing media")
	}
	if entries, _ := os.ReadDir(dest); len(entries) != 1 {
		t.Fatal("partial export")
	}
}
