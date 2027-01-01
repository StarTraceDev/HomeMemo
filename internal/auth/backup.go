// 加密归档导出。Encrypted archive export.

package auth

import (
	"context"
	"errors"

	"filippo.io/age"
	"github.com/StarTraceDev/HomeMemo/internal/backup"
)

// ExportBackup 只使用收件人公钥，发布密文前在会话锁内再次授权。
func (s *Service) ExportBackup(ctx context.Context, token, dest string, recipient age.Recipient) (folder string, err error) {
	if _, err := s.Archive(ctx, token); err != nil {
		return "", err
	}
	target, err := s.db.ReadingDestination(dest)
	if err != nil {
		return "", err
	}
	pending, err := backup.Stage(ctx, target, recipient, func(out backup.Writer) error { return s.Exchange(ctx, token, target, out) })
	if err != nil {
		return "", err
	}
	return s.publish(ctx, token, pending)
}

func (s *Service) publish(ctx context.Context, token string, pending *backup.Pending) (folder string, err error) {
	defer func() { err = errors.Join(err, pending.Close()) }()
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return pending.Publish()
}

// CreateBackupKey 生成独立于登录凭据的口令保护密钥，只向界面返回公钥与目录名。
func (s *Service) CreateBackupKey(ctx context.Context, token, dest, phrase string) (string, string, error) {
	if _, err := s.Archive(ctx, token); err != nil {
		return "", "", err
	}
	target, err := s.db.ReadingDestination(dest)
	if err != nil {
		return "", "", err
	}
	pending, key, err := backup.StageKey(target, phrase)
	if err != nil {
		return "", "", err
	}
	folder, err := s.publish(ctx, token, pending)
	if err != nil {
		return "", "", err
	}
	return folder, key, nil
}
