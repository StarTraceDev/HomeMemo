// 回环接口路由、会话和媒体流。Loopback routes, sessions and media streams.

// Package httpapi 提供仅限本机访问的档案服务。It serves the archive over loopback.
package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
	"github.com/StarTraceDev/HomeMemo/internal/auth"
	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/reply"
	"github.com/StarTraceDev/HomeMemo/internal/story"
	"github.com/StarTraceDev/HomeMemo/internal/timeline"
)

// OpenArchive 打开已存在的档案并启动转码。Open an existing archive and start its worker.
func OpenArchive(settings string) (*database.DB, error) {
	folder, err := location.Load(settings)
	if err != nil {
		return nil, err
	}
	if folder.ID == "" {
		return nil, os.ErrNotExist
	}
	w, err := location.Acquire(settings)
	if err != nil {
		return nil, err
	}
	db, err := database.Open(context.Background(), w)
	if err != nil {
		return nil, err
	}
	// 后台转码队列与桌面端共用同一实现，退出时由 Close 停止并等待。
	db.StartVideoJobs()
	return db, nil
}

// Server shares the desktop authentication policy. 与桌面共用单个活动会话。Cookie 仅传给服务端，页面只持有独立的防伪令牌。
type Server struct {
	mu                                        sync.Mutex
	service                                   *auth.Service
	bootstrap, session, csrf, path, recording string
	expires                                   time.Time
}

// New 创建独立的服务会话。Create an isolated loopback session.
func New(s *auth.Service) *Server { return &Server{service: s, bootstrap: rand.Text()} }

type result map[string]any

func respond(w http.ResponseWriter, status int, code string, data result) {
	if data == nil {
		data = result{}
	}
	data["code"] = code
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func reject(w http.ResponseWriter, err error) {
	var review *audience.Review
	if errors.As(err, &review) {
		respond(w, 409, "reviewLoss", result{"losses": review.Losses})
		return
	}
	code := reply.Code(err)
	status := 400
	// 媒体访问可能同时匹配规则错误和权限拒绝，保留桌面错误码并返回禁止访问。
	if errors.Is(err, auth.ErrDenied) {
		status = http.StatusForbidden
	}
	switch code {
	case "locked", "denied":
		status = 403
	case "conflict", "exists":
		status = 409
	case "wait":
		status = 429
	case "unavailable":
		status = 500
	}
	respond(w, status, code, nil)
}

func decode(r *http.Request, v any) bool {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	return d.Decode(v) == nil && d.Decode(new(any)) == io.EOF
}

func (a *Server) reset() {
	a.service.Lock()
	a.session, a.csrf, a.path, a.recording = "", "", "", ""
}

func (a *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	if r.Host != Address && r.Host != "localhost:8787" {
		respond(w, 403, "denied", nil)
		return
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if r.URL.Path == "/api/v1/uploads" || strings.HasPrefix(r.URL.Path, "/api/v1/uploads/") {
		a.upload(w, r, scheme+"://"+r.Host)
		return
	}
	media := strings.HasPrefix(r.URL.Path, "/recordings/") || strings.HasPrefix(r.URL.Path, "/videos/")
	if !media && (r.Method != "POST" || r.Header.Get("Origin") != scheme+"://"+r.Host || r.Header.Get("Content-Type") != "application/json") {
		respond(w, 403, "denied", nil)
		return
	}
	if !media {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			respond(w, 413, "invalid", nil)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	ctx := r.Context()
	s := a.service
	csrf := r.Header.Get("X-HomeMemo-CSRF")
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/")
	if path == "recover" {
		var in struct{ Code, Password, Repeat string }
		if csrf != a.bootstrap || !decode(r, &in) {
			respond(w, 403, "denied", nil)
			return
		}
		if err := s.Recover(ctx, in.Code, in.Password, in.Repeat); err != nil {
			reject(w, err)
			return
		}
		a.reset()
		respond(w, 200, "ok", nil)
		return
	}
	if path == "login" {
		var in struct {
			Login    *string
			Password string
		}
		if csrf != a.bootstrap || !decode(r, &in) {
			respond(w, 403, "denied", nil)
			return
		}
		var key string
		var err error
		if in.Login == nil {
			key, err = s.Unlock(ctx, in.Password)
		} else {
			key, err = s.UnlockMember(ctx, *in.Login, in.Password)
		}
		if err != nil {
			reject(w, err)
			return
		}
		a.session, a.csrf, a.path, a.recording = key, rand.Text(), "", ""
		a.expires = time.Now().Add(30 * time.Minute)
		http.SetCookie(w, &http.Cookie{Name: "hm_session", Value: key, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil})
		respond(w, 200, "ok", result{"token": a.csrf})
		return
	}
	c, err := r.Cookie("hm_session")
	if time.Now().After(a.expires) && a.session != "" {
		a.reset()
	}
	if err != nil || a.session == "" || c.Value != a.session {
		respond(w, 401, "locked", nil)
		return
	}
	key := a.session
	if media {
		if a.path != r.URL.Path || (r.Method != "GET" && r.Method != "HEAD") {
			http.NotFound(w, r)
			return
		}
		videoStream := strings.HasPrefix(r.URL.Path, "/videos/")
		var f *os.File
		var format string
		var err error
		if videoStream {
			f, _, err = s.OpenVideoPreview(ctx, key, a.recording)
		} else {
			f, format, err = s.OpenRecording(ctx, key, a.recording)
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		if videoStream {
			w.Header().Set("Content-Type", "video/mp4")
		} else {
			w.Header().Set("Content-Type", map[string]string{"wav": "audio/wav", "mp3": "audio/mpeg", "m4a": "audio/mp4"}[format])
		}
		// 慢速播放不能阻塞锁定。每次读取都检查旧播放路径和会话。
		a.mu.Unlock()
		defer a.mu.Lock()
		http.ServeContent(w, r, "", time.Time{}, streamReader{f, a, key, r.URL.Path})
		return
	}
	if csrf != a.csrf {
		respond(w, 403, "denied", nil)
		return
	}
	if path == "logout" {
		a.reset()
		http.SetCookie(w, &http.Cookie{Name: "hm_session", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil})
		respond(w, 200, "locked", nil)
		return
	}
	send := func(field string, value any, err error) {
		if err != nil {
			reject(w, err)
			return
		}
		out := result{}
		if field != "" {
			out[field] = value
		}
		respond(w, 200, "ok", out)
	}
	invalid := func() { respond(w, 400, "invalid", nil) }
	switch path {
	case "recovery":
		var in struct{ Action, Value string }
		if !decode(r, &in) {
			invalid()
			return
		}
		code, err := s.Recovery(ctx, key, in.Action, in.Value)
		if err == nil && in.Action == "activate" {
			a.reset()
		}
		send("recoveryCode", code, err)
	case "archive":
		v, e := s.Archive(ctx, key)
		send("archive", v, e)
	case "people":
		v, e := s.People(ctx, key)
		send("people", v, e)
	case "people/save":
		var p person.Profile
		if !decode(r, &p) {
			invalid()
			return
		}
		v, e := s.SavePerson(ctx, key, p)
		send("person", v, e)
	case "relationships":
		var q struct{ Focus string }
		if !decode(r, &q) {
			invalid()
			return
		}
		v, e := s.Relationships(ctx, key, q.Focus)
		send("relationships", v, e)
	case "relationships/save":
		var q struct {
			Link   person.Relationship
			Losses []audience.Loss
		}
		if !decode(r, &q) {
			invalid()
			return
		}
		v, e := s.ConfirmRelationship(ctx, key, q.Link, q.Losses)
		send("relationship", v, e)
	case "stories":
		v, e := s.Stories(ctx, key)
		send("library", v, e)
	case "timeline":
		var q struct{ Scope, Person string }
		if !decode(r, &q) {
			invalid()
			return
		}
		v, e := s.Timeline(ctx, key, q.Scope, q.Person)
		send("timeline", v, e)
	case "search":
		var q timeline.Query
		if !decode(r, &q) {
			invalid()
			return
		}
		v, e := s.Search(ctx, key, q)
		send("search", v, e)
	case "trash":
		var q database.TrashRequest
		if !decode(r, &q) {
			invalid()
			return
		}
		v, e := s.Trash(ctx, key, q)
		if q.Action != "list" && e == nil {
			a.path, a.recording = "", ""
		}
		send("trash", v, e)
	case "stories/save":
		var p story.Entry
		if !decode(r, &p) {
			invalid()
			return
		}
		v, e := s.SaveStory(ctx, key, p)
		send("story", v, e)
	case "offline/check":
		var q struct{ IDs []string }
		if !decode(r, &q) || len(q.IDs) > 256 {
			invalid()
			return
		}
		granted := []string{}
		for _, id := range q.IDs {
			if s.CanPreview(ctx, key, id) {
				granted = append(granted, id)
			}
		}
		send("granted", granted, nil)
	case "photos":
		v, e := s.Photos(ctx, key)
		send("photos", v, e)
	case "photos/preview":
		var q struct {
			ID    string
			Large bool
		}
		if !decode(r, &q) {
			invalid()
			return
		}
		v, e := s.PhotoPreview(ctx, key, q.ID, q.Large)
		send("image", v, e)
	case "recordings":
		v, e := s.Recordings(ctx, key)
		send("recordings", v, e)
	case "recordings/play":
		var q struct{ ID string }
		if !decode(r, &q) {
			invalid()
			return
		}
		f, format, e := s.OpenRecording(ctx, key, q.ID)
		if e != nil {
			reject(w, e)
			return
		}
		f.Close()
		a.path, a.recording = "/recordings/"+rand.Text()+"."+format, q.ID
		send("stream", a.path, nil)
	case "videos":
		v, e := s.Videos(ctx, key)
		send("videos", v, e)
	case "videos/poster":
		var q struct{ ID string }
		if !decode(r, &q) {
			invalid()
			return
		}
		v, e := s.VideoPoster(ctx, key, q.ID)
		send("image", v, e)
	case "videos/play":
		var q struct{ ID string }
		if !decode(r, &q) {
			invalid()
			return
		}
		f, _, e := s.OpenVideoPreview(ctx, key, q.ID)
		if e != nil {
			reject(w, e)
			return
		}
		f.Close()
		a.path, a.recording = "/videos/"+rand.Text()+".mp4", q.ID
		send("stream", a.path, nil)
	case "videos/retry":
		var q struct{ ID string }
		if !decode(r, &q) {
			invalid()
			return
		}
		v, e := s.RetryVideo(ctx, key, q.ID)
		send("video", v, e)
	case "videos/cancel":
		var q struct{ ID string }
		if !decode(r, &q) {
			invalid()
			return
		}
		v, e := s.CancelVideo(ctx, key, q.ID)
		send("video", v, e)
	case "shared":
		v, e := s.Shared(ctx, key)
		send("library", v, e)
	case "audiences":
		v, e := s.Audiences(ctx, key)
		send("directory", v, e)
	case "audiences/owner":
		var q struct {
			ID        string
			Confirmed bool
		}
		if !decode(r, &q) {
			invalid()
			return
		}
		send("", nil, s.BindOwner(ctx, key, q.ID, q.Confirmed))
	case "audiences/member":
		var q struct {
			ID, Login, Password, Repeat string
			Confirmed                   bool
		}
		if !decode(r, &q) {
			invalid()
			return
		}
		send("", nil, s.VerifyMember(ctx, key, q.ID, q.Login, q.Password, q.Repeat, q.Confirmed))
	case "audiences/preview", "audiences/save":
		var q struct {
			Item      audience.Selection
			Confirmed bool
		}
		save := path == "audiences/save"
		if !decode(r, &q) || save && !q.Confirmed {
			invalid()
			return
		}
		v, e := s.Audience(ctx, key, q.Item, save)
		send("selection", v, e)
	case "branches/offers":
		var q struct {
			ID, Action string
			Confirmed  bool
		}
		if !decode(r, &q) {
			invalid()
			return
		}
		v, e := s.Offers(ctx, key, q.ID, q.Action, q.Confirmed)
		send("offers", v, e)
	case "branches":
		v, e := s.BranchLinks(ctx, key)
		send("branch", v, e)
	case "branches/assign":
		var q struct {
			Root, From, To string
			Confirmed      bool
		}
		if !decode(r, &q) {
			invalid()
			return
		}
		send("", nil, s.AssignBranch(ctx, key, q.Root, q.From, q.To, q.Confirmed))
	case "branches/dates":
		var q struct {
			Root, ID, Start, End string
			Revision             int
		}
		if !decode(r, &q) {
			invalid()
			return
		}
		send("", nil, s.BranchDates(ctx, key, q.Root, q.ID, q.Revision, q.Start, q.End))
	default:
		respond(w, 404, "unavailable", nil)
	}
}

type streamReader struct {
	io.ReadSeeker
	api           *Server
	session, path string
}

func (r streamReader) Read(b []byte) (int, error) {
	r.api.mu.Lock()
	defer r.api.mu.Unlock()
	if r.session != r.api.session || r.path != r.api.path || time.Now().After(r.api.expires) {
		return 0, auth.ErrLocked
	}
	return r.ReadSeeker.Read(b)
}
