package location

import (
	"os"
	"path/filepath"
	"testing"
)

func TestChooseAndRelocate(t *testing.T) {
	base := t.TempDir()
	parent := filepath.Join(base, "家庭 资料")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(base, "settings")
	path := filepath.Join(parent, "HomeMemo Data")
	if err := Save(settings, path, ""); err != nil {
		t.Fatal(err)
	}
	got, err := Load(settings)
	if err != nil || got.Path != path || got.ID == "" {
		t.Fatalf("load %v %v", got, err)
	}
	if info, err := os.Stat(filepath.Join(settings, "location.json")); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("private settings required")
	}
	moved := filepath.Join(base, "新位置")
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	prev, err := Load(settings)
	if err == nil || prev.ID != got.ID {
		t.Fatal("lost folder not reported")
	}
	if err := Save(settings, path, prev.ID); err == nil {
		t.Fatal("silently recreated folder")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("created substitute")
	}
	if err := Save(settings, moved, prev.ID); err != nil {
		t.Fatal(err)
	}
	if next, err := Load(settings); err != nil || next.Path != moved || next.ID != got.ID {
		t.Fatalf("relocate %v %v", next, err)
	}
}

func TestNeverAdoptUnrelatedLocation(t *testing.T) {
	base := t.TempDir()
	settings := filepath.Join(base, "settings")
	foreign := filepath.Join(base, "other")
	if err := os.Mkdir(foreign, 0700); err != nil {
		t.Fatal(err)
	}
	if err := Save(settings, foreign, ""); err == nil {
		t.Fatal("unrelated directory accepted")
	}
	if err := Save(settings, filepath.Join(base, "missing", "data"), ""); err == nil {
		t.Fatal("missing parent accepted")
	}
	if _, err := os.Stat(filepath.Join(settings, "location.json")); !os.IsNotExist(err) {
		t.Fatal("saved an invalid destination")
	}
	path := filepath.Join(base, "data")
	if err := Save(settings, path, ""); err != nil {
		t.Fatal(err)
	}
	got, _ := Load(settings)
	link := filepath.Join(base, "alias")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if err := Save(settings, link, got.ID); err == nil {
		t.Fatal("unexpected symlink")
	}
	if err := Save(settings, foreign, got.ID); err == nil {
		t.Fatal("lost identity")
	}
	if err := Save(settings, filepath.Join(base, "new"), ""); err == nil {
		t.Fatal("replaced existing preferences")
	}
	if err := os.WriteFile(filepath.Join(path, marker), []byte("another"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(settings); err == nil {
		t.Fatal("wrong folder accepted")
	}
}

func TestInvalidPreferencesAndUnwritableParent(t *testing.T) {
	base := t.TempDir()
	settings := filepath.Join(base, "settings")
	parent := filepath.Join(base, "readonly")
	if err := os.Mkdir(parent, 0500); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() != 0 && Save(settings, filepath.Join(parent, "data"), "") == nil {
		t.Fatal("unwritable folder accepted")
	}
	if err := os.MkdirAll(settings, 0700); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(settings, "location.json")
	if err := os.WriteFile(config, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(settings); err == nil {
		t.Fatal("invalid preferences accepted")
	}
	if err := Save(settings, filepath.Join(base, "new"), ""); err == nil {
		t.Fatal("invalid preferences overwritten")
	}
}
