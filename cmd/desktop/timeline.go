// 分组时间线与检索结果。Timeline groups and search results.

package main

import (
	"context"

	"github.com/StarTraceDev/HomeMemo/internal/auth"
	"github.com/StarTraceDev/HomeMemo/internal/timeline"
)

// Timeline 按当前会话读取时间线，管理员可切换全家或某个人物。
func (a *Access) Timeline(token, scope, person string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		view, err := s.Timeline(ctx, token, scope, person)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Timeline: &view}
	})
}

// Search 在会话可读范围内按文字、标签和人物组合检索。
func (a *Access) Search(token string, query timeline.Query) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		results, err := s.Search(ctx, token, query)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Search: &results}
	})
}
