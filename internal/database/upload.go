// 本地上传断点与幂等发布。Owner-scoped checkpoints and idempotent media publication.
package database

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/StarTraceDev/HomeMemo/internal/photo"
	"github.com/StarTraceDev/HomeMemo/internal/video"
	"github.com/google/uuid"
)

const ChunkSize = 8 << 20

var (
	ErrUploadConflict = errors.New("upload offset mismatch")
	ErrUploadMissing  = errors.New("upload not found")
	ErrUploadLimit    = errors.New("pending upload quota exceeded")
)

type UploadInfo struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Digest string `json:"sha256"`
}
type Upload struct {
	ID     string     `json:"id"`
	Offset int64      `json:"offset"`
	Asset  string     `json:"asset,omitempty"`
	Info   UploadInfo `json:"-"`
}

// BeginUpload 仅复用本人同名同内容的上传。Resume only the owner's matching file.
func (d *DB) BeginUpload(ctx context.Context, owner string, in UploadInfo) (Upload, error) {
	if _, err := photo.UploadKind(in.Name, in.Size); err != nil {
		return Upload{}, err
	}
	if !validDigest(in.Digest) {
		return Upload{}, photo.ErrInvalid
	}
	var id string
	err := d.sql.QueryRowContext(ctx, "SELECT id FROM upload WHERE owner_id=? AND digest=? AND size=? AND name=?", owner, in.Digest, in.Size, in.Name).Scan(&id)
	if err == nil {
		return d.UploadStatus(ctx, owner, id)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Upload{}, err
	}
	folder, err := d.StoragePath()
	if err != nil {
		return Upload{}, err
	}
	var count int
	var reserved int64
	if err := d.sql.QueryRowContext(ctx, "SELECT count(*),coalesce(sum(size-received),0) FROM upload WHERE asset_id IS NULL").Scan(&count, &reserved); err != nil {
		return Upload{}, err
	}
	if count >= 16 || reserved+in.Size > 2*video.MaxBytes {
		return Upload{}, ErrUploadLimit
	}
	if err := photo.CheckSpace(folder, uint64(reserved+in.Size)); err != nil {
		return Upload{}, err
	}
	id = uuid.NewString()
	_, err = d.sql.ExecContext(ctx, "INSERT INTO upload(id,owner_id,name,size,digest) VALUES(?,?,?,?,?)", id, owner, in.Name, in.Size, in.Digest)
	return Upload{ID: id, Info: in}, err
}

// UploadStatus 不区分编号不存在和归属不符。Hide uploads owned by a different account.
func (d *DB) UploadStatus(ctx context.Context, owner, id string) (Upload, error) {
	u := Upload{ID: id}
	err := d.sql.QueryRowContext(ctx, "SELECT name,size,digest,received,coalesce(asset_id,'') FROM upload WHERE owner_id=? AND id=?", owner, id).Scan(&u.Info.Name, &u.Info.Size, &u.Info.Digest, &u.Offset, &u.Asset)
	if errors.Is(err, sql.ErrNoRows) {
		return Upload{}, ErrUploadMissing
	}
	return u, err
}

func (d *DB) uploadStage(u Upload) (*photo.Staged, error) {
	folder, err := d.StoragePath()
	if err != nil {
		return nil, err
	}
	return photo.UploadStage(folder, u.ID, u.Info.Name, u.Info.Digest, u.Info.Size)
}

// AppendUpload 先同步文件再提交进度。Acknowledge bytes only after both file sync and SQL commit.
func (d *DB) AppendUpload(ctx context.Context, owner, id string, offset int64, data []byte) (Upload, error) {
	u, err := d.UploadStatus(ctx, owner, id)
	if err != nil {
		return Upload{}, err
	}
	if u.Asset != "" || u.Offset != offset {
		return u, ErrUploadConflict
	}
	if len(data) == 0 || len(data) > ChunkSize || int64(len(data)) > u.Info.Size-u.Offset {
		return u, photo.ErrInvalid
	}
	stage, err := d.uploadStage(u)
	if err != nil {
		return u, err
	}
	defer stage.Pause()
	if err := stage.AppendChunk(offset, data); err != nil {
		return u, err
	}
	res, err := d.sql.ExecContext(ctx, "UPDATE upload SET received=received+? WHERE owner_id=? AND id=? AND received=? AND asset_id IS NULL", len(data), owner, id, offset)
	if err != nil {
		return u, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return u, ErrUploadConflict
	}
	u.Offset += int64(len(data))
	return u, nil
}

// CompleteUpload 重复完成返回同一编号。Never insert a second asset on a retried completion.
func (d *DB) CompleteUpload(ctx context.Context, owner, id string) (Upload, error) {
	u, err := d.UploadStatus(ctx, owner, id)
	if err != nil || u.Asset != "" {
		return u, err
	}
	if u.Offset != u.Info.Size {
		return u, ErrUploadConflict
	}
	stage, err := d.uploadStage(u)
	if err != nil {
		return u, err
	}
	discard := false
	defer func() {
		if discard {
			stage.Close()
		} else {
			stage.Pause()
		}
	}()
	kind, err := stage.InspectUpload(ctx)
	if err != nil {
		if errors.Is(err, photo.ErrDamaged) || errors.Is(err, photo.ErrInvalid) || errors.Is(err, video.ErrInvalid) {
			_, delErr := d.sql.ExecContext(ctx, "DELETE FROM upload WHERE id=? AND owner_id=? AND asset_id IS NULL", id, owner)
			discard = delErr == nil
		}
		return u, err
	}
	if kind == "video" {
		_, err = d.CommitVideo(ctx, owner, stage)
	} else {
		_, err = d.commitMedia(ctx, owner, stage)
	}
	if err == nil {
		u.Asset = stage.ID
		discard = true
	}
	return u, err
}

// 同一事务登记媒体与完成标志。Commit the receipt and asset in the same transaction.
func finishUpload(ctx context.Context, tx *sql.Tx, owner string, s *photo.Staged) error {
	if s.UploadID == "" {
		return nil
	}
	res, err := tx.ExecContext(ctx, "UPDATE upload SET asset_id=? WHERE id=? AND owner_id=? AND received=size AND asset_id IS NULL", s.ID, s.UploadID, owner)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return ErrUploadConflict
	}
	return nil
}

// 迁移仅保留已确认字节。Carry resumable prefixes across desktop relocation.
func (d *DB) copyPending(ctx context.Context, source, originals string) error {
	rows, err := d.sql.QueryContext(ctx, "SELECT id,received FROM upload WHERE asset_id IS NULL AND received>0")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int64
		if err := rows.Scan(&id, &n); err != nil {
			return err
		}
		if uuid.Validate(id) != nil {
			return ErrInvalid
		}
		name := ".upload-" + id
		path := filepath.Join(source, "originals", name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() < n {
			return ErrInvalid
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		if err := errors.Join(writeOriginal(io.LimitReader(f, n), filepath.Join(originals, name), n), f.Close()); err != nil {
			return err
		}
	}
	return rows.Err()
}
