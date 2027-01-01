// 存储位置选择与迁移授权。Storage selection and relocation authorization.

package auth

import (
	"context"

	"github.com/StarTraceDev/HomeMemo/internal/database"
)

// StoragePath 只向已登录的管理员展示本机位置。
func (s *Service) StoragePath(ctx context.Context, token string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return "", err
	}
	return s.db.StoragePath()
}

// Relocate 在原生窗口确认后重新鉴权。切换成功即使旧会话失效。
func (s *Service) Relocate(ctx context.Context, token, parent string) (*database.DB, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return nil, err
	}
	next, err := s.db.Relocate(ctx, parent)
	if err != nil {
		return nil, err
	}
	s.token, s.accountID, s.viewer = "", "", ""
	return next, nil
}
