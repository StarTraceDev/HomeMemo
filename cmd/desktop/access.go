// 登录、锁定与会话入口。Sign-in, locking and session access.

package main

import (
	"context"
	"encoding/base64"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
	"github.com/StarTraceDev/HomeMemo/internal/auth"
	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/photo"
	"github.com/StarTraceDev/HomeMemo/internal/reply"
	"github.com/StarTraceDev/HomeMemo/internal/story"
	"github.com/StarTraceDev/HomeMemo/internal/timeline"
	"github.com/StarTraceDev/HomeMemo/internal/video"
)

// Access 向内嵌页面提供登录和受保护的人物操作。选目录期间保持未连接状态。
type Access struct {
	moving          atomic.Bool
	preferencesOpen atomic.Bool
	settings        func(string, bool) (string, error)
	checked         restoreSelection
	restored        *database.DB
	pickRestore     func() (string, string, error)
	backupMu        sync.Mutex
	pickKey         func() (string, error)
	pickBackup      func() (string, error)
	pickReader      func() (string, error)
	playback        playback
	pickRecording   func() (string, error)
	importMu        sync.Mutex
	pickPhoto       func() (string, error)
	pickVideo       func() (string, error)
	mu              sync.RWMutex
	service         *auth.Service
}

// Reply 仅在成功时携带对应操作的数据，失败只返回语言无关的代码。
type Reply struct {
	Offers        *[]database.Offer      `json:"offers,omitempty"`
	RecoveryCode  string                 `json:"recoveryCode,omitempty"`
	TrashItems    *[]database.TrashItem  `json:"trash,omitempty"`
	Upload        *database.Upload       `json:"upload,omitempty"`
	Losses        *[]audience.Loss       `json:"losses,omitempty"`
	Branch        *[]audience.BranchLink `json:"branch,omitempty"`
	Directory     *audience.Directory    `json:"directory,omitempty"`
	Selection     *audience.Selection    `json:"selection,omitempty"`
	Inspection    *database.Inspection   `json:"inspection,omitempty"`
	PublicKey     string                 `json:"publicKey,omitempty"`
	BackupFolder  string                 `json:"backupFolder,omitempty"`
	ReaderFolder  string                 `json:"readerFolder,omitempty"`
	Library       *story.Library         `json:"library,omitempty"`
	Story         *story.Entry           `json:"story,omitempty"`
	Timeline      *timeline.View         `json:"timeline,omitempty"`
	Search        *timeline.Results      `json:"search,omitempty"`
	Recording     *photo.Record          `json:"recording,omitempty"`
	Recordings    *[]photo.Record        `json:"recordings,omitempty"`
	Video         *video.Record          `json:"video,omitempty"`
	Videos        *[]video.Record        `json:"videos,omitempty"`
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
	// 转码队列随档案打开启动，退出时由 Close 停止并等待。
	db.StartVideoJobs()
}

func (a *Access) detach() {
	// 等待已开始的操作完成，再让桌面入口关闭数据库。
	a.mu.Lock()
	defer a.mu.Unlock()
	a.playback.stop()
	a.service = nil
	if a.restored != nil {
		a.restored.Close()
		a.restored = nil
	}
}

func (a *Access) call(fn func(context.Context, *auth.Service) Reply) Reply {
	// 迁移时拒绝请求，避免旧操作在回滚后重放。
	// Reject requests during migration instead of replaying them after rollback.
	if a.moving.Load() || !a.mu.TryRLock() {
		return Reply{Code: "storageBusy"}
	}
	defer a.mu.RUnlock()
	if a.service == nil {
		return Reply{Code: "starting"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return fn(ctx, a.service)
}

func failure(err error) Reply { return Reply{Code: reply.Code(err)} }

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
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		token, err := s.Unlock(ctx, password)
		if err == nil {
			a.playback.stop()
		}
		return session(token, err)
	})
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
	return a.ConfirmRelationship(token, input, nil)
}

// ConfirmRelationship 重新校验受影响名单，拒绝过期的确认。
func (a *Access) ConfirmRelationship(token string, input person.Relationship, confirmed []audience.Loss) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		link, err := s.ConfirmRelationship(ctx, token, input, confirmed)
		var review *audience.Review
		if errors.As(err, &review) {
			return Reply{Code: "reviewLoss", Losses: &review.Losses}
		}
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Relationship: &link}
	})
}

// ImportPhoto 仅允许原生窗口选择单张照片，拒绝并发弹出多个选择器。
func (a *Access) ImportPhoto(token string) Reply {
	return a.importMedia(token, "photo")
}

// ImportRecording 只允许通过本机录音选择器选取一个文件。
func (a *Access) ImportRecording(token string) Reply { return a.importMedia(token, "audio") }

// ImportVideo 只允许通过本机视频选择器选取一个文件。
func (a *Access) ImportVideo(token string) Reply { return a.importMedia(token, "video") }

func (a *Access) importMedia(token, kind string) Reply {
	if !a.importMu.TryLock() {
		return Reply{Code: "importBusy"}
	}
	defer a.importMu.Unlock()
	a.mu.RLock()
	s, pick := a.service, a.pickPhoto
	switch kind {
	case "audio":
		pick = a.pickRecording
	case "video":
		pick = a.pickVideo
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
	timeout := time.Minute
	if kind == "video" {
		// 大视频复制并校验原件需要更长时间。
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	switch kind {
	case "audio":
		r, err := s.ImportRecording(ctx, token, path)
		if errors.Is(err, photo.ErrInvalid) {
			return Reply{Code: "invalidRecording"}
		}
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Recording: &r}
	case "video":
		r, err := s.ImportVideo(ctx, token, path)
		if errors.Is(err, video.ErrInvalid) {
			return Reply{Code: "invalidVideo"}
		}
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Video: &r}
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

// Stories 返回当前账号的故事和媒体选项。
func (a *Access) Stories(token string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		lib, err := s.Stories(ctx, token)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Library: &lib}
	})
}

// SaveStory 保存新故事或指定版本的修订，冲突时不覆盖现有内容。
func (a *Access) SaveStory(token string, e story.Entry) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		saved, err := s.SaveStory(ctx, token, e)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Story: &saved}
	})
}

// Trash 撤销当前播放票据。Invalidate playback when recycling media.
func (a *Access) Trash(token string, r database.TrashRequest) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		items, err := s.Trash(ctx, token, r)
		if err != nil {
			return failure(err)
		}
		if r.Action != "list" {
			a.playback.stop()
		}
		return Reply{Code: "ok", TrashItems: &items}
	})
}
