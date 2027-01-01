// 档案原件复制及目标校验。Original file copying and destination checks.

package database

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/StarTraceDev/HomeMemo/internal/photo"
)

// StoragePath 仅向原生桌面设置窗口提供已核验的目录。
func (d *DB) StoragePath() (string, error) {
	f, err := d.writer.Folder()
	return f.Path, err
}

// Relocate 需要调用方独占档案会话。只复制数据库和索引中的原件，不跟随缓存或用户额外文件。
func (d *DB) Relocate(ctx context.Context, parent string) (result *DB, err error) {
	path, err := d.ReadingDestination(parent)
	if err != nil {
		return nil, err
	}
	if err = localVolume(path); err != nil {
		return nil, err
	}
	source, err := d.StoragePath()
	if err != nil {
		return nil, err
	}
	target, err := d.writer.PrepareCopy(path)
	if errors.Is(err, os.ErrExist) {
		return nil, ErrOccupied
	}
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, target.Close()) }()
	return d.switchFolder(ctx, target, func(stage *DB) error {
		folder, err := stage.StoragePath()
		if err != nil {
			return err
		}
		var size uint64
		if err = d.sql.QueryRowContext(ctx, "SELECT coalesce(sum(size),0)+(SELECT coalesce(sum(received),0) FROM upload WHERE asset_id IS NULL) FROM blob").Scan(&size); err != nil {
			return err
		}
		if err = photo.CheckSpace(folder, size); err != nil {
			return err
		}
		originals := filepath.Join(folder, "originals")
		if err = os.Mkdir(originals, 0700); err != nil {
			return err
		}
		if err = copyPages(ctx, d.sql, stage.sql); err != nil {
			return err
		}
		// 预览缓存不复制。保留已取消和失败的任务，重建已发布的预览。
		// Derived files stay behind. Rebuild published previews, respecting cancellations.
		if _, err = stage.sql.ExecContext(ctx, `DELETE FROM rendition;
			UPDATE job SET state='queued', progress=0, lease_until=NULL, error='', updated_at=CURRENT_TIMESTAMP
			WHERE kind='video_preview' AND state IN ('running','done')`); err != nil {
			return err
		}
		rows, err := stage.sql.QueryContext(ctx, "SELECT digest,size FROM blob")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var digest string
			var n int64
			if err = rows.Scan(&digest, &n); err != nil {
				return err
			}
			input, err := photo.OpenOriginal(ctx, source, digest, n)
			if err != nil {
				return err
			}
			if err = errors.Join(writeOriginal(input, filepath.Join(originals, digest), n), input.Close()); err != nil {
				return err
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		return stage.copyPending(ctx, source, originals)
	}, func(next *DB) error {
		var integrity string
		if err := next.sql.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&integrity); err != nil {
			return err
		}
		if integrity != "ok" {
			return ErrInvalid
		}
		return nil
	})
}
