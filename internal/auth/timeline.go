// 分组时间线与检索结果。Timeline groups and search results.

package auth

import (
	"context"
	"crypto/subtle"

	"github.com/StarTraceDev/HomeMemo/internal/timeline"
)

func emptyView() timeline.View {
	return timeline.View{Groups: []timeline.Group{}, Unknown: []timeline.Story{}, Tags: []timeline.TagCount{}}
}

func emptyResults() timeline.Results {
	return timeline.Results{People: []timeline.Person{}, Stories: []timeline.Story{}, Tags: []timeline.TagCount{}}
}

// Timeline 按当前会话读取时间线；管理员可选全家或某个人物，成员只看已授权故事。
func (s *Service) Timeline(ctx context.Context, token, scope, person string) (timeline.View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.viewer != "" {
		if s.token == "" || subtle.ConstantTimeCompare([]byte(s.token), []byte(token)) != 1 {
			return emptyView(), ErrLocked
		}
		return s.db.SharedTimeline(ctx, s.viewer, scope, person)
	}
	archive, err := s.authorizedArchive(ctx, token)
	if err != nil {
		return emptyView(), err
	}
	return s.db.Timeline(ctx, archive, s.accountID, scope, person)
}

// Search 按当前会话在获准内容中组合过滤；成员不接收人物索引。
func (s *Service) Search(ctx context.Context, token string, q timeline.Query) (timeline.Results, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.viewer != "" {
		if s.token == "" || subtle.ConstantTimeCompare([]byte(s.token), []byte(token)) != 1 {
			return emptyResults(), ErrLocked
		}
		return s.db.SharedSearch(ctx, s.viewer, q)
	}
	archive, err := s.authorizedArchive(ctx, token)
	if err != nil {
		return emptyResults(), err
	}
	return s.db.Search(ctx, archive, s.accountID, q)
}
