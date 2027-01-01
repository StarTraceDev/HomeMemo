// 家庭故事和有序附件。Family stories and ordered attachments.

package auth

import (
	"context"

	"github.com/StarTraceDev/HomeMemo/internal/story"
)

// Stories 按已解锁的账号读取故事和可关联媒体。
func (s *Service) Stories(ctx context.Context, token string) (story.Library, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	archive, err := s.authorizedArchive(ctx, token)
	if err != nil {
		return story.Library{}, err
	}
	return s.db.Stories(ctx, archive, s.accountID)
}

// SaveStory 将授权与写入置于同一临界区，禁止前端指定作者或所有人。
func (s *Service) SaveStory(ctx context.Context, token string, e story.Entry) (story.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	archive, err := s.authorizedArchive(ctx, token)
	if err != nil {
		return story.Entry{}, err
	}
	return s.db.SaveStory(ctx, archive, s.accountID, e)
}
