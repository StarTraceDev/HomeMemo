// 备份恢复与目录切换。Backup restoration and folder activation.

package main

import (
	"context"
	"errors"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/auth"
	"github.com/StarTraceDev/HomeMemo/internal/database"
)

// 由 backupMu 保护，不保存密钥内容或口令。
type restoreSelection struct{ folder, key, hash string }

// RestoreBackup 只在首次设置时开放。切换后必须用新的管理员密码登录。
func (a *Access) RestoreBackup(hash, phrase, password, repeat string) Reply {
	if !a.backupMu.TryLock() {
		return Reply{Code: "backupBusy"}
	}
	defer a.backupMu.Unlock()
	a.mu.RLock()
	s := a.service
	a.mu.RUnlock()
	if s == nil {
		return Reply{Code: "unavailable"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	if err := s.CanRestore(ctx); err != nil {
		if errors.Is(err, database.ErrOccupied) {
			return Reply{Code: "restoreOccupied"}
		}
		return restoreFailure(err)
	}
	if hash == "" || a.checked.hash != hash {
		return Reply{Code: "restoreChanged"}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.service != s {
		return Reply{Code: "locked"}
	}
	next, err := s.Restore(ctx, a.checked.folder, a.checked.key, phrase, hash, password, repeat)
	switch {
	case errors.Is(err, database.ErrOccupied):
		return Reply{Code: "restoreOccupied"}
	case errors.Is(err, auth.ErrBackupChanged):
		return Reply{Code: "restoreChanged"}
	case err != nil:
		return restoreFailure(err)
	}
	a.checked = restoreSelection{}
	a.restored = next
	a.service = auth.New(next)
	return Reply{Code: "ok"}
}
