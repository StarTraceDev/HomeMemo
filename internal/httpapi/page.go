// 页面路由与静态资源白名单。Page routing and asset allowlist.

package httpapi

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const Address = "127.0.0.1:8787"

var assetPath = regexp.MustCompile(`^assets/[a-zA-Z0-9_-]+\.(js|css)$`)

func preview(files fs.FS) (http.Handler, error) {
	return Page(files, nil)
}

// Page 按白名单提供静态文件，可选挂载本地接口。Serve bundled assets with an optional local API.
func Page(files fs.FS, api *Server) (http.Handler, error) {
	index, err := fs.ReadFile(files, "index.html")
	if err != nil {
		return nil, fmt.Errorf("read index.html (run npm run build in web first): %w", err)
	}
	if len(index) == 0 {
		return nil, fmt.Errorf("empty index.html (run npm run build in web first)")
	}

	var worker []byte
	if api != nil {
		worker = workerScript(index)
		index = bytes.Replace(index, []byte("</head>"), []byte(`<meta name="homememo-api" content="`+api.bootstrap+`"></head>`), 1)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; script-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; worker-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Host != Address && r.Host != "localhost:8787" {
			http.Error(w, "Invalid host", http.StatusForbidden)
			return
		}
		if api != nil {
			w.Header().Set("Cache-Control", "no-store")
			if r.URL.Path == "/offline.js" && r.Method == "GET" {
				w.Header().Set("Content-Type", "application/javascript")
				w.Write(worker)
				return
			}
			if r.URL.Path == "/healthz" && r.Method == "GET" {
				ok, err := api.service.Initialized(r.Context())
				if err != nil || !ok {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if strings.HasPrefix(r.URL.Path, "/api/v1/") || strings.HasPrefix(r.URL.Path, "/recordings/") || strings.HasPrefix(r.URL.Path, "/videos/") {
				api.ServeHTTP(w, r)
				return
			}
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		// 只开放启动页使用的构建产物，不提供目录列表、源码或档案接口。
		name := strings.TrimPrefix(r.URL.Path, "/")
		data := index
		switch {
		case name == "" || name == "index.html":
			name = "index.html"
		case name == "homememo.svg" || assetPath.MatchString(name):
			var err error
			data, err = fs.ReadFile(files, name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
		default:
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
	}), nil
}
