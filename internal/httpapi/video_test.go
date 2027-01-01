// 视频原件与预览访问测试。Video originals and preview access tests.

package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/auth"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/person"
)

func hostedVideoFixture(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "synthetic.mp4")
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=2:size=320x240:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", path}
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("generate video: %v %s", err, out)
	}
	return path
}

// 本机服务与桌面共用同一转码队列和授权规则：管理员可播放，未获授权的成员被拒绝。
func TestHostedVideo(t *testing.T) {
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("%s not available; hosted video flow remains unverified here", name)
		}
	}
	settings := filepath.Join(t.TempDir(), "settings")
	if err := location.Save(settings, filepath.Join(t.TempDir(), "data"), ""); err != nil {
		t.Fatal(err)
	}
	db, err := OpenArchive(settings)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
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
	clip := hostedVideoFixture(t, t.TempDir())
	record, err := s.ImportVideo(ctx, key, clip)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(90 * time.Second)
	for {
		list, err := s.Videos(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) == 1 && list[0].State == "done" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job not finished: %+v", list)
		}
		time.Sleep(100 * time.Millisecond)
	}
	api := New(auth.New(db))
	handler, err := Page(fstest.MapFS{"index.html": {Data: []byte("<head></head>")}}, api)
	if err != nil {
		t.Fatal(err)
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
		if w.Code != status {
			t.Fatalf("%s: %d, want %d (%s)", path, w.Code, status, w.Body.String())
		}
		if cs := w.Result().Cookies(); len(cs) > 0 && status == 200 && path == "login" {
			cookie = cs[0]
			var out struct{ Token string }
			if json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Token == "" {
				t.Fatal("csrf")
			}
			csrf = out.Token
		}
		return w.Body.String()
	}
	call("videos", "{}", 401)
	login := `{"password":"` + pass + `"}`
	call("login", login, 200)
	if body := call("videos", "{}", 200); !strings.Contains(body, record.ID) || !strings.Contains(body, `"state":"done"`) || !strings.Contains(body, `"preview":true`) {
		t.Fatal("video list", body)
	}
	request := `{"id":"` + record.ID + `"}`
	if body := call("videos/poster", request, 200); !strings.Contains(body, `"image":"/9j/`) {
		t.Fatal("poster", body)
	}
	var track struct{ Stream string }
	if json.Unmarshal([]byte(call("videos/play", request, 200)), &track) != nil || !strings.HasPrefix(track.Stream, "/videos/") {
		t.Fatal("no stream")
	}
	playback := func(status int, body string) {
		t.Helper()
		r := httptest.NewRequest("GET", "http://"+Address+track.Stream, nil)
		r.AddCookie(cookie)
		r.Header.Set("Range", "bytes=0-11")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status || status == 206 && (w.Body.String()[4:8] != "ftyp" || w.Header().Get("Content-Type") != "video/mp4") {
			t.Fatal("stream", w.Code, w.Header().Get("Content-Type"))
		}
		if status == 206 && body != "" && w.Body.String() != body {
			t.Fatal("stream body")
		}
	}
	playback(206, "")
	// 已完成的任务取消不改变状态；未知字段被拒绝。
	if body := call("videos/cancel", request, 200); !strings.Contains(body, `"state":"done"`) {
		t.Fatal("cancel done", body)
	}
	if body := call("videos/retry", request, 200); !strings.Contains(body, `"state":"done"`) {
		t.Fatal("retry done", body)
	}
	call("videos/play", `{"id":"`+record.ID+`","owner":"spoof"}`, 400)
	// 只读成员未获授权：列表、海报与播放全部拒绝。
	call("logout", "{}", 200)
	csrf = api.bootstrap
	call("login", `{"login":"example","password":"`+pass+`"}`, 200)
	call("videos", "{}", 403)
	call("videos/poster", request, 403)
	call("videos/play", request, 403)
	call("videos/retry", request, 403)
	call("videos/cancel", request, 403)
	playback(404, "")
}
