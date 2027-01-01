// 备份检查与恢复前验证。Backup inspection and restore validation.

package auth

import (
	"context"
	"errors"

	"github.com/StarTraceDev/HomeMemo/internal/backup"
	"github.com/StarTraceDev/HomeMemo/internal/database"
)

// CanInspect 允许空实例检查备份，已有管理员时始终需要有效会话。
func (s *Service) CanInspect(ctx context.Context, token string) error {
	if token != "" {
		_, err := s.Archive(ctx, token)
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	exists, err := s.Initialized(ctx)
	if err != nil {
		return err
	}
	if exists {
		return ErrLocked
	}
	return nil
}

// CheckBackup 验证独立归档并销毁隔离副本，仅向有效会话返回统计信息。
func (s *Service) CheckBackup(ctx context.Context, token, folder, key, phrase string) (report database.Inspection, err error) {
	if err := s.CanInspect(ctx, token); err != nil {
		return report, err
	}
	p, err := backup.Inspect(ctx, folder, key, phrase)
	if err != nil {
		return report, err
	}
	defer func() { err = errors.Join(err, p.Close()) }()
	report, err = database.Preflight(ctx, p)
	if err != nil {
		return database.Inspection{}, err
	}
	if err := s.CanInspect(ctx, token); err != nil {
		return database.Inspection{}, err
	}
	return report, nil
}
