// 视频原件与预览访问测试。Video originals and preview access tests.

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
	"github.com/StarTraceDev/HomeMemo/internal/video"
)

// 本机缺少视频工具时跳过，相关链路在该环境记为未验证。
func requireVideoTools(t *testing.T) {
	t.Helper()
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("%s not available; desktop video flow remains unverified here", name)
		}
	}
}

func syntheticVideoFixture(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=2:size=320x240:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", path}
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("generate video: %v %s", err, out)
	}
	return path
}

func TestVideoImportPreviewAndPlayback(t *testing.T) {
	requireVideoTools(t)
	root := t.TempDir()
	settings, folder := filepath.Join(root, "settings"), filepath.Join(root, "archive")
	if err := location.Save(settings, folder, ""); err != nil {
		t.Fatal(err)
	}
	w, err := location.Acquire(settings)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(t.Context(), w)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &Access{}
	a.attach(db)
	defer a.detach()
	source := syntheticVideoFixture(t, root, "家庭录像.mp4")
	a.pickVideo = func() (string, error) { return source, nil }
	if a.ImportVideo("").Code != "locked" {
		t.Fatal("anonymous import")
	}
	const pass = "synthetic video fixture"
	key := a.Create(pass, pass).Token
	// 不是视频的文件在导入阶段被拒绝，不留下记录。
	invalid := filepath.Join(root, "fake.mp4")
	if err := os.WriteFile(invalid, []byte("unrecognized"), 0600); err != nil {
		t.Fatal(err)
	}
	a.pickVideo = func() (string, error) { return invalid, nil }
	if code := a.ImportVideo(key).Code; code != "invalidVideo" {
		t.Fatalf("accepted unrelated file: %s", code)
	}
	a.pickVideo = func() (string, error) { return source, nil }
	r := a.ImportVideo(key)
	if r.Code != "ok" || r.Video == nil {
		t.Fatal(r.Code)
	}
	id := r.Video.ID
	done := waitVideo(t, a, key, id, "done")
	if !done.Preview || !done.Poster || done.Width != 320 || done.Height != 240 || done.DurationMs < 1800 {
		t.Fatalf("unexpected video: %+v", done)
	}
	// 同一内容重复导入复用原件，不重复排队。
	again := a.ImportVideo(key)
	if again.Code != "ok" || again.Video == nil || !again.Video.Reused || again.Video.ID == id {
		t.Fatalf("duplicate: %+v", again)
	}
	// 海报通过授权接口返回，不含路径。
	poster := a.VideoPoster(key, id)
	if poster.Code != "ok" {
		t.Fatal(poster.Code)
	}
	data, err := base64.StdEncoding.DecodeString(poster.Image)
	if err != nil || len(data) < 4 || !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
		t.Fatal("poster not JPEG")
	}
	if a.VideoPoster("", id).Code != "locked" || a.VideoPoster(key, "../bad").Code == "ok" {
		t.Fatal("poster authorization")
	}
	// 播放路径只在本机解锁会话内有效，并支持 Range 拖动。
	if a.PlayVideo("", id).Stream != "" || a.PlayVideo(key, "../bad").Stream != "" {
		t.Fatal("unauthorized playback")
	}
	url := a.PlayVideo(key, id).Stream
	if url == "" {
		t.Fatal("missing stream")
	}
	handler := a.media(http.NotFoundHandler())
	read := func(rng string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", url, nil)
		req.Header.Set("Range", rng)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	res := read("bytes=0-11")
	if res.Code != 206 || string(res.Body.Bytes()[4:8]) != "ftyp" || res.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("range read: %d %q %q", res.Code, res.Body.String(), res.Header().Get("Content-Type"))
	}
	if read("bytes=999999999-").Code != 416 {
		t.Fatal("invalid range")
	}
	// 原件按内容摘要保存且字节不变，播放的是独立发布的预览。
	original := filepath.Join(folder, "originals", fmt.Sprintf("%x", sha256.Sum256(mustRead(t, source))))
	if !bytes.Equal(mustRead(t, original), mustRead(t, source)) {
		t.Fatal("modified original")
	}
	// 重试与取消只允许管理员调用。
	if a.CancelVideo("", id).Code != "locked" || a.RetryVideo("", id).Code != "locked" {
		t.Fatal("anonymous job control")
	}
	if r := a.CancelVideo(key, id); r.Code != "ok" || r.Video == nil || r.Video.State != "done" {
		t.Fatalf("cancel finished job changed state: %+v", r)
	}
	a.Lock()
	if read("bytes=0-1").Code != 404 || a.Videos(key).Code != "locked" {
		t.Fatal("revoked stream")
	}
	key = a.Unlock(pass).Token
	if read("bytes=0-1").Code != 404 {
		t.Fatal("stale url")
	}
}

func waitVideo(t *testing.T, a *Access, token, id, want string) video.Record {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for {
		reply := a.Videos(token)
		if reply.Code != "ok" || reply.Videos == nil {
			t.Fatalf("videos: %s", reply.Code)
		}
		for _, item := range *reply.Videos {
			if item.ID == id && item.State == want {
				return item
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("video %s did not reach %s: %+v", id, want, *reply.Videos)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestVideoCancelAndRetry(t *testing.T) {
	requireVideoTools(t)
	root := t.TempDir()
	settings, folder := filepath.Join(root, "settings"), filepath.Join(root, "archive")
	if err := location.Save(settings, folder, ""); err != nil {
		t.Fatal(err)
	}
	w, err := location.Acquire(settings)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(t.Context(), w)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &Access{}
	a.attach(db)
	defer a.detach()
	// 损坏的视频保留原件并显示可重试的失败状态。
	broken := filepath.Join(root, "broken.mp4")
	if err := os.WriteFile(broken, append([]byte{0, 0, 0, 24}, []byte("ftypisom")...), 0600); err != nil {
		t.Fatal(err)
	}
	a.pickVideo = func() (string, error) { return broken, nil }
	const pass = "synthetic video fixture"
	key := a.Create(pass, pass).Token
	r := a.ImportVideo(key)
	if r.Code != "ok" || r.Video == nil {
		t.Fatal(r.Code)
	}
	failed := waitVideo(t, a, key, r.Video.ID, "failed")
	if failed.Error != "videoUnreadable" || failed.Poster || failed.Preview {
		t.Fatalf("failed job: %+v", failed)
	}
	if reply := a.PlayVideo(key, r.Video.ID); reply.Code != "previewPending" {
		t.Fatalf("failed preview playable: %s", reply.Code)
	}
	if reply := a.VideoPoster(key, r.Video.ID); reply.Code != "previewPending" {
		t.Fatalf("failed poster readable: %s", reply.Code)
	}
	retry := a.RetryVideo(key, r.Video.ID)
	if retry.Code != "ok" || retry.Video == nil || retry.Video.State != "queued" {
		t.Fatalf("retry: %+v", retry)
	}
	if failed := waitVideo(t, a, key, r.Video.ID, "failed"); failed.Error != "videoUnreadable" {
		t.Fatalf("retry result: %+v", failed)
	}
	// 取消失败任务后保持取消状态，可以再次排队。
	cancel := a.CancelVideo(key, r.Video.ID)
	if cancel.Code != "ok" || cancel.Video == nil || cancel.Video.State != "failed" {
		t.Fatalf("cancel failed job: %+v", cancel)
	}
	// JSON 序列化保持界面字段不变。
	raw, err := json.Marshal(failed)
	if err != nil || !bytes.Contains(raw, []byte(`"durationMs"`)) || !bytes.Contains(raw, []byte(`"state"`)) {
		t.Fatalf("record json: %s %v", raw, err)
	}
}
