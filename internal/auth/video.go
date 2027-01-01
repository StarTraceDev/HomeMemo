// 视频原件与预览访问。Video originals and preview access.

package auth

import (
	"context"
	"os"

	"github.com/StarTraceDev/HomeMemo/internal/photo"
	"github.com/StarTraceDev/HomeMemo/internal/video"
)

// ImportVideo 只通过可信桌面选择器取路径。复制期间可锁定，发布前再次鉴权。
func (s *Service) ImportVideo(ctx context.Context, token, path string) (video.Record, error) {
	var empty video.Record
	if _, err := s.Archive(ctx, token); err != nil {
		return empty, err
	}
	if path == "" {
		return empty, photo.ErrCancelled
	}
	staged, err := s.db.StageVideo(ctx, path)
	if err != nil {
		return empty, err
	}
	defer staged.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return empty, err
	}
	return s.db.CommitVideo(ctx, s.accountID, staged)
}

// Videos 按会话确定视频归属，返回预览任务状态，不接受前端指定账号。
func (s *Service) Videos(ctx context.Context, token string) ([]video.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return nil, err
	}
	return s.db.Videos(ctx, s.accountID)
}

// VideoPoster 在读取前后核对会话与可见范围，成员只能读取已获授权的媒体海报。
func (s *Service) VideoPoster(ctx context.Context, token, id string) ([]byte, error) {
	owner, err := s.MediaOwner(ctx, token, id)
	if err != nil {
		return nil, err
	}
	data, err := s.db.VideoPoster(ctx, owner, id)
	if _, check := s.MediaOwner(ctx, token, id); check != nil {
		return nil, check
	}
	return data, err
}

// OpenVideoPreview 在交付预览句柄前后复核会话和可见范围，每次播放请求都要重新校验。
func (s *Service) OpenVideoPreview(ctx context.Context, token, id string) (*os.File, int64, error) {
	owner, err := s.MediaOwner(ctx, token, id)
	if err != nil {
		return nil, 0, err
	}
	f, size, err := s.db.OpenVideoPreview(ctx, owner, id)
	if err != nil {
		return nil, 0, err
	}
	if _, err = s.MediaOwner(ctx, token, id); err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, size, nil
}

// RetryVideo 仅管理员可把失败或已取消的任务重新排队；只读成员不能触发写入。
func (s *Service) RetryVideo(ctx context.Context, token, id string) (video.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return video.Record{}, err
	}
	return s.db.RetryVideo(ctx, s.accountID, id)
}

// CancelVideo 仅管理员可取消排队或运行中的转码任务。
func (s *Service) CancelVideo(ctx context.Context, token, id string) (video.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return video.Record{}, err
	}
	return s.db.CancelVideo(ctx, s.accountID, id)
}
