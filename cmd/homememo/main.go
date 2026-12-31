package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/auth"
	"github.com/StarTraceDev/HomeMemo/internal/photo"
)

const address = "127.0.0.1:8787"

// 只有容器镜像在编译时覆盖监听地址，宿主机始终使用回环映射。
var listenAddress = address

var assetPath = regexp.MustCompile(`^assets/[a-zA-Z0-9_-]+\.(js|css)$`)

func preview(files fs.FS) (http.Handler, error) {
	return page(files, nil)
}

func page(files fs.FS, api *apiServer) (http.Handler, error) {
	index, err := fs.ReadFile(files, "index.html")
	if err != nil {
		return nil, fmt.Errorf("read index.html (run npm run build in web first): %w", err)
	}
	if len(index) == 0 {
		return nil, fmt.Errorf("empty index.html (run npm run build in web first)")
	}

	if api != nil {
		index = bytes.Replace(index, []byte("</head>"), []byte(`<meta name="homememo-api" content="`+api.bootstrap+`"></head>`), 1)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; script-src 'self'; img-src 'self' data:; media-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Host != address && r.Host != "localhost:8787" {
			http.Error(w, "Invalid host", http.StatusForbidden)
			return
		}
		if api != nil {
			w.Header().Set("Cache-Control", "no-store")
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

func run() error {
	settings := flag.String("settings", "", "serve an existing HomeMemo configuration on loopback")
	initPath := flag.String("init", "", "create a new archive at an absolute path; read password and confirmation from stdin")
	health := flag.Bool("health", false, "check the local service")
	flag.Parse()
	if *health {
		client := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, err := client.Get("http://" + address + "/healthz")
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusNoContent {
			return errors.New("archive unavailable")
		}
		return nil
	}
	if flag.NArg() != 0 {
		return errors.New("usage: homememo [-settings directory]")
	}
	if *initPath != "" {
		return initialize(*settings, *initPath, os.Stdin)
	}
	var api *apiServer
	if *settings != "" {
		db, err := openArchive(*settings)
		if err != nil {
			return err
		}
		defer db.Close()
		s := auth.New(db)
		ok, err := s.Initialized(context.Background())
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("initialize the administrator before starting HTTP")
		}
		api = newAPI(s)
	}
	files, closeFiles, err := assets()
	if err != nil {
		return err
	}
	defer closeFiles()
	handler, err := page(files, api)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr: listenAddress, Handler: handler,
		ReadTimeout: 15 * time.Second, WriteTimeout: 5 * time.Minute, ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout: 30 * time.Second,
	}
	log.Printf("HomeMemo preview at http://%s", address)
	return server.ListenAndServe()
}

func main() {
	if photo.ProbeMode() {
		os.Exit(photo.Probe())
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
