// 阅读包文件写入与发布。Reading copy creation and publication.

package reader

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// WAV 仅封装 16 kHz 单声道 PCM，不继承原始文件名、封面和标签。
func WAV(encoded string) ([]byte, error) {
	if len(encoded) > 32<<20 {
		return nil, ErrSelection
	}
	pcm, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(pcm) == 0 || len(pcm)%2 != 0 {
		return nil, ErrSelection
	}
	b := make([]byte, 44, len(pcm)+44)
	copy(b, "RIFF")
	copy(b[8:], "WAVEfmt ")
	copy(b[36:], "data")
	for offset, v := range map[int]int{4: len(pcm) + 36, 16: 16, 20: 65537, 24: 16000, 28: 32000, 32: 1048578, 40: len(pcm)} {
		binary.LittleEndian.PutUint32(b[offset:], uint32(v))
	}
	return append(b, pcm...), nil
}

// Staged 持有选择目录内的临时子目录。调用方须在结束时调用 Close。
type Staged struct {
	parent      *os.Root
	temp, final string
}

// Close 仅清理尚未发布的本次临时目录。
func (s *Staged) Close() error {
	var err error
	if s.temp != "" {
		err = s.parent.RemoveAll(s.temp)
	}
	return errors.Join(err, s.parent.Close())
}

// Publish 在调用方复核授权后同卷改名，不复用既有阅读包。
func (s *Staged) Publish() (string, error) {
	if _, err := s.parent.Lstat(s.final); !errors.Is(err, os.ErrNotExist) {
		return "", os.ErrExist
	}
	if err := s.parent.Rename(s.temp, s.final); err != nil {
		return "", err
	}
	s.temp = ""
	return s.final, nil
}

// Stage 写入受限目录，核对落盘字节并生成相对路径清单。失败不发布残缺阅读包。
func Stage(ctx context.Context, dest string, b Book, load func(string) ([]byte, error)) (*Staged, error) {
	if !filepath.IsAbs(dest) || len(b.Pages) == 0 {
		return nil, ErrSelection
	}
	parent, err := os.OpenRoot(dest)
	if err != nil {
		return nil, err
	}
	s := &Staged{parent: parent, temp: ".homememo-" + rand.Text(), final: "HomeMemo-" + rand.Text()[:12]}
	if err := parent.Mkdir(s.temp, 0700); err != nil {
		parent.Close()
		return nil, err
	}
	ready := false
	defer func() {
		if !ready {
			s.Close()
		}
	}()
	dir, err := parent.OpenRoot(s.temp)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	var sums strings.Builder
	write := func(name string, data []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		f, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
			return err
		}
		file, err := dir.Open(name)
		if err != nil {
			return err
		}
		hash := sha256.New()
		_, err = io.Copy(hash, io.LimitReader(file, int64(len(data))+1))
		if err := errors.Join(err, file.Close()); err != nil {
			return err
		}
		digest := sha256.Sum256(data)
		if !bytes.Equal(hash.Sum(nil), digest[:]) {
			return errors.New("reading package verification failed")
		}
		if name != "SHA256SUMS" {
			fmt.Fprintf(&sums, "%x  %s\n", digest, name)
		}
		return nil
	}
	for _, m := range b.files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, err := load(m.id)
		if err != nil {
			return nil, err
		}
		if err := write(m.Path, data); err != nil {
			return nil, err
		}
	}
	if err := render(b, write); err != nil {
		return nil, err
	}
	if err := write("SHA256SUMS", []byte(sums.String())); err != nil {
		return nil, err
	}
	ready = true
	return s, nil
}
