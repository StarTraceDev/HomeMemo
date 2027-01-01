// 录音导入与受控播放。Recording import and authorized playback.

package auth

import (
	"context"
	"os"

	"github.com/StarTraceDev/HomeMemo/internal/photo"
)

// ImportRecording 只通过可信桌面选择器取路径。选择和复制期间可锁定，发布前再次鉴权。
func (s *Service) ImportRecording(ctx context.Context, token, path string) (photo.Record, error) {
	var empty photo.Record
	if _, err := s.Archive(ctx, token); err != nil {
		return empty, err
	}
	if path == "" {
		return empty, photo.ErrCancelled
	}
	staged, err := s.db.StageRecording(ctx, path)
	if err != nil {
		return empty, err
	}
	defer staged.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return empty, err
	}
	return s.db.CommitRecording(ctx, s.accountID, staged)
}

// Recordings 按会话确定录音归属，不接受前端指定账号。
func (s *Service) Recordings(ctx context.Context, token string) ([]photo.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return nil, err
	}
	return s.db.Recordings(ctx, s.accountID)
}

// OpenRecording 校验原件期间允许锁定，交付只读句柄前再次验证会话。
func (s *Service) OpenRecording(ctx context.Context, token, id string) (*os.File, string, error) {
	owner, err := s.MediaOwner(ctx, token, id)
	if err != nil {
		return nil, "", err
	}
	f, format, err := s.db.OpenRecording(ctx, owner, id)
	if err != nil {
		return nil, "", err
	}
	if _, err = s.MediaOwner(ctx, token, id); err != nil {
		f.Close()
		return nil, "", err
	}
	return f, format, nil
}
