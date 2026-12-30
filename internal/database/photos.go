package database

import (
	"context"
	"errors"

	"github.com/StarTraceDev/HomeMemo/internal/photo"
	"github.com/google/uuid"
	"github.com/mattn/go-sqlite3"
)

// StagePhoto 校验目录锁后在档案内暂存选中的照片，不持有 SQL 写事务。
func (d *DB) StagePhoto(ctx context.Context, path string) (*photo.Staged, error) {
	f, err := d.writer.Folder()
	if err != nil {
		return nil, err
	}
	return photo.Prepare(ctx, f.Path, path)
}

// CommitPhoto 先发布再以短事务写入原件索引和独立媒体。提交不明时保留字节供重试核对。
func (d *DB) CommitPhoto(ctx context.Context, owner string, s *photo.Staged) (photo.Record, error) {
	return d.commitMedia(ctx, owner, s)
}

func (d *DB) commitMedia(ctx context.Context, owner string, s *photo.Staged) (photo.Record, error) {
	var empty photo.Record
	if _, err := d.writer.Folder(); err != nil {
		return empty, err
	}
	if err := s.Publish(ctx); err != nil {
		return empty, err
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO blob(digest,size,format,width,height) VALUES(?,?,?,?,?) ON CONFLICT(digest) DO NOTHING`, s.Digest, s.Size, s.Format, s.Width, s.Height)
	if err != nil {
		return empty, err
	}
	s.ID = uuid.NewString()
	// 不向其他账号透露相同原件是否存在。孤立文件首次登记也视为新导入。
	var known bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM asset WHERE owner_id=? AND digest=?)", owner, s.Digest).Scan(&known); err != nil {
		return empty, err
	}
	s.Reused = s.Reused && known
	result, err := tx.ExecContext(ctx, `INSERT INTO asset(id,owner_id,digest,original_name)
 SELECT ?,?,digest,? FROM blob WHERE digest=? AND size=? AND format=? AND width=? AND height=?`,
		s.ID, owner, s.Name, s.Digest, s.Size, s.Format, s.Width, s.Height)
	if err != nil {
		return empty, err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return empty, photo.ErrDamaged
	}
	if err := tx.Commit(); err != nil {
		return empty, err
	}
	return s.Record, nil
}

// Photos 仅返回当前账号最近导入的 20 项，不向界面暴露磁盘路径。
func (d *DB) Photos(ctx context.Context, owner string) ([]photo.Record, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT a.id,a.original_name,b.width,b.height,b.size
 FROM asset a JOIN blob b ON a.digest=b.digest WHERE b.format IN ('jpeg','png') AND a.owner_id=? ORDER BY a.rowid DESC LIMIT 20`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	records := []photo.Record{}
	for rows.Next() {
		var r photo.Record
		if err := rows.Scan(&r.ID, &r.Name, &r.Width, &r.Height, &r.Size); err != nil {
			return nil, err
		}
		records = append(records, r)
	}
	return records, rows.Err()
}

// StorageFull 识别文件系统及 SQLite 报告的空间不足。
func StorageFull(err error) bool {
	var e sqlite3.Error
	return photo.NoSpace(err) || (errors.As(err, &e) && e.Code == sqlite3.ErrFull)
}

// PhotoPreview 根据账号和媒体编号共同查找原件，不接受调用方指定的文件路径。
func (d *DB) PhotoPreview(ctx context.Context, owner, id string, large bool) ([]byte, error) {
	var digest string
	var size int64
	err := d.sql.QueryRowContext(ctx, `SELECT b.digest,b.size FROM asset a JOIN blob b ON b.digest=a.digest WHERE b.format IN ('jpeg','png') AND a.owner_id=? AND a.id=?`, owner, id).Scan(&digest, &size)
	if err != nil {
		return nil, err
	}
	folder, err := d.writer.Folder()
	if err != nil {
		return nil, err
	}
	return photo.Preview(ctx, folder.Path, digest, size, large)
}
