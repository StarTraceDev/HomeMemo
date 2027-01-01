// 视频原件与预览访问。Video originals and preview access.

// Package video 识别视频容器，并调用独立的 FFprobe 与 FFmpeg 进程生成受限的预览和海报。
// 本包不访问数据库，不向界面暴露磁盘路径，原件始终只读。
package video

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var (
	// ErrInvalid 表示容器不受支持、与扩展名不符或无法读取。
	ErrInvalid = errors.New("invalid video")
	// ErrLimit 表示原件字节数超过上限。
	ErrLimit = errors.New("video too large")
	// ErrTooLong 表示视频时长超过单段上限。
	ErrTooLong = errors.New("video too long")
	// ErrDamaged 表示已登记的原件无法通过校验。
	ErrDamaged = errors.New("original verification failed")
	// ErrToolMissing 表示本机缺少 FFmpeg 或 FFprobe。
	ErrToolMissing = errors.New("video tool missing")
	// ErrDecode 表示转码、抽取海报或输出校验失败。
	ErrDecode = errors.New("video decode failed")
	// ErrOutputLimit 表示生成的派生文件超过输出上限。
	ErrOutputLimit = errors.New("preview too large")
	// ErrPending 表示预览尚未生成或尚未发布。
	ErrPending = errors.New("preview pending")
)

const (
	// MaxBytes 是单个视频原件上限，与备份和恢复的单文件上限一致。
	MaxBytes = 10 << 30
	// MaxDuration 是允许探测和转码的单段时长上限。
	MaxDuration = 4 * time.Hour
	// PreviewWidth 和 PreviewHeight 限制 MP4 预览的最大画面。
	PreviewWidth, PreviewHeight = 1280, 720
	// PosterEdge 限制海报长边。
	PosterEdge = 640
	// PreviewLimit 与 PosterLimit 是派生文件的输出上限。
	PreviewLimit = 512 << 20
	PosterLimit  = 4 << 20
	// Version 是预览与海报的参数版本，文件名与任务都绑定此版本。
	Version = 1
)

var formats = []string{"mp4", "mov", "m4v", "mkv", "webm", "avi"}

// Formats 返回支持的视频容器，与 blob.format 的取值一致。
func Formats() []string { return append([]string(nil), formats...) }

// IsFormat reports whether format names a supported video container.
func IsFormat(format string) bool {
	for _, f := range formats {
		if f == format {
			return true
		}
	}
	return false
}

// Detect 只读取有界文件头并按扩展名核对容器，不调用外部进程。
// 无法确认容器、扩展名不受支持或两者不符时返回 ErrInvalid。
func Detect(head []byte, name string) (string, error) {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".mp4", ".m4v", ".mov":
		if len(head) >= 12 && string(head[4:8]) == "ftyp" {
			return ext[1:], nil
		}
	case ".mkv", ".webm":
		if len(head) >= 4 && bytes.Equal(head[:4], []byte{0x1a, 0x45, 0xdf, 0xa3}) {
			return ext[1:], nil
		}
	case ".avi":
		if len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "AVI " {
			return "avi", nil
		}
	}
	return "", ErrInvalid
}

// tool 按环境变量、程序目录和 PATH 的顺序查找外部媒体工具。
// 桌面打包时工具随程序目录提供，测试和开发机可用环境变量指向已核验的二进制。
func tool(env, name string) (string, error) {
	if path := os.Getenv(env); path != "" {
		if executable(path) {
			return path, nil
		}
		return "", ErrToolMissing
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		for _, candidate := range []string{filepath.Join(dir, name), filepath.Join(dir, "tools", name)} {
			if executable(candidate) {
				return candidate, nil
			}
		}
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", ErrToolMissing
	}
	return path, nil
}

func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

// Record 只向界面提供当前账号的视频元数据和预览任务状态，不含路径或原件摘要。
type Record struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Format     string `json:"format"`
	Size       int64  `json:"size"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	DurationMs int64  `json:"durationMs"`
	State      string `json:"state"`
	Progress   int    `json:"progress"`
	Error      string `json:"error"`
	Poster     bool   `json:"poster"`
	Preview    bool   `json:"preview"`
	Reused     bool   `json:"reused"`
}
