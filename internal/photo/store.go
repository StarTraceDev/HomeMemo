// 媒体原件暂存与摘要校验。Original media staging and digest checks.

package photo

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/StarTraceDev/HomeMemo/internal/video"
)

var (
	// ErrInvalid 表示图片无效、损坏或不支持。
	ErrInvalid = errors.New("invalid photo")
	// ErrLimit 表示字节数超过限制。
	ErrLimit = errors.New("photo too large")
	// ErrDamaged 表示已有原件无法通过校验。
	ErrDamaged = errors.New("original verification failed")
	// ErrCancelled 表示用户取消选择。
	ErrCancelled = errors.New("selection cancelled")
)

const maxBytes = 64 << 20

// Record 只向界面提供当前账号的媒体元数据，不含路径或原件摘要。
type Record struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Size   int64  `json:"size"`
	Reused bool   `json:"reused"`
}

// Staged 持有已校验的临时文件及其受限目录。用完须调用 Close。
type Staged struct {
	Record
	Digest, Format string
	UploadID       string
	root           *os.Root
	temp           string
}

type cancellable struct {
	ctx context.Context
	src io.Reader
}

func (r cancellable) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(b)
}

func (s *Staged) verify(ctx context.Context, name string) error {
	f, err := s.openVerified(ctx, name)
	if err != nil {
		return err
	}
	return f.Close()
}

// 校验后复用同一只读句柄，避免再次按路径打开被替换的文件。
func (s *Staged) openVerified(ctx context.Context, name string) (*os.File, error) {
	info, err := s.root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() != s.Size {
		return nil, ErrDamaged
	}
	f, err := s.root.Open(name)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
		}
	}()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, ErrDamaged
	}
	h := sha256.New()
	n, err := io.Copy(h, cancellable{ctx, io.LimitReader(f, s.Size+1)})
	if err != nil {
		return nil, err
	}
	if n != s.Size || fmt.Sprintf("%x", h.Sum(nil)) != s.Digest {
		return nil, ErrDamaged
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}
	ok = true
	return f, nil
}

// Prepare 从原生选择器返回的普通文件只读复制，校验落盘字节，再交给解码子进程。
func Prepare(ctx context.Context, folder, path string) (*Staged, error) {
	return prepare(ctx, folder, path, "photo")
}

// PrepareRecording 复用原件暂存流程，只识别容器，解码失败不丢弃原件。
func PrepareRecording(ctx context.Context, folder, path string) (*Staged, error) {
	return prepare(ctx, folder, path, "audio")
}

// PrepareVideo 复用原件暂存流程，只核对视频容器与大小，元数据由后台任务探测。
func PrepareVideo(ctx context.Context, folder, path string) (*Staged, error) {
	return prepare(ctx, folder, path, "video")
}

func prepare(ctx context.Context, folder, path, kind string) (*Staged, error) {
	if !filepath.IsAbs(path) {
		return nil, ErrInvalid
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, ErrInvalid
	}
	limit := int64(maxBytes)
	if kind == "video" {
		limit = video.MaxBytes
	}
	if info.Size() > limit {
		return nil, ErrLimit
	}
	src, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	opened, err := src.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, ErrInvalid
	}
	archive, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	defer archive.Close()
	if err := archive.Mkdir("originals", 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	dir, err := archive.Lstat("originals")
	if err != nil || !dir.IsDir() {
		return nil, ErrInvalid
	}
	root, err := archive.OpenRoot("originals")
	if err != nil {
		return nil, err
	}
	s := &Staged{root: root, temp: ".import-" + rand.Text(), Record: Record{Name: filepath.Base(path), Size: info.Size()}}
	if err := space(filepath.Join(folder, "originals"), uint64(s.Size)); err != nil {
		root.Close()
		return nil, err
	}
	f, err := root.OpenFile(s.temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		root.Close()
		return nil, err
	}
	ready := false
	defer func() {
		if !ready {
			s.Close()
		}
	}()
	defer func() {
		if f != nil {
			f.Close()
		}
	}()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), cancellable{ctx, io.LimitReader(src, s.Size+1)})
	if err != nil {
		return nil, err
	}
	after, err := src.Stat()
	if err != nil || n != s.Size || after.Size() != s.Size || !after.ModTime().Equal(info.ModTime()) {
		return nil, ErrInvalid
	}
	if err := f.Sync(); err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	f = nil
	s.Digest = fmt.Sprintf("%x", h.Sum(nil))
	if err := s.inspect(ctx, kind, path); err != nil {
		return nil, err
	}
	ready = true
	return s, nil
}

// 桌面和分块上传共享相同的内容验证。Use the same content checks for native and resumable imports.
func (s *Staged) inspect(ctx context.Context, kind, path string) error {
	input, err := s.openVerified(ctx, s.temp)
	if err != nil {
		return err
	}
	defer input.Close()
	if kind == "audio" {
		s.Format, err = recordingFormat(input, path)
		if err != nil {
			return err
		}

		return nil
	}
	if kind == "video" {
		var head [64]byte
		n, err := io.ReadFull(input, head[:])
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return ErrInvalid
		}
		if s.Format, err = video.Detect(head[:n], path); err != nil {
			return err
		}

		return nil
	}
	d, err := probe(ctx, input)
	if err != nil {
		return err
	}
	ext := strings.ToLower(filepath.Ext(path))
	if (d.Format == "jpeg" && ext != ".jpg" && ext != ".jpeg") || (d.Format == "png" && ext != ".png") {
		return ErrInvalid
	}
	s.Width, s.Height, s.Format = d.Width, d.Height, d.Format

	return nil
}

// Publish 原子创建同卷硬链接，不覆盖已有文件。复用之前必须重新核对全部字节。
func (s *Staged) Publish(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.verify(ctx, s.temp); err != nil {
		return err
	}
	err := s.root.Link(s.temp, s.Digest)
	if errors.Is(err, os.ErrExist) {
		s.Reused = true
		if err := s.verify(ctx, s.Digest); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	return syncDirectory(s.root)
}

// Close 仅清理本次导入的临时名字，已发布的原件不可由失败路径删除。
func (s *Staged) Close() error { return errors.Join(s.root.Remove(s.temp), s.root.Close()) }

// NoSpace 判断原件写入是否因剩余空间不足而失败。
func NoSpace(err error) bool { return errors.Is(err, syscall.ENOSPC) || diskFull(err) }

// CheckSpace 预检目标卷的可用字节，预留文件系统开销。
func CheckSpace(path string, size uint64) error {
	if size > ^uint64(0)-(1<<20) {
		return syscall.ENOSPC
	}
	return space(path, size)
}
