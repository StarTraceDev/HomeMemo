// 加密归档导出。Encrypted archive export.

// Package backup 将归档流直接写入 age 密文，暂存目录不包含明文载荷。
package backup

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"filippo.io/age"
)

// Recipient 仅接受单个本地公钥。拒绝密钥文件、注释、多收件人和外部插件。
func Recipient(text string) (age.Recipient, error) {
	key := strings.TrimSpace(text)
	if r, err := age.ParseHybridRecipient(key); err == nil {
		return r, nil
	}
	r, err := age.ParseX25519Recipient(key)
	if err != nil {
		return nil, errors.New("invalid age recipient")
	}
	return r, nil
}

const instructions = `HomeMemo · Encrypted backup / 加密归档
Use the independent age 1.4.0 CLI, tar and a SHA-256 utility. Work offline in this folder.
使用独立工具 age 1.4.0、tar 和 SHA-256 工具，在本目录离线执行。私钥文件单独保管。
The Mac disk image and Linux bundle include age. Windows installs age.exe next to HomeMemo.exe.
Mac 镜像和 Linux 安装介质提供 age，Windows 的 age.exe 位于程序目录。
If age is not on PATH, substitute the full path of that trusted program in the command below.
若终端找不到 age，请将命令中的 age 换成该工具的完整路径。
Keep the identity file separate. Replace /path/to/key.age with its actual path.
Run each command only after the previous succeeds. Stop on error. Use a fresh private location.
每步成功后再继续。将示例路径替换为自己的密钥文件路径。失败即停止，请使用全新、受保护的目录。

shasum -a 256 -c SHA256SUMS
mkdir restore
age -d -i "/path/to/key.age" -o restore/archive.tar archive.tar.age
cd restore
mkdir files
tar -xf archive.tar -C files
cd files
shasum -a 256 -c SHA256SUMS

Linux: use sha256sum -c SHA256SUMS if shasum is unavailable.
Windows: use the same commands in a shell with age, tar and shasum installed.
Open index.html in the files folder only after verification. The decrypted tar and extracted files are private plaintext.
核对成功后打开 files 目录中的 index.html。解密生成的 tar 和文件均为明文，需妥善保管。
Only unpack trusted archives. Checksums detect damage, not the identity of the sender.
只解包可信来源的档案。校验值可检测损坏，无法证明来源。登录密码不能解密备份。
`

// Pending 必须在会话复核后发布。调用方在所有路径上调用 Close。
type Pending struct {
	prefix string
	root   *os.Root
	temp   string
}

// Close 清理本次未发布的密文。
func (p *Pending) Close() error {
	var err error
	if p.temp != "" {
		err = p.root.RemoveAll(p.temp)
	}
	return errors.Join(err, p.root.Close())
}

// Publish 在同一卷发布已回读核对的目录。
func (p *Pending) Publish() (string, error) {
	name := p.prefix + rand.Text()[:12]
	if _, err := p.root.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
		return "", fs.ErrExist
	}
	if err := p.root.Rename(p.temp, name); err != nil {
		return "", err
	}
	p.temp = ""
	return name, nil
}

// Writer 接收归档载荷。大原件以流式写入，避免整段读入内存。
type Writer interface {
	// File 一次写入一份小载荷。
	File(name string, data []byte) error
	// Stream 按已知长度写入一份载荷，读取或长度不符时失败。
	Stream(name string, size int64, r io.Reader) error
}

// Stage 在已授权的目录生成临时包，载荷来自同一份快照。
func Stage(ctx context.Context, dest string, recipient age.Recipient, source func(Writer) error) (result *Pending, err error) {
	p, err := begin(dest, "HomeMemo-Backup-")
	if err != nil {
		return nil, err
	}
	defer func() {
		if result == nil {
			err = errors.Join(err, p.Close())
		}
	}()
	dir, err := p.root.OpenRoot(p.temp)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	const file = "archive.tar.age"
	out, err := dir.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	digest := sha256.New()
	err = encode(io.MultiWriter(out, digest), recipient, source)
	if err = errors.Join(err, out.Sync(), out.Close()); err != nil {
		return nil, err
	}
	in, err := dir.Open(file)
	if err != nil {
		return nil, err
	}
	check := sha256.New()
	_, err = io.Copy(check, in)
	if err = errors.Join(err, in.Close(), ctx.Err()); err != nil {
		return nil, err
	}
	if !bytes.Equal(digest.Sum(nil), check.Sum(nil)) {
		return nil, errors.New("backup verification failed")
	}
	for name, data := range map[string]string{"SHA256SUMS": fmt.Sprintf("%x  %s\n", check.Sum(nil), file), "README.txt": instructions} {
		f, err := dir.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		_, err = f.WriteString(data)
		if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func encode(dst io.Writer, r age.Recipient, source func(Writer) error) error {
	encrypted, err := age.Encrypt(dst, r)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(encrypted)
	if err := source(tarWriter{tw}); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return encrypted.Close()
}

type tarWriter struct{ tw *tar.Writer }

func (w tarWriter) File(name string, data []byte) error {
	return w.Stream(name, int64(len(data)), bytes.NewReader(data))
}

func (w tarWriter) Stream(name string, size int64, r io.Reader) error {
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\:") || size < 0 {
		return fs.ErrInvalid
	}
	if err := w.tw.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: size, Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	n, err := io.Copy(w.tw, io.LimitReader(r, size))
	if err != nil {
		return err
	}
	if n != size {
		return io.ErrUnexpectedEOF
	}
	return nil
}

// ErrSeparate 表示目标已是密钥或归档目录，不能将两者混在一起。
var ErrSeparate = errors.New("select a separate backup location")

func begin(dest, prefix string) (*Pending, error) {
	root, err := os.OpenRoot(dest)
	if err != nil {
		return nil, err
	}
	for _, marker := range []string{"key.age", "archive.tar.age"} {
		if _, err := root.Lstat(marker); !errors.Is(err, fs.ErrNotExist) {
			return nil, errors.Join(ErrSeparate, root.Close())
		}
	}
	p := &Pending{prefix: prefix, root: root, temp: ".homememo-" + rand.Text()}
	if err = root.Mkdir(p.temp, 0700); err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return p, nil
}
