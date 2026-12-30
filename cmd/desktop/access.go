package main

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/auth"
	"github.com/StarTraceDev/HomeMemo/internal/database"
)

// Access 仅向内嵌页面绑定桌面登录操作。选目录期间保持未连接状态。
type Access struct {
	mu      sync.RWMutex
	service *auth.Service
}

// Reply 在登录成功时带会话，在鉴权读取后带档案 ID。失败只返回语言无关的代码。
type Reply struct {
	Code    string `json:"code"`
	Token   string `json:"token,omitempty"`
	Archive string `json:"archive,omitempty"`
}

func (a *Access) attach(db *database.DB) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.service = auth.New(db)
}

func (a *Access) detach() {
	// 等待已开始的操作完成，再让桌面入口关闭数据库。
	a.mu.Lock()
	defer a.mu.Unlock()
	a.service = nil
}

func (a *Access) call(fn func(context.Context, *auth.Service) Reply) Reply {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.service == nil {
		return Reply{Code: "starting"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return fn(ctx, a.service)
}

func failure(err error) Reply {
	switch {
	case errors.Is(err, auth.ErrPassword):
		return Reply{Code: "invalid"}
	case errors.Is(err, auth.ErrMismatch):
		return Reply{Code: "mismatch"}
	case errors.Is(err, auth.ErrExists):
		return Reply{Code: "exists"}
	case errors.Is(err, auth.ErrDenied):
		return Reply{Code: "denied"}
	case errors.Is(err, auth.ErrWait):
		return Reply{Code: "wait"}
	case errors.Is(err, auth.ErrLocked):
		return Reply{Code: "locked"}
	default:
		return Reply{Code: "unavailable"}
	}
}

// Begin 在页面重载时撤销上一次的凭据，只区分首次设置和解锁。
func (a *Access) Begin() Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		s.Lock()
		exists, err := s.Initialized(ctx)
		if err != nil {
			return failure(err)
		}
		if exists {
			return Reply{Code: "locked"}
		}
		return Reply{Code: "setup"}
	})
}

func session(token string, err error) Reply {
	if err != nil {
		return failure(err)
	}
	return Reply{Code: "ok", Token: token}
}

// Create 首次设置管理员密码，成功时返回一次新会话。
func (a *Access) Create(password, confirmation string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		return session(s.Create(ctx, password, confirmation))
	})
}

// Unlock 通过管理员密码换取新会话，失败时只返回错误码。
func (a *Access) Unlock(password string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply { return session(s.Unlock(ctx, password)) })
}

// Lock 撤销本窗口的会话，可重复调用。
func (a *Access) Lock() Reply {
	return a.call(func(_ context.Context, s *auth.Service) Reply {
		s.Lock()
		return Reply{Code: "locked"}
	})
}

// Archive 只允许有效会话读取当前档案标识。
func (a *Access) Archive(token string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		id, err := s.Archive(ctx, token)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Archive: id}
	})
}
