package auth

import (
	"context"

	"github.com/StarTraceDev/HomeMemo/internal/photo"
)

// ImportPhoto 只通过可信桌面选择器取路径。选择、复制和解码期间可锁定，发布前再次鉴权。
func (s *Service) ImportPhoto(ctx context.Context, token, path string) (photo.Record, error) {
	var empty photo.Record
	if _, err := s.Archive(ctx, token); err != nil {
		return empty, err
	}
	if path == "" {
		return empty, photo.ErrCancelled
	}
	staged, err := s.db.StagePhoto(ctx, path)
	if err != nil {
		return empty, err
	}
	defer staged.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return empty, err
	}
	return s.db.CommitPhoto(ctx, s.accountID, staged)
}

// Photos 按会话确定照片归属，不接受前端指定账号。
func (s *Service) Photos(ctx context.Context, token string) ([]photo.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return nil, err
	}
	return s.db.Photos(ctx, s.accountID)
}
