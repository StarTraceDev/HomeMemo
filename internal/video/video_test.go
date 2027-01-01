// 视频原件与预览访问测试。Video originals and preview access tests.

package video

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func toolsAvailable(t *testing.T) {
	t.Helper()
	if _, err := tool("HOMEMEMO_FFMPEG", "ffmpeg"); err != nil {
		t.Skip("ffmpeg not available; video transcoding remains unverified in this environment")
	}
	if _, err := tool("HOMEMEMO_FFPROBE", "ffprobe"); err != nil {
		t.Skip("ffprobe not available; video probing remains unverified in this environment")
	}
}

// 生成合成测试视频：只包含测试图案和正弦音，不含任何真实资料。
func fixtureVideo(t *testing.T, dir, name string, width, height, seconds int, withAudio bool) string {
	t.Helper()
	ffmpeg, err := tool("HOMEMEMO_FFMPEG", "ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=" + itoa(seconds) + ":size=" + itoa(width) + "x" + itoa(height) + ":rate=10"}
	if withAudio {
		args = append(args, "-f", "lavfi", "-i", "sine=frequency=440:duration="+itoa(seconds), "-c:a", "aac", "-shortest")
	}
	args = append(args, "-c:v", "libx264", "-pix_fmt", "yuv420p", path)
	if out, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("generate fixture: %v %s", err, out)
	}
	return path
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}

func TestDetect(t *testing.T) {
	ftyp := append([]byte{0, 0, 0, 24}, []byte("ftypisom")...)
	ftyp = append(ftyp, make([]byte, 8)...)
	ebml := []byte{0x1a, 0x45, 0xdf, 0xa3, 0x01, 0x00}
	avi := append([]byte("RIFF"), make([]byte, 4)...)
	avi = append(avi, []byte("AVI ")...)
	for _, tc := range []struct {
		name string
		head []byte
		want string
	}{
		{"clip.mp4", ftyp, "mp4"},
		{"clip.MOV", ftyp, "mov"},
		{"clip.m4v", ftyp, "m4v"},
		{"clip.mkv", ebml, "mkv"},
		{"clip.webm", ebml, "webm"},
		{"clip.avi", avi, "avi"},
	} {
		got, err := Detect(tc.head, tc.name)
		if err != nil || got != tc.want {
			t.Fatalf("%s: %q %v", tc.name, got, err)
		}
	}
	for _, tc := range []struct {
		name string
		head []byte
	}{
		{"clip.mp4", []byte("not a video at all")},
		{"clip.avi", ftyp},
		{"clip.mkv", []byte{0x1a, 0x45}},
		{"clip.txt", ftyp},
		{"clip.wav", []byte("RIFF\x00\x00\x00\x00WAVE")},
		{"clip.mp4", nil},
	} {
		if _, err := Detect(tc.head, tc.name); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s accepted", tc.name)
		}
	}
}

func TestProbeAndRender(t *testing.T) {
	toolsAvailable(t)
	ctx := context.Background()
	dir := t.TempDir()
	source := fixtureVideo(t, dir, "sample.mp4", 640, 360, 2, true)
	meta, err := Probe(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Width != 640 || meta.Height != 360 || meta.VideoCodec != "h264" || meta.AudioCodec != "aac" {
		t.Fatalf("unexpected metadata: %+v", meta)
	}
	if meta.DurationMs < 1800 || meta.DurationMs > 2200 {
		t.Fatalf("unexpected duration: %d", meta.DurationMs)
	}
	preview, poster := filepath.Join(dir, "preview.mp4"), filepath.Join(dir, "poster.jpg")
	progress := []int{}
	out, err := Render(ctx, source, preview, poster, meta.DurationMs, func(p int) { progress = append(progress, p) })
	if err != nil {
		t.Fatal(err)
	}
	if out.PreviewSize < 1 || out.PosterSize < 1 || len(out.PreviewSHA) != 64 || len(out.PosterSHA) != 64 {
		t.Fatalf("missing output digest: %+v", out)
	}
	if out.Width != 640 || out.Height != 360 || out.PosterWidth != 640 || out.PosterHeight != 360 {
		t.Fatalf("unexpected output dimensions: %+v", out)
	}
	rendered, err := Probe(ctx, preview)
	if err != nil || rendered.VideoCodec != "h264" || rendered.Width != 640 || rendered.Height != 360 {
		t.Fatalf("preview not playable: %+v %v", rendered, err)
	}
	if info, err := os.Stat(poster); err != nil || info.Size() != out.PosterSize {
		t.Fatal("poster missing", err)
	}
	if len(progress) == 0 || progress[len(progress)-1] != 100 {
		t.Fatalf("progress not reported: %v", progress)
	}
	// 原件在转码前后保持不变。
	before, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Render(ctx, source, filepath.Join(dir, "again.mp4"), filepath.Join(dir, "again.jpg"), meta.DurationMs, nil)
	if err != nil || again.PreviewSHA != out.PreviewSHA {
		t.Fatal("transcoding modified the original or was not deterministic", err)
	}
	after, err := os.ReadFile(source)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("original changed")
	}
}

func TestRenderLimitsAndFailures(t *testing.T) {
	toolsAvailable(t)
	ctx := context.Background()
	dir := t.TempDir()
	// 大尺寸视频输出限制在 1280×720 以内。
	wide := fixtureVideo(t, dir, "wide.mp4", 1920, 1080, 1, false)
	meta, err := Probe(ctx, wide)
	if err != nil {
		t.Fatal(err)
	}
	preview, poster := filepath.Join(dir, "wide-preview.mp4"), filepath.Join(dir, "wide-poster.jpg")
	out, err := Render(ctx, wide, preview, poster, meta.DurationMs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Width > PreviewWidth || out.Height > PreviewHeight || out.Width%2 != 0 || out.Height%2 != 0 {
		t.Fatalf("preview exceeds limits: %+v", out)
	}
	// 损坏的视频无法探测，转码失败时清理临时输出。
	broken := filepath.Join(dir, "broken.mp4")
	if err := os.WriteFile(broken, append([]byte{0, 0, 0, 24}, []byte("ftypisom")...), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Probe(ctx, broken); !errors.Is(err, ErrInvalid) {
		t.Fatalf("broken video accepted: %v", err)
	}
	badPreview, badPoster := filepath.Join(dir, "bad.mp4"), filepath.Join(dir, "bad.jpg")
	if _, err := Render(ctx, broken, badPreview, badPoster, 1000, nil); !errors.Is(err, ErrDecode) {
		t.Fatalf("broken video rendered: %v", err)
	}
	for _, name := range []string{badPreview, badPoster} {
		if _, err := os.Stat(name); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("temporary output left behind: %s", name)
		}
	}
	// 取消会终止转码并清理输出。
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	cancelledPreview, cancelledPoster := filepath.Join(dir, "cancelled.mp4"), filepath.Join(dir, "cancelled.jpg")
	if _, err := Render(cancelCtx, wide, cancelledPreview, cancelledPoster, meta.DurationMs, nil); err == nil {
		t.Fatal("cancelled render succeeded")
	}
	for _, name := range []string{cancelledPreview, cancelledPoster} {
		if _, err := os.Stat(name); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("cancelled output left behind: %s", name)
		}
	}
}

func TestMissingTool(t *testing.T) {
	// 环境变量指向不存在的工具时必须明确报告缺失，而不是退回 PATH 中任意程序。
	t.Setenv("HOMEMEMO_FFMPEG", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("HOMEMEMO_FFPROBE", filepath.Join(t.TempDir(), "missing"))
	if _, err := Probe(context.Background(), "clip.mp4"); !errors.Is(err, ErrToolMissing) {
		t.Fatalf("probe without tool: %v", err)
	}
	dir := t.TempDir()
	if _, err := Render(context.Background(), "clip.mp4", filepath.Join(dir, "a.mp4"), filepath.Join(dir, "a.jpg"), 1000, nil); !errors.Is(err, ErrToolMissing) {
		t.Fatalf("render without tool: %v", err)
	}
}

func TestTranscodeTimeout(t *testing.T) {
	if got := transcodeTimeout(2000); got < 2*60e9 {
		t.Fatalf("short video timeout too small: %v", got)
	}
	if got := transcodeTimeout(int64(MaxDuration.Milliseconds())); got.String() != "2h0m0s" {
		t.Fatalf("long video timeout not capped: %v", got)
	}
}

func TestScaleFilter(t *testing.T) {
	if !strings.Contains(scaleFilter(PreviewWidth, PreviewHeight), "min(1280,iw)") {
		t.Fatal("preview scale filter changed")
	}
}
