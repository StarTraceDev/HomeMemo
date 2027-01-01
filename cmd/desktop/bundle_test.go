//go:build production

// 桌面应用构建资源测试。Desktop bundle contents tests.

package main

import (
	"io/fs"
	"testing"

	"github.com/StarTraceDev/HomeMemo/web"
)

func TestEmbeddedBuild(t *testing.T) {
	assets, err := web.Assets()
	if err != nil {
		t.Fatal(err)
	}
	if err := validateAssets(assets); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../go.mod", "src/main.tsx", "package.json", "contracts/fixtures/family.json"} {
		if _, err := fs.Stat(assets, name); err == nil {
			t.Fatalf("unexpected desktop resource: %s", name)
		}
	}
}
