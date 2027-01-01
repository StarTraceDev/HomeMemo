// 媒体格式与尺寸探测。Media format and dimension checks.

// Package photo 校验本地照片并以内容摘要保存原件。
package photo

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	"runtime/debug"
	"time"
)

const probeFlag = "--homememo-photo-probe"

// ProbeMode 识别仅从标准输入读取图片的子进程。
func ProbeMode() bool {
	return (len(os.Args) == 2 || len(os.Args) == 3 && limit(os.Args[2]) > 0) && os.Args[1] == probeFlag
}

// Probe 在独立进程中先限制像素数，再完整解码，按调用模式输出尺寸或派生 JPEG。
func Probe() int {
	debug.SetMemoryLimit(512 << 20)
	cfg, format, err := image.DecodeConfig(os.Stdin)
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Height > 50000000/cfg.Width {
		return 1
	}
	if _, err := os.Stdin.Seek(0, 0); err != nil {
		return 2
	}
	img, kind, err := image.Decode(os.Stdin)
	if err != nil || kind != format || img.Bounds().Dx() != cfg.Width || img.Bounds().Dy() != cfg.Height {
		return 1
	}
	if len(os.Args) == 3 {
		return render(img, limit(os.Args[2]))
	}
	if err := json.NewEncoder(os.Stdout).Encode(dimensions{format, cfg.Width, cfg.Height}); err != nil {
		return 2
	}
	return 0
}

type dimensions struct {
	Format        string
	Width, Height int
}

func probe(ctx context.Context, f *os.File) (dimensions, error) {
	var d dimensions
	exe, err := os.Executable()
	if err != nil {
		return d, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, probeFlag)
	cmd.Stdin = f
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return d, ErrInvalid
		}
		return d, err
	}
	if json.Unmarshal(out, &d) != nil || d.Width <= 0 || d.Height <= 0 || d.Height > 50000000/d.Width || (d.Format != "jpeg" && d.Format != "png") {
		return dimensions{}, ErrInvalid
	}
	return d, nil
}
