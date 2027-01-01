// 备份恢复与目录切换。Backup restoration and folder activation.

package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/StarTraceDev/HomeMemo/internal/backup"
	"github.com/StarTraceDev/HomeMemo/internal/database"
)

// ErrBackupChanged 表示实际选择与确认过的密文不同。
var ErrBackupChanged = errors.New("backup changed after inspection")

// CanRestore 只允许无业务记录的初始实例进入恢复流程。
func (s *Service) CanRestore(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Empty(ctx)
}

// Restore 再次核对密文与口令，创建新验证材料，不沿用源实例的登录凭据。
func (s *Service) Restore(ctx context.Context, folder, key, phrase, hash, password, repeat string) (*database.DB, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.db.Empty(ctx); err != nil {
		return nil, err
	}
	if password != repeat {
		return nil, ErrMismatch
	}
	if n := utf8.RuneCountInString(password); n < 15 || n > 256 || !utf8.ValidString(password) || strings.TrimSpace(password) == "" {
		return nil, ErrPassword
	}
	p, err := backup.Inspect(ctx, folder, key, phrase)
	if err != nil {
		return nil, err
	}
	defer p.Close()
	if p.CipherHash != hash {
		return nil, ErrBackupChanged
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	return s.db.Restore(ctx, p, database.Administrator{Profile: profile, Salt: salt, Verifier: derive(password, salt)})
}
