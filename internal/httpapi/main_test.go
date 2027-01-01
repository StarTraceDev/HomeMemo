// 静态预览页面与主机校验测试。Static preview pages and host validation tests.

package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestPreview(t *testing.T) {
	files := fstest.MapFS{
		"index.html":         {Data: []byte("home")},
		"homememo.svg":       {Data: []byte("<svg/>")},
		"assets/page.js":     {Data: []byte("script")},
		"assets/page.css":    {Data: []byte("style")},
		"assets/page.js.map": {Data: []byte("source")},
		"private.json":       {Data: []byte("private")},
	}
	handler, err := preview(files)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path string
		status       int
		body         string
	}{
		{"GET", "/", 200, "home"},
		{"HEAD", "/", 200, ""},
		{"GET", "/homememo.svg", 200, "<svg/>"},
		{"GET", "/assets/page.js?v=1", 200, "script"},
		{"GET", "/assets/page.css", 200, "style"},
		{"POST", "/", 405, ""},
		{"GET", "/assets/", 404, ""},
		{"GET", "/assets/page.js.map", 404, ""},
		{"GET", "/assets/../private.json", 404, ""},
		{"GET", "/private.json", 404, ""},
		{"GET", "/assets/missing.js", 404, ""},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(tc.method, "http://"+Address+tc.path, nil)
			handler.ServeHTTP(w, r)
			if w.Code != tc.status || (w.Code == http.StatusOK && w.Body.String() != tc.body) {
				t.Fatalf("response: %d %q", w.Code, w.Body.String())
			}
			if w.Header().Get("Content-Security-Policy") == "" {
				t.Error("missing content policy")
			}
		})
	}
}

func TestMissingBuild(t *testing.T) {
	if _, err := preview(fstest.MapFS{}); err == nil {
		t.Fatal("expected an error for a missing index.html")
	}
}

func TestUntrustedHost(t *testing.T) {
	handler, err := preview(fstest.MapFS{"index.html": {Data: []byte("home")}})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("GET", "http://other.invalid/", nil))
	if w.Code != http.StatusForbidden {
		t.Fatalf("unexpected status %d", w.Code)
	}
}
