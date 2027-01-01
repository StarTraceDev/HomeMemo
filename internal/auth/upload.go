// 上传操作的账号边界。Bind every upload operation to the current administrator.
package auth

import (
	"context"
	"github.com/StarTraceDev/HomeMemo/internal/database"
)

// Upload 在同一会话锁内校验身份和更新断点。Serialize authorization with checkpoint writes.
func (s *Service) Upload(ctx context.Context, token, action, id string, info database.UploadInfo, offset int64, data []byte) (database.Upload, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return database.Upload{}, err
	}
	switch action {
	case "begin":
		return s.db.BeginUpload(ctx, s.accountID, info)
	case "status":
		return s.db.UploadStatus(ctx, s.accountID, id)
	case "append":
		return s.db.AppendUpload(ctx, s.accountID, id, offset, data)
	case "complete":
		return s.db.CompleteUpload(ctx, s.accountID, id)
	}
	return database.Upload{}, database.ErrUploadMissing
}
