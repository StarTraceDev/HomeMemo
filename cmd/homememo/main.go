// 应用启动与退出。Application startup and shutdown.

package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/auth"
	"github.com/StarTraceDev/HomeMemo/internal/httpapi"
	"github.com/StarTraceDev/HomeMemo/internal/photo"
)

const address = httpapi.Address

// 只有容器镜像在编译时覆盖监听地址，宿主机始终使用回环映射。
var listenAddress = address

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
		return httpapi.Initialize(*settings, *initPath, os.Stdin)
	}
	var api *httpapi.Server
	if *settings != "" {
		db, err := httpapi.OpenArchive(*settings)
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
		api = httpapi.New(s)
	}
	files, closeFiles, err := assets()
	if err != nil {
		return err
	}
	defer closeFiles()
	handler, err := httpapi.Page(files, api)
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
