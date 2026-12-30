package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

const address = "127.0.0.1:8787"

var assetPath = regexp.MustCompile(`^assets/[a-zA-Z0-9_-]+\.(js|css)$`)

func preview(files fs.FS) (http.Handler, error) {
	index, err := fs.ReadFile(files, "index.html")
	if err != nil {
		return nil, fmt.Errorf("read index.html (run npm run build in web first): %w", err)
	}
	if len(index) == 0 {
		return nil, fmt.Errorf("empty index.html (run npm run build in web first)")
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; script-src 'self'; img-src 'self' data:; media-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Host != address && r.Host != "localhost:8787" {
			http.Error(w, "Invalid host", http.StatusForbidden)
			return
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

func run() error {
	// 构建目录中的符号链接也不能越过目录边界。
	root, err := os.OpenRoot("web/dist")
	if err != nil {
		return fmt.Errorf("open web/dist (run npm run build in web first): %w", err)
	}
	defer root.Close()
	handler, err := preview(root.FS())
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr: address, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	log.Printf("HomeMemo preview at http://%s", address)
	return server.ListenAndServe()
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
