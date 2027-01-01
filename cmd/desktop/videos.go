// 视频原件与预览访问。Video originals and preview access.

package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"

	"github.com/StarTraceDev/HomeMemo/internal/auth"
)

// Videos 返回当前账号的近期视频及预览任务状态。
func (a *Access) Videos(token string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		list, err := s.Videos(ctx, token)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Videos: &list}
	})
}

// VideoPoster 返回经授权的海报，不传递原件和磁盘路径。
func (a *Access) VideoPoster(token, id string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		data, err := s.VideoPoster(ctx, token, id)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Image: base64.StdEncoding.EncodeToString(data)}
	})
}

// PlayVideo 为当前可见的视频签发本机临时预览路径，切换视频或锁定会使旧路径失效。
func (a *Access) PlayVideo(token, id string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		f, _, err := s.OpenVideoPreview(ctx, token, id)
		if err != nil {
			return failure(err)
		}
		f.Close()
		p := &a.playback
		p.mu.Lock()
		defer p.mu.Unlock()
		if _, err := s.MediaOwner(ctx, token, id); err != nil {
			return failure(err)
		}
		p.current = track{path: "/videos/" + rand.Text() + ".mp4", token: token, id: id, video: true}
		return Reply{Code: "ok", Stream: p.current.path}
	})
}

// RetryVideo 仅管理员可把失败或已取消的转码任务重新排队。
func (a *Access) RetryVideo(token, id string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		record, err := s.RetryVideo(ctx, token, id)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Video: &record}
	})
}

// CancelVideo 仅管理员可取消排队或运行中的转码任务。
func (a *Access) CancelVideo(token, id string) Reply {
	return a.call(func(ctx context.Context, s *auth.Service) Reply {
		record, err := s.CancelVideo(ctx, token, id)
		if err != nil {
			return failure(err)
		}
		return Reply{Code: "ok", Video: &record}
	})
}
