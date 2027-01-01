// 照片缩略图与大图预览。Photo thumbnails and expanded previews.

package photo

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"os"
	"os/exec"
	"time"
)

const outputLimit = 4 << 20

func limit(kind string) int {
	switch kind {
	case "thumb":
		return 192
	case "screen":
		return 1280
	}
	return 0
}

// 只在图片子进程执行。保持比例，小图不放大，透明像素合成到白底。
func render(src image.Image, edge int) int {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	scale := max(w, h, edge)
	dw, dh := max(1, w*edge/scale), max(1, h*edge/scale)
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var r, g, b, n uint64
			for j := y * h / dh; j < (y+1)*h/dh; j++ {
				for i := x * w / dw; i < (x+1)*w/dw; i++ {
					rr, gg, bb, aa := src.At(i, j).RGBA()
					r += uint64(rr + 65535 - aa)
					g += uint64(gg + 65535 - aa)
					b += uint64(bb + 65535 - aa)
					n++
				}
			}
			dst.SetRGBA(x, y, color.RGBA{uint8(r / n >> 8), uint8(g / n >> 8), uint8(b / n >> 8), 255})
		}
	}
	var buf bytes.Buffer
	if jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 85}) != nil || buf.Len() > outputLimit {
		return 2
	}
	if _, err := buf.WriteTo(os.Stdout); err != nil {
		return 2
	}
	return 0
}

func validJPEG(data []byte, edge int) bool {
	if len(data) < 4 || len(data) > outputLimit || !bytes.HasSuffix(data, []byte{255, 217}) {
		return false
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	return err == nil && cfg.Width > 0 && cfg.Height > 0 && max(cfg.Width, cfg.Height) <= edge
}

func directory(root *os.Root, name string) (*os.Root, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, ErrInvalid
	}
	return root.OpenRoot(name)
}

// 文件名绑定来源、用途和处理版本，校验值防止误用损坏或放错位置的缓存。
func checksum(key string, data []byte) []byte {
	h := sha256.New()
	h.Write([]byte(key))
	h.Write(data)
	return h.Sum(nil)
}

func cached(root *os.Root, key string, edge int) ([]byte, error) {
	info, err := root.Lstat(key)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, ErrInvalid
	}
	f, err := root.Open(key)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, outputLimit+sha256.Size+1))
	if err != nil {
		return nil, err
	}
	if len(b) <= sha256.Size {
		return nil, nil
	}
	data := b[sha256.Size:]
	if !bytes.Equal(b[:sha256.Size], checksum(key, data)) || !validJPEG(data, edge) {
		return nil, nil
	}
	return data, nil
}

func publishPreview(root *os.Root, key string, data []byte) error {
	temp := ".preview-" + rand.Text()
	f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(temp)
	_, err = f.Write(append(checksum(key, data), data...))
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return root.Rename(temp, key)
}

// 桌面进程同时只生成一张，避免多张大图同时解码或重复发布。
var worker = make(chan struct{}, 1)

// Preview 从独占档案读取已授权的派生物。缓存缺失或损坏时校验原件并重新生成。
func Preview(ctx context.Context, folder, digest string, size int64, large bool) ([]byte, error) {
	if raw, err := hex.DecodeString(digest); err != nil || len(raw) != sha256.Size || size < 1 || size > maxBytes {
		return nil, ErrInvalid
	}
	select {
	case worker <- struct{}{}:
		defer func() { <-worker }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	kind := "thumb"
	if large {
		kind = "screen"
	}
	key := digest + "-" + kind + "-v1"
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if err := root.Mkdir("renditions", 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	cache, err := directory(root, "renditions")
	if err != nil {
		return nil, err
	}
	defer cache.Close()
	if b, err := cached(cache, key, limit(kind)); err != nil || b != nil {
		return b, err
	}
	originals, err := directory(root, "originals")
	if err != nil {
		return nil, err
	}
	defer originals.Close()
	s := Staged{root: originals, Digest: digest, Record: Record{Size: size}}
	input, err := s.openVerified(ctx, digest)
	if err != nil {
		return nil, err
	}
	defer input.Close()
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, probeFlag, kind)
	cmd.Stdin = input
	data, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	if !validJPEG(data, limit(kind)) {
		return nil, ErrInvalid
	}
	if err := publishPreview(cache, key, data); err != nil {
		return nil, err
	}
	return data, nil
}
