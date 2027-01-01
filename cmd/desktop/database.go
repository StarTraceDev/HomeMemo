//go:build production

// SQLite档案打开与完整性检查。SQLite archive startup and integrity checks.

package main

import (
	"context"
	"errors"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/location"
)

func openDatabase(ctx context.Context, w *location.Writer) (*database.DB, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return database.Open(ctx, w)
}

// 启动错误只呈现可操作的原因，不把本地路径、SQL 或数据库内容写入提示。
func databaseMessage(err error) string {
	switch {
	case errors.Is(err, database.ErrNewer):
		return "档案版本较新，请使用新版家忆空间重试。\nUse a newer version of HomeMemo for this archive."
	case errors.Is(err, database.ErrRemote):
		return "数据库需要本地磁盘。请将档案移至本机或直连硬盘后重试。\nMove the archive to local storage before retrying."
	case errors.Is(err, database.ErrInvalid):
		return "档案数据库缺失、损坏或标识不符。请检查原目录或恢复备份后重试。\nCheck the original folder or restore a backup before retrying."
	default:
		return "数据库打开或升级失败。请检查磁盘空间和读写权限后重试。\nCannot open or upgrade the database. Check free space and permissions."
	}
}
