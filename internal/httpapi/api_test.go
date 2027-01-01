// 回环接口路由、会话和媒体流测试。Loopback routes, sessions and media streams tests.

package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/auth"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/story"
)

func TestHostedArchive(t *testing.T) {
	settings := filepath.Join(t.TempDir(), "settings")
	if _, err := OpenArchive(settings); err == nil {
		t.Fatal("missing settings")
	}
	if err := location.Save(settings, filepath.Join(t.TempDir(), "data"), ""); err != nil {
		t.Fatal(err)
	}
	db, err := OpenArchive(settings)
	if err != nil {
		t.Fatal(err)
	}
	s := auth.New(db)
	ctx := t.Context()
	const pass = "synthetic example password"
	key, err := s.Create(ctx, pass, pass)
	if err != nil {
		t.Fatal(err)
	}
	owner, _ := s.SavePerson(ctx, key, person.Profile{Name: "owner"})
	member, _ := s.SavePerson(ctx, key, person.Profile{Name: "viewer"})
	if s.BindOwner(ctx, key, owner.ID, true) != nil || s.VerifyMember(ctx, key, member.ID, "example", pass, pass, true) != nil {
		t.Fatal("member")
	}
	if _, err := s.SaveStory(ctx, key, story.Entry{Title: "private", Body: "secret", Tags: []string{"私密"}}); err != nil {
		t.Fatal(err)
	}
	wav := filepath.Join(t.TempDir(), "sample.wav")
	if err := os.WriteFile(wav, append([]byte("RIFF0000WAVE"), make([]byte, 72)...), 0600); err != nil {
		t.Fatal(err)
	}
	audio, err := s.ImportRecording(ctx, key, wav)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = OpenArchive(settings)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	api := New(auth.New(db))
	handler, err := Page(fstest.MapFS{"index.html": {Data: []byte("<head></head>")}}, api)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("GET", "http://"+Address+"/offline.js", nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), api.bootstrap) || !strings.Contains(w.Body.String(), "homememo-offline") {
		t.Fatal("offline shell leaked credentials or unavailable")
	}
	for _, tc := range []struct {
		host string
		want int
	}{{Address, 204}, {"other.invalid", 403}} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "http://"+tc.host+"/healthz", nil))
		if w.Code != tc.want {
			t.Fatal(w.Code)
		}
	}
	var cookie *http.Cookie
	csrf := api.bootstrap
	origin := "http://" + Address
	call := func(path, body string, status int) string {
		t.Helper()
		r := httptest.NewRequest("POST", "http://"+Address+"/api/v1/"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		r.Header.Set("X-HomeMemo-CSRF", csrf)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d, want %d", path, w.Code, status)
		}
		if cs := w.Result().Cookies(); len(cs) > 0 && status == 200 && path == "login" {
			cookie = cs[0]
			if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || strings.Contains(w.Body.String(), cookie.Value) {
				t.Fatal("session exposed")
			}
			var out struct{ Token string }
			if json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Token == "" {
				t.Fatal("csrf")
			}
			csrf = out.Token
		}
		return w.Body.String()
	}
	call("people", "{}", 401)
	login := `{"password":"` + pass + `"}`
	origin = "https://example.org"
	call("login", login, 403)
	origin = "http://" + Address
	call("login", login, 200)
	if !strings.Contains(call("stories", "{}", 200), "secret") {
		t.Fatal("admin")
	}
	call("people/save", `{"name":"new"}`, 200)
	call("people/save", `{"name":"x","owner":"spoof"}`, 400)
	call("people/save", strings.Repeat(" ", 1<<20+1), 413)
	if body := call("timeline", `{"scope":"family","person":""}`, 200); !strings.Contains(body, `"unknown"`) || !strings.Contains(body, `"total":1`) {
		t.Fatal("timeline route", body)
	}
	if body := call("search", `{"text":"secret"}`, 200); !strings.Contains(body, `"search"`) || !strings.Contains(body, `"total":1`) || !strings.Contains(body, "私密") {
		t.Fatal("search route", body)
	}
	call("timeline", `{"scope":"team"}`, 400)
	call("search", `{"text":"secret","owner":"spoof"}`, 400)
	request := `{"id":"` + audio.ID + `"}`
	var track struct{ Stream string }
	if json.Unmarshal([]byte(call("recordings/play", request, 200)), &track) != nil || !strings.HasPrefix(track.Stream, "/recordings/") {
		t.Fatal("no stream")
	}
	playback := func(status int) {
		t.Helper()
		r := httptest.NewRequest("GET", "http://"+Address+track.Stream, nil)
		r.AddCookie(cookie)
		r.Header.Set("Range", "bytes=0-3")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != status || status == 206 && w.Body.String() != "RIFF" {
			t.Fatal("stream", w.Code)
		}
	}
	check := `{"ids":["` + audio.ID + `","missing"]}`
	if got := call("offline/check", check, 200); !strings.Contains(got, audio.ID) || strings.Contains(got, "missing") {
		t.Fatal("wrong cache access", got)
	}
	playback(206)
	old, token := cookie, csrf
	csrf = api.bootstrap
	call("login", `{"login":"example","password":"`+pass+`"}`, 200)
	playback(404)
	if got := call("offline/check", check, 200); strings.Contains(got, audio.ID) {
		t.Fatal("cached asset visible to another viewer")
	}
	call("recordings/play", request, 403)
	call("people", "{}", 403)
	call("stories", "{}", 403)
	if strings.Contains(call("shared", "{}", 200), "secret") {
		t.Fatal("leak")
	}
	if body := call("timeline", `{"scope":"family"}`, 200); strings.Contains(body, "private") || !strings.Contains(body, `"total":0`) {
		t.Fatal("member timeline leak", body)
	}
	if body := call("search", `{"text":"secret"}`, 200); strings.Contains(body, "private") || !strings.Contains(body, `"total":0`) {
		t.Fatal("member search leak", body)
	}
	call("timeline", `{"scope":"person","person":"x"}`, 400)
	call("search", `{"text":"secret","person":"`+owner.ID+`"}`, 400)
	next := csrf
	csrf = token
	call("shared", "{}", 403)
	csrf = next
	call("logout", "{}", 200)
	call("shared", "{}", 401)
	csrf = api.bootstrap
	call("login", login, 200)
	api.expires = time.Now().Add(-time.Second)
	call("archive", "{}", 401)
	cookie, csrf = old, token
	call("people", "{}", 401)
}

func TestExplicitInit(t *testing.T) {
	base := t.TempDir()
	settings := filepath.Join(base, "settings")
	data := filepath.Join(base, "archive")
	const input = "synthetic test password\nsynthetic test password\n"
	if err := Initialize(settings, data, strings.NewReader(input)); err != nil {
		t.Fatal(err)
	}
	if err := Initialize(settings, data, strings.NewReader(input)); err == nil {
		t.Fatal("overwritten")
	}
	if err := os.Rename(data, data+".saved"); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenArchive(settings); err == nil {
		t.Fatal("lost mount")
	}
	if _, err := os.Stat(data); !os.IsNotExist(err) {
		t.Fatal("recreated directory")
	}
}
