// 分块暂存及整体验证。Durable chunk staging and whole-file verification.
package photo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/StarTraceDev/HomeMemo/internal/video"
	"github.com/google/uuid"
)

// UploadKind validates metadata before allocating space. 分配空间前检查名称和大小。
func UploadKind(name string, size int64) (string, error) {
	if len(name) > 255 || strings.ContainsAny(name, "/\\\x00\r\n") || size <= 0 {
		return "", ErrInvalid
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
	if video.IsFormat(ext) {
		if size > video.MaxBytes {
			return "", video.ErrLimit
		}
		return "video", nil
	}
	if size > maxBytes {
		return "", ErrLimit
	}
	switch ext {
	case "jpg", "jpeg", "png":
		return "photo", nil
	case "wav", "mp3", "m4a":
		return "audio", nil
	}
	return "", ErrInvalid
}

// UploadStage 只用服务端编号生成路径。Only a server-generated ID determines the staging path.
func UploadStage(folder, id, name, digest string, size int64) (*Staged, error) {
	if uuid.Validate(id) != nil || len(id) != 36 {
		return nil, ErrInvalid
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if err := root.Mkdir("originals", 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	info, err := root.Lstat("originals")
	if err != nil || !info.IsDir() {
		return nil, ErrInvalid
	}
	dir, err := root.OpenRoot("originals")
	if err != nil {
		return nil, err
	}
	return &Staged{UploadID: id, root: dir, temp: ".upload-" + id, Record: Record{Name: name, Size: size}, Digest: digest}, nil
}

// Pause 保留断点，仅释放句柄。Release the directory without deleting a resumable file.
func (s *Staged) Pause() error { return s.root.Close() }

// AppendChunk 只在已确认偏移写入。Discard a tail left by a crash before the SQL commit.
func (s *Staged) AppendChunk(offset int64, data []byte) error {
	if offset < 0 || offset > s.Size-int64(len(data)) {
		return ErrInvalid
	}
	info, err := s.root.Lstat(s.temp)
	flags := os.O_WRONLY
	if errors.Is(err, os.ErrNotExist) && offset == 0 {
		flags |= os.O_CREATE | os.O_EXCL
	} else if err != nil || !info.Mode().IsRegular() || info.Size() < offset {
		return ErrDamaged
	}
	f, err := s.root.OpenFile(s.temp, flags, 0600)
	if err != nil {
		return err
	}
	opened, err := f.Stat()
	if err != nil || (info != nil && !os.SameFile(info, opened)) {
		f.Close()
		return ErrDamaged
	}
	if opened.Size() != offset {
		err = f.Truncate(offset)
	}
	if err == nil {
		_, err = f.WriteAt(data, offset)
	}
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if offset == 0 {
		return syncDirectory(s.root)
	}
	return nil
}

// InspectUpload 复核摘要和容器。Check the digest and container before publication.
func (s *Staged) InspectUpload(ctx context.Context) (string, error) {
	kind, err := UploadKind(s.Name, s.Size)
	if err != nil {
		return "", err
	}
	return kind, s.inspect(ctx, kind, s.Name)
}
