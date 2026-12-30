package main

import (
	"context"
	"encoding/base64"
	"errors"
	"sync"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/auth"
	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/photo"
)

// Access 向内嵌页面提供登录和受保护的人物操作。选目录期间保持未连接状态。
type Access struct {
	playback      playback
	pickRecording func() (string, error)
	importMu      sync.Mutex
	pickPhoto     func() (string, error)
	mu            sync.RWMutex
	service       *auth.Service
}

// Reply 仅在成功时携带对应操作的数据，失败只返回语言无关的代码。
type Reply struct {
	Recording     *photo.Record          `json:"recording,omitempty"`
	Recordings    *[]photo.Record        `json:"recordings,omitempty"`
	Stream        string                 `json:"stream,omitempty"`
	Image         string                 `json:"image,omitempty"`
	Photo         *photo.Record          `json:"photo,omitempty"`
	Photos        *[]photo.Record        `json:"photos,omitempty"`
	Relationships *[]person.Relationship `json:"relationships,omitempty"`
	Relationship  *person.Relationship   `json:"relationship,omitempty"`
	Code          string                 `json:"code"`
	Token         string                 `json:"token,omitempty"`
	Archive       string                 `json:"archive,omitempty"`
	People        *[]person.Profile      `json:"people,omitempty"`
	Person        *person.Profile        `json:"person,omitempty"`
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
	a.playback.stop()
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
	case errors.Is(err, photo.ErrCancelled):
		return Reply{Code: "cancelled"}
	case errors.Is(err, photo.ErrInvalid):
		return Reply{Code: "invalidPhoto"}
	case errors.Is(err, photo.ErrLimit):
		return Reply{Code: "largePhoto"}
	case errors.Is(err, photo.ErrDamaged):
		return Reply{Code: "damagedPhoto"}
	case database.StorageFull(err):
		return Reply{Code: "noSpace"}
	case errors.Is(err, person.ErrSelf):
		return Reply{Code: "selfLink"}
	case errors.Is(err, person.ErrReference):
		return Reply{Code: "missingPerson"}
	case errors.Is(err, person.ErrRelationship):
		return Reply{Code: "badRelationship"}
	case errors.Is(err, person.ErrCycle):
		return Reply{Code: "ancestorCycle"}
	case errors.Is(err, person.ErrDuplicate):
		return Reply{Code: "duplicateLink"}
	case errors.Is(err, person.ErrPeriod):
		return Reply{Code: "badPeriod"}
	case errors.Is(err, person.ErrName):
		return Reply{Code: "badName"}
	case errors.Is(err, person.ErrFields):
		return Reply{Code: "badFields"}
	case errors.Is(err, person.ErrDate):
		return Reply{Code: "badDate"}
	case errors.Is(err, person.ErrConflict):
		return Reply{Code: "conflict"}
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
		a.playback.stop()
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
		a.playback.stop()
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

// People 在会话有效时返回人物列表，空档案返回空数组。
func (a *Access) People(token string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		people, err := s.People(ctx, token)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", People: &people}
	})
}

// SavePerson 保存无账号人物，版本冲突时保留原记录。
func (a *Access) SavePerson(token string, input person.Profile) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		saved, err := s.SavePerson(ctx, token, input)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Person: &saved}
	})
}

// Relationships 按当前会话和人物 ID 读取直接关系。
func (a *Access) Relationships(token, focus string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		links, err := s.Relationships(ctx, token, focus)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Relationships: &links}
	})
}

// SaveRelationship 创建关系或按版本修订，失败时只返回错误码。
func (a *Access) SaveRelationship(token string, input person.Relationship) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		link, err := s.SaveRelationship(ctx, token, input)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Relationship: &link}
	})
}

// ImportPhoto 仅允许原生窗口选择单张照片，拒绝并发弹出多个选择器。
func (a *Access) ImportPhoto(token string) Reply {
	return a.importMedia(token, false)
}

// ImportRecording 只允许通过本机录音选择器选取一个文件。
func (a *Access) ImportRecording(token string) Reply { return a.importMedia(token, true) }

func (a *Access) importMedia(token string, audio bool) Reply {
	if !a.importMu.TryLock() {
		return Reply{Code: "importBusy"}
	}
	defer a.importMu.Unlock()
	a.mu.RLock()
	s, pick := a.service, a.pickPhoto
	if audio {
		pick = a.pickRecording
	}
	a.mu.RUnlock()
	if s == nil || pick == nil {
		return Reply{Code: "unavailable"}
	}
	// 选择器不占用连接锁，防止关闭窗口时等待用户操作。
	if _, err := s.Archive(context.Background(), token); err != nil {
		return failure(err)
	}
	path, err := pick()
	if err != nil {
		return failure(err)
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.service != s {
		return Reply{Code: "locked"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if audio {
		r, err := s.ImportRecording(ctx, token, path)
		if errors.Is(err, photo.ErrInvalid) {
			return Reply{Code: "invalidRecording"}
		}
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Recording: &r}
	}
	r, err := s.ImportPhoto(ctx, token, path)
	if err != nil {
		return failure(err)
	}
	return Reply{Code: "ok", Photo: &r}
}

// Photos 返回当前会话可见的近期导入记录。
func (a *Access) Photos(token string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		list, err := s.Photos(ctx, token)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Photos: &list}
	})
}

// PhotoPreview 返回经授权的缩略图或适屏图片，不传递原件和磁盘路径。
func (a *Access) PhotoPreview(token, id string, large bool) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		b, err := s.PhotoPreview(ctx, token, id, large)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Image: base64.StdEncoding.EncodeToString(b)}
	})
}
