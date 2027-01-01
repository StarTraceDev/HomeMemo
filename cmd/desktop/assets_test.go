// 内嵌界面资源测试。Embedded interface assets tests.

package main

import (
	"strings"
	"testing"
	"testing/fstest"
)

func sampleBuild() fstest.MapFS {
	return fstest.MapFS{
		"index.html":       {Data: []byte(`<html><head><link rel="icon" href="/homememo.svg"><link rel="stylesheet" href="/assets/start.css"><script type="module" src="/assets/start.js"></script></head></html>`)},
		"homememo.svg":     {Data: []byte("<svg/>")},
		"assets/start.css": {Data: []byte("body{}")},
		"assets/start.js":  {Data: []byte("boot()")},
	}
}

func TestDesktopAssets(t *testing.T) {
	files := sampleBuild()
	if err := validateAssets(files); err != nil {
		t.Fatal(err)
	}
	for name := range files {
		t.Run(name, func(t *testing.T) {
			for _, empty := range []bool{false, true} {
				broken := sampleBuild()
				if empty {
					broken[name].Data = nil
				} else {
					delete(broken, name)
				}
				if err := validateAssets(broken); err == nil || !strings.Contains(err.Error(), name) {
					t.Fatalf("missing or empty %s: %v", name, err)
				}
			}
		})
	}
}

func TestRejectInvalidEntry(t *testing.T) {
	for _, src := range []string{"https://example.invalid/start.js", "//example.invalid/start.js", "/assets/../start.js", "/src/main.tsx", "/assets/other.js"} {
		t.Run(src, func(t *testing.T) {
			files := sampleBuild()
			index := files["index.html"]
			index.Data = []byte(strings.Replace(string(index.Data), "/assets/start.js", src, 1))
			if err := validateAssets(files); err == nil {
				t.Fatalf("accepted %s", src)
			}
		})
	}
}

func TestRejectMissingEntryScript(t *testing.T) {
	files := fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}
	if err := validateAssets(files); err == nil {
		t.Fatal("accepted an empty page")
	}
}
