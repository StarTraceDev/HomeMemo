// 备份密钥与口令保护。Backup keys and passphrase protection.

package backup

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"unicode/utf8"

	"filippo.io/age"
)

// ErrPhrase 表示口令不符合本机密钥生成要求。
var ErrPhrase = errors.New("invalid key passphrase")

// ValidPhrase 拒绝无法在独立终端中逐行输入的口令。
func ValidPhrase(s string) bool {
	n := utf8.RuneCountInString(s)
	return n >= 15 && n <= 256 && utf8.ValidString(s) && strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\x00\r\n")
}

// StageKey 生成 age 标准身份文件。明文私钥只在内存中用于加密。
func StageKey(dest, phrase string) (result *Pending, public string, err error) {
	if !ValidPhrase(phrase) {
		return nil, "", ErrPhrase
	}
	p, err := begin(dest, "HomeMemo-Key-")
	if err != nil {
		return nil, "", err
	}
	defer func() {
		if result == nil {
			err = errors.Join(err, p.Close())
		}
	}()
	dir, err := p.root.OpenRoot(p.temp)
	if err != nil {
		return nil, "", err
	}
	defer dir.Close()
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		return nil, "", err
	}
	wrap, err := age.NewScryptRecipient(phrase)
	if err != nil {
		return nil, "", err
	}
	var data bytes.Buffer
	w, err := age.Encrypt(&data, wrap)
	if err != nil {
		return nil, "", err
	}
	if _, err = w.Write([]byte(identity.String() + "\n")); err != nil {
		return nil, "", err
	}
	if err = w.Close(); err != nil {
		return nil, "", err
	}
	public = identity.Recipient().String()
	for name, content := range map[string][]byte{"key.age": data.Bytes(), "recipient.txt": []byte(public + "\n")} {
		f, err := dir.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, "", err
		}
		_, err = f.Write(content)
		if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
			return nil, "", err
		}
		read, err := dir.ReadFile(name)
		if err != nil || !bytes.Equal(read, content) {
			return nil, "", errors.New("key verification failed")
		}
	}
	return p, public, nil
}
