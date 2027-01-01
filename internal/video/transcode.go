// 视频海报与预览生成。Video poster and preview rendering.

package video

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/jpeg"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Output 描述已写入临时路径并校验过的海报与预览。调用方核对后自行发布或清理。
type Output struct {
	PreviewSize, PosterSize   int64
	PreviewSHA, PosterSHA     string
	Width, Height             int
	PosterWidth, PosterHeight int
	DurationMs                int64
}

// Render 用独立 FFmpeg 进程从原件生成海报和 H.264/AAC 的 MP4 预览，并写入调用方给定的临时路径。
// 进度回调收到 0–99 的整数百分比。失败或取消时本函数清理两个临时文件并返回对应错误。
func Render(ctx context.Context, in, previewPath, posterPath string, durationMs int64, progress func(int)) (out Output, err error) {
	ffmpeg, err := tool("HOMEMEMO_FFMPEG", "ffmpeg")
	if err != nil {
		return out, err
	}
	defer func() {
		if err != nil {
			os.Remove(previewPath)
			os.Remove(posterPath)
		}
	}()
	// 海报取靠前的一帧，短视频从开头抽取，避免超出末尾。
	at := durationMs / 3
	if at > 1000 {
		at = 1000
	}
	posterCtx, cancelPoster := context.WithTimeout(ctx, time.Minute)
	defer cancelPoster()
	// 单文件模式保留目录中的百分号。Single-image mode treats percent signs in paths literally.
	poster := exec.CommandContext(posterCtx, ffmpeg, "-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-protocol_whitelist", "file", "-ss", fmt.Sprintf("%.3f", float64(at)/1000), "-i", in,
		"-frames:v", "1", "-an", "-map_metadata", "-1",
		"-vf", scaleFilter(PosterEdge, PosterEdge), "-q:v", "4", "-f", "image2", "-update", "1", "-c:v", "mjpeg", posterPath)
	if output, runErr := poster.CombinedOutput(); runErr != nil {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		return out, fmt.Errorf("%w: poster (%d bytes)", ErrDecode, len(output))
	}
	if out.PosterWidth, out.PosterHeight, err = checkPoster(posterPath); err != nil {
		return out, err
	}

	// 预览限制线程和时长，丢弃原始元数据，只保留画面与声音。
	transcodeCtx, cancelTranscode := context.WithTimeout(ctx, transcodeTimeout(durationMs))
	defer cancelTranscode()
	cmd := exec.CommandContext(transcodeCtx, ffmpeg, "-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-protocol_whitelist", "file", "-i", in,
		"-map", "0:v:0", "-map", "0:a:0?", "-map_metadata", "-1", "-map_chapters", "-1",
		"-vf", scaleFilter(PreviewWidth, PreviewHeight),
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "28", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "96k", "-ac", "2",
		"-t", strconv.Itoa(int(MaxDuration/time.Second)), "-movflags", "+faststart",
		"-threads", "2", "-progress", "pipe:1", "-nostats", "-f", "mp4", previewPath)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return out, err
	}
	var stderr limitedBuffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return out, err
	}
	last := -1
	scan := bufio.NewScanner(stdout)
	scan.Buffer(make([]byte, 0, 4096), 64*1024)
	for scan.Scan() {
		line := scan.Text()
		if key, value, ok := strings.Cut(line, "="); ok && (key == "out_time_us" || key == "out_time_ms") {
			if micros, convErr := strconv.ParseInt(value, 10, 64); convErr == nil && micros > 0 && durationMs > 0 && progress != nil {
				percent := int(micros * 100 / (durationMs * 1000))
				if percent > 99 {
					percent = 99
				}
				if percent > last {
					last = percent
					progress(percent)
				}
			}
		}
	}
	waitErr := cmd.Wait()
	if waitErr != nil {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		if transcodeCtx.Err() != nil {
			return out, fmt.Errorf("%w: timeout", ErrDecode)
		}
		return out, fmt.Errorf("%w: %s", ErrDecode, stderr.String())
	}
	meta, err := checkPreview(transcodeCtx, previewPath, durationMs)
	if err != nil {
		return out, err
	}
	if out.PreviewSize, out.PreviewSHA, err = digestFile(previewPath, PreviewLimit); err != nil {
		return out, err
	}
	if out.PosterSize, out.PosterSHA, err = digestFile(posterPath, PosterLimit); err != nil {
		return out, err
	}
	out.Width, out.Height, out.DurationMs = meta.Width, meta.Height, meta.DurationMs
	if progress != nil {
		progress(100)
	}
	return out, nil
}

func scaleFilter(width, height int) string {
	return fmt.Sprintf("scale=w='min(%d,iw)':h='min(%d,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2", width, height)
}

func transcodeTimeout(durationMs int64) time.Duration {
	limit := time.Duration(durationMs) * time.Millisecond * 2
	if limit < 2*time.Minute {
		limit = 2 * time.Minute
	}
	if limit > 2*time.Hour {
		limit = 2 * time.Hour
	}
	return limit
}

func checkPoster(path string) (int, int, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 {
		return 0, 0, ErrDecode
	}
	if info.Size() > PosterLimit {
		return 0, 0, ErrOutputLimit
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	cfg, format, err := image.DecodeConfig(f)
	if err != nil || format != "jpeg" || cfg.Width < 1 || cfg.Height < 1 || max(cfg.Width, cfg.Height) > PosterEdge {
		return 0, 0, ErrDecode
	}
	return cfg.Width, cfg.Height, nil
}

func checkPreview(ctx context.Context, path string, sourceMs int64) (Meta, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 {
		return Meta{}, ErrDecode
	}
	if info.Size() > PreviewLimit {
		return Meta{}, ErrOutputLimit
	}
	meta, err := Probe(ctx, path)
	if err != nil {
		return Meta{}, ErrDecode
	}
	if meta.VideoCodec != "h264" || meta.Width%2 != 0 || meta.Height%2 != 0 || meta.Width > PreviewWidth || meta.Height > PreviewHeight {
		return Meta{}, ErrDecode
	}
	diff := meta.DurationMs - sourceMs
	if diff < 0 {
		diff = -diff
	}
	if diff > max(3000, sourceMs/10) {
		return Meta{}, ErrDecode
	}
	return meta, nil
}

func digestFile(path string, limit int64) (int64, string, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 {
		return 0, "", ErrDecode
	}
	if info.Size() > limit {
		return 0, "", ErrOutputLimit
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, limit+1))
	if err != nil || n != info.Size() {
		return 0, "", ErrDecode
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

// limitedBuffer 只保留子进程错误输出的前 4 KiB，用于内部诊断，不进入界面文案。
type limitedBuffer struct{ bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if left := 4096 - b.Len(); left > 0 {
		b.Buffer.Write(p[:min(len(p), left)])
	}
	return len(p), nil
}
