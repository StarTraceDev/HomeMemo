// 备份解密和解包校验。Backup decryption and extraction checks.

package backup

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"filippo.io/age"
	"github.com/StarTraceDev/HomeMemo/internal/photo"
	"github.com/StarTraceDev/HomeMemo/internal/video"
)

var (
	// ErrIdentity 表示密钥文件、口令或收件人不匹配。
	ErrIdentity = errors.New("cannot unlock backup")
	// ErrIntegrity 表示归档损坏、摘要不符或含危险路径。
	ErrIntegrity = errors.New("invalid backup content")
)

var payloadName = regexp.MustCompile(`^(README\.txt|index\.html|manifest\.json|index/media\.csv|browse/story-[1-9][0-9]{0,8}\.html|(schema|records)/[a-z_]{1,32}(-[0-9]{6})?\.json|originals/[a-f0-9]{2}/[a-f0-9]{64}\.(jpg|png|wav|m4a|mp3|mp4|mov|m4v|mkv|webm|avi))$`)

// Payload 是已核对的隔离载荷。文件用程序生成的扁平路径保存，不展开归档内的路径。
type Payload struct {
	Dir        string
	Files      map[string]string
	CipherHash string
}

// Close 移除本次验证创建的私有目录。
func (p *Payload) Close() error { return os.RemoveAll(p.Dir) }

func regular(name string, max int64) (*os.File, error) {
	info, err := os.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > max {
		return nil, ErrIntegrity
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) {
		f.Close()
		return nil, ErrIntegrity
	}
	return f, nil
}

func identity(path, phrase string) (age.Identity, error) {
	f, err := regular(path, 64<<10)
	if err != nil {
		return nil, ErrIdentity
	}
	defer f.Close()
	password, err := age.NewScryptIdentity(phrase)
	if err != nil {
		return nil, ErrIdentity
	}
	password.SetMaxWorkFactor(18)
	plain, err := age.Decrypt(io.LimitReader(f, 65537), password)
	if err != nil {
		return nil, ErrIdentity
	}
	keys, err := age.ParseIdentities(plain)
	if err != nil || len(keys) != 1 {
		return nil, ErrIdentity
	}
	return keys[0], nil
}

// Inspect 隔离解密并核对两层摘要。调用方须关闭返回的载荷，不能直接信任其中的业务记录。
func Inspect(ctx context.Context, folder, keyPath, phrase string) (result *Payload, err error) {
	key, err := identity(keyPath, phrase)
	if err != nil {
		return nil, err
	}
	f, err := regular(filepath.Join(folder, "archive.tar.age"), 1<<40)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	checksum, err := regular(filepath.Join(folder, "SHA256SUMS"), 256)
	if err != nil {
		return nil, err
	}
	defer checksum.Close()
	line, err := io.ReadAll(io.LimitReader(checksum, 257))
	if err != nil {
		return nil, err
	}
	digest := sha256.New()
	plain, err := age.Decrypt(io.TeeReader(f, digest), key)
	if err != nil {
		return nil, ErrIdentity
	}
	dir, err := os.MkdirTemp("", "homememo-preflight-*")
	if err != nil {
		return nil, err
	}
	defer func() {
		if result == nil {
			err = errors.Join(err, os.RemoveAll(dir))
		}
	}()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if err := photo.CheckSpace(dir, uint64(info.Size())); err != nil {
		return nil, err
	}
	files, err := unpack(ctx, plain, dir)
	if err != nil {
		return nil, err
	}
	sum := fmt.Sprintf("%x", digest.Sum(nil))
	if string(line) != sum+"  archive.tar.age\n" {
		return nil, ErrIntegrity
	}
	return &Payload{Dir: dir, Files: files, CipherHash: sum}, nil
}

func unpack(ctx context.Context, src io.Reader, dir string) (map[string]string, error) {
	tr := tar.NewReader(src)
	files := map[string]string{}
	var want bytes.Buffer
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		h, err := tr.Next()
		if err != nil || h.Typeflag != tar.TypeReg || h.Linkname != "" || h.Size < 0 || len(h.PAXRecords) > 0 {
			return nil, ErrIntegrity
		}
		// 视频原件允许更大体积，其余载荷维持 64 MiB 上限。
		maxSize := int64(64 << 20)
		if strings.HasPrefix(h.Name, "originals/") {
			maxSize = video.MaxBytes
		}
		if h.Size > maxSize {
			return nil, ErrIntegrity
		}
		if h.Name == "SHA256SUMS" {
			actual, err := io.ReadAll(tr)
			if err != nil || len(files) == 0 || !bytes.Equal(actual, want.Bytes()) {
				return nil, ErrIntegrity
			}
			if _, err := tr.Next(); err != io.EOF {
				return nil, ErrIntegrity
			}
			// 必须读到 age 的认证流末尾，tar 结束标记本身不能证明密文完整。
			if n, err := io.Copy(io.Discard, io.LimitReader(src, 1)); err != nil || n != 0 {
				return nil, ErrIntegrity
			}
			return files, nil
		}
		if len(files) >= 300000 || !payloadName.MatchString(h.Name) || files[h.Name] != "" {
			return nil, ErrIntegrity
		}
		dst, err := os.CreateTemp(dir, "part-")
		if err != nil {
			return nil, err
		}
		hash := sha256.New()
		n, err := io.Copy(io.MultiWriter(dst, hash), tr)
		if err := errors.Join(err, dst.Close()); err != nil {
			return nil, errors.Join(ErrIntegrity, err)
		}
		if n != h.Size {
			return nil, ErrIntegrity
		}
		sum := fmt.Sprintf("%x", hash.Sum(nil))
		if strings.HasPrefix(h.Name, "originals/") && !strings.HasPrefix(h.Name, "originals/"+sum[:2]+"/"+sum+".") {
			return nil, ErrIntegrity
		}
		fmt.Fprintf(&want, "%s  %s\n", sum, h.Name)
		files[h.Name] = dst.Name()
	}
}
