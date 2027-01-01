// 录音导入与受控播放。Recording import and authorized playback.

package database

import (
	"context"
	"os"

	"github.com/StarTraceDev/HomeMemo/internal/photo"
)

// StageRecording 在持有档案锁时暂存一份录音原件。
func (d *DB) StageRecording(ctx context.Context, path string) (*photo.Staged, error) {
	folder, err := d.writer.Folder()
	if err != nil {
		return nil, err
	}
	return photo.PrepareRecording(ctx, folder.Path, path)
}

// CommitRecording 复用照片的原子发布、去重和短事务。
func (d *DB) CommitRecording(ctx context.Context, owner string, s *photo.Staged) (photo.Record, error) {
	return d.commitMedia(ctx, owner, s)
}

// Recordings 仅列出当前账号最近导入的录音。
func (d *DB) Recordings(ctx context.Context, owner string) ([]photo.Record, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT a.id,a.original_name,b.size FROM visible_asset a JOIN blob b USING(digest)
 WHERE a.owner_id=? AND b.format IN ('wav','mp3','m4a') ORDER BY a.rowid DESC LIMIT 20`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []photo.Record{}
	for rows.Next() {
		var item photo.Record
		if err := rows.Scan(&item.ID, &item.Name, &item.Size); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

// OpenRecording 仅允许主人通过媒体编号打开自己的录音，每次范围请求都校验归属。
func (d *DB) OpenRecording(ctx context.Context, owner, id string) (*os.File, string, error) {
	var digest, format string
	var size int64
	err := d.sql.QueryRowContext(ctx, `SELECT b.digest,b.format,b.size FROM visible_asset a JOIN blob b USING(digest)
 WHERE a.owner_id=? AND a.id=? AND b.format IN ('wav','mp3','m4a')`, owner, id).Scan(&digest, &format, &size)
	if err != nil {
		return nil, "", err
	}
	folder, err := d.writer.Folder()
	if err != nil {
		return nil, "", err
	}
	f, err := photo.OpenOriginal(ctx, folder.Path, digest, size)
	return f, format, err
}
