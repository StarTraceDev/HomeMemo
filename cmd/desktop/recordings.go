// 录音导入与受控播放。Recording import and authorized playback.

package main

import (
	"context"
	"crypto/rand"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/auth"
)

// Recordings 返回当前账号的近期录音列表。
func (a *Access) Recordings(token string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		list, err := s.Recordings(ctx, token)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Recordings: &list}
	})
}

// track 是当前会话唯一有效的本机播放路径；video 区分视频预览与录音原件。
type track struct {
	path, token, id string
	video           bool
}
type playback struct {
	mu      sync.Mutex
	current track
}

func (p *playback) stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.current = track{}
}

func (p *playback) lookup() track {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.current
}

// PlayRecording 为当前主人签发本机临时播放路径。切换录音或锁定会使旧路径失效。
func (a *Access) PlayRecording(token, id string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		f, format, err := s.OpenRecording(ctx, token, id)
		if err != nil {
			return failure(err)
		}
		f.Close()
		p := &a.playback
		p.mu.Lock()
		defer p.mu.Unlock()
		if _, err := s.MediaOwner(ctx, token, id); err != nil {
			return failure(err)
		}
		p.current = track{path: "/recordings/" + rand.Text() + "." + format, token: token, id: id}
		return Reply{Code: "ok", Stream: p.current.path}
	})
}

type guardedReader struct {
	io.ReadSeeker
	playback *playback
	path     string
}

func (g guardedReader) Read(buf []byte) (int, error) {
	// 等待读取完成后才允许切换。Drain each read before invalidating the stream.
	g.playback.mu.Lock()
	defer g.playback.mu.Unlock()
	if g.playback.current.path != g.path {
		return 0, auth.ErrLocked
	}
	return g.ReadSeeker.Read(buf)
}

// 通过内嵌资源服务器处理 Range，不监听网络端口。每次请求重新核对会话和归属。
// 录音直接播放原件，视频只播放已发布的 MP4 预览，原件从不交给播放器。
func (a *Access) media(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		videoStream := strings.HasPrefix(r.URL.Path, "/videos/")
		if !videoStream && !strings.HasPrefix(r.URL.Path, "/recordings/") {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		tr := a.playback.lookup()
		if tr.path != r.URL.Path || tr.video != videoStream || (r.Method != "GET" && r.Method != "HEAD") {
			http.NotFound(w, r)
			return
		}
		if a.moving.Load() || !a.mu.TryRLock() {
			http.Error(w, "Archive busy", http.StatusServiceUnavailable)
			return
		}
		s := a.service
		if s == nil {
			a.mu.RUnlock()
			http.NotFound(w, r)
			return
		}
		var f *os.File
		var format string
		var err error
		if videoStream {
			f, _, err = s.OpenVideoPreview(r.Context(), tr.token, tr.id)
		} else {
			f, format, err = s.OpenRecording(r.Context(), tr.token, tr.id)
		}
		a.mu.RUnlock()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		if tr != a.playback.lookup() {
			http.NotFound(w, r)
			return
		}
		if videoStream {
			w.Header().Set("Content-Type", "video/mp4")
		} else {
			w.Header().Set("Content-Type", map[string]string{"wav": "audio/wav", "m4a": "audio/mp4", "mp3": "audio/mpeg"}[format])
		}
		http.ServeContent(w, r, "", time.Time{}, guardedReader{f, &a.playback, tr.path})
	})
}
