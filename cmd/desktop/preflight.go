// 备份检查与恢复前验证。Backup inspection and restore validation.

package main

import (
	"context"
	"errors"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/backup"
	"github.com/StarTraceDev/HomeMemo/internal/database"
)

// CheckBackup 通过本机对话框选择归档和身份文件，不允许页面提交系统路径。
func (a *Access) CheckBackup(token, phrase string) Reply {
	if !a.backupMu.TryLock() {
		return Reply{Code: "backupBusy"}
	}
	defer a.backupMu.Unlock()
	a.checked = restoreSelection{}
	a.mu.RLock()
	s, pick := a.service, a.pickRestore
	a.mu.RUnlock()
	if s == nil || pick == nil {
		return Reply{Code: "unavailable"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	if err := s.CanInspect(ctx, token); err != nil {
		return failure(err)
	}
	folder, key, err := pick()
	if err != nil {
		return failure(err)
	}
	if folder == "" || key == "" {
		return Reply{Code: "cancelled"}
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.service != s {
		return Reply{Code: "locked"}
	}
	report, err := s.CheckBackup(ctx, token, folder, key, phrase)
	if err != nil {
		return restoreFailure(err)
	}
	if token == "" {
		a.checked = restoreSelection{folder: folder, key: key, hash: report.Hash}
	}
	return Reply{Code: "ok", Inspection: &report}
}

func restoreFailure(err error) Reply {
	switch {
	case errors.Is(err, backup.ErrIdentity):
		return Reply{Code: "restoreKey"}
	case errors.Is(err, database.ErrNewer):
		return Reply{Code: "restoreNewer"}
	case database.StorageFull(err):
		return Reply{Code: "noSpace"}
	case errors.Is(err, backup.ErrIntegrity):
		return Reply{Code: "restoreInvalid"}
	case errors.Is(err, database.ErrInvalid):
		return Reply{Code: "restoreRecords"}
	}
	return failure(err)
}
