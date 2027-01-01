// 仅允许管理员管理自己的回收站。Enforce ownership before any trash operation.
package auth

import (
	"context"

	"github.com/StarTraceDev/HomeMemo/internal/database"
)

func (s *Service) Trash(ctx context.Context, token string, r database.TrashRequest) ([]database.TrashItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	archive, err := s.authorizedArchive(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.db.Trash(ctx, archive, s.accountID, r)
}
