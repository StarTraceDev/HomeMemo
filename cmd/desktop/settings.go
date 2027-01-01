// 存储位置选择与迁移授权。Storage selection and relocation authorization.

package main

import (
	"context"
	"errors"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/auth"
	"github.com/StarTraceDev/HomeMemo/internal/database"
)

// Settings 只从原生子窗口接受用户选择，页面无法指定路径或读取本机位置。
func (a *Access) Settings(token string, english bool) Reply {
	if !a.backupMu.TryLock() {
		return Reply{Code: "backupBusy"}
	}
	defer a.backupMu.Unlock()
	if !a.importMu.TryLock() {
		return Reply{Code: "importBusy"}
	}
	defer a.importMu.Unlock()
	a.mu.RLock()
	s, dialog := a.service, a.settings
	a.mu.RUnlock()
	if s == nil || dialog == nil {
		return Reply{Code: "unavailable"}
	}
	path, err := s.StoragePath(context.Background(), token)
	if err != nil {
		return failure(err)
	}
	parent, err := dialog(path, english)
	if err != nil {
		return failure(err)
	}
	if parent == "" {
		if _, err := s.Archive(context.Background(), token); err != nil {
			return failure(err)
		}
		return Reply{Code: "cancelled"}
	}
	// 确认后阻止导入、写入和关闭与复制交错。此时不再等待任何原生对话框。
	a.moving.Store(true)
	defer a.moving.Store(false)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.service != s {
		return Reply{Code: "locked"}
	}
	a.playback.stop()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	next, err := s.Relocate(ctx, token, parent)
	if errors.Is(err, database.ErrOccupied) {
		return Reply{Code: "occupied"}
	}
	if errors.Is(err, database.ErrArchiveTarget) {
		return Reply{Code: "insideArchive"}
	}
	if err != nil {
		return failure(err)
	}
	a.checked = restoreSelection{}
	if a.restored != nil {
		a.restored.Close()
	}
	a.restored = next
	a.service = auth.New(next)
	return Reply{Code: "ok"}
}
