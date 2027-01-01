// 桌面恢复入口，凭据改变时终止播放。End playback whenever recovery invalidates a session.
package main

import (
	"context"

	"github.com/StarTraceDev/HomeMemo/internal/auth"
)

// Recovery 签发及核对恢复码。Issue or confirm a code.
func (a *Access) Recovery(token, action, value string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		code, err := s.Recovery(ctx, token, action, value)
		if err != nil {
			return failure(err)
		}
		if action == "activate" {
			a.playback.stop()
		}
		return Reply{Code: "ok", RecoveryCode: code}
	})
}

// Recover 重置管理员密码。Reset the administrator password.
func (a *Access) Recover(code, password, repeat string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		if err := s.Recover(ctx, code, password, repeat); err != nil {
			return failure(err)
		}
		a.playback.stop()
		return Reply{Code: "ok"}
	})
}
