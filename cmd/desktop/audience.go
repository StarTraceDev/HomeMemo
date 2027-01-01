// 资料受众与授权名单。Access lists and sharing rules.

package main

import (
	"context"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
	"github.com/StarTraceDev/HomeMemo/internal/auth"
)

// BindOwner 核对并绑定内容主人。
func (a *Access) BindOwner(token, id string, confirmed bool) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		if err := s.BindOwner(ctx, token, id, confirmed); err != nil {
			return failure(err)
		}
		return Reply{Code: "ok"}
	})
}

// VerifyMember 为经核验的人物开通只读登录。
func (a *Access) VerifyMember(token, id, login, password, repeat string, confirmed bool) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		if err := s.VerifyMember(ctx, token, id, login, password, repeat, confirmed); err != nil {
			return failure(err)
		}
		return Reply{Code: "ok"}
	})
}

// UnlockMember 使用成员账号登录并作废上一会话的播放路径。
func (a *Access) UnlockMember(login, password string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		token, err := s.UnlockMember(ctx, login, password)
		if err == nil {
			a.playback.stop()
		}
		return session(token, err)
	})
}

// Audiences 读取核验名单与资料授权。
func (a *Access) Audiences(token string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		d, err := s.Audiences(ctx, token)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Directory: &d}
	})
}

// PreviewAudience 按已核实亲属关系计算实际名单。
func (a *Access) PreviewAudience(token string, item audience.Selection) Reply {
	return a.audience(token, item, false)
}

// SaveAudience 只保存核对过且仍有效的当前名单。
func (a *Access) SaveAudience(token string, item audience.Selection, confirmed bool) Reply {
	if !confirmed {
		return Reply{Code: "audienceInvalid"}
	}
	return a.audience(token, item, true)
}

func (a *Access) audience(token string, item audience.Selection, save bool) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		r, err := s.Audience(ctx, token, item, save)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Selection: &r}
	})
}

// Shared 读取受众会话中逐项核准的内容。
func (a *Access) Shared(token string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		lib, err := s.Shared(ctx, token)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Library: &lib}
	})
}

// AssignBranch 核对原管理人后任免支系管理人。
func (a *Access) AssignBranch(token, root, from, to string, confirmed bool) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		if err := s.AssignBranch(ctx, token, root, from, to, confirmed); err != nil {
			return failure(err)
		}
		return Reply{Code: "ok"}
	})
}

// BranchLinks 返回当前成员获准维护的支系关系。
func (a *Access) BranchLinks(token string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		links, err := s.BranchLinks(ctx, token)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Branch: &links}
	})
}

// BranchDates 提交关系日期修订。
func (a *Access) BranchDates(token, root, id string, revision int, start, end string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		if err := s.BranchDates(ctx, token, root, id, revision, start, end); err != nil {
			return failure(err)
		}
		return Reply{Code: "ok"}
	})
}

// Offers 列出、撤销或接受支系提名。List or resolve branch nominations.
func (a *Access) Offers(token, id, action string, confirmed bool) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		items, err := s.Offers(ctx, token, id, action, confirmed)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Offers: &items}
	})
}
