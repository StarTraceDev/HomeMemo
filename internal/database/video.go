// 视频原件与预览访问。Video originals and preview access.

package database

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/photo"
	"github.com/StarTraceDev/HomeMemo/internal/video"
	"github.com/google/uuid"
)

// videoFormats 与 migrations/014_video.sql 的 blob.format 约束保持一致。
const videoFormats = `'mp4','mov','m4v','mkv','webm','avi'`

// StageVideo 校验目录锁后在档案内暂存选中的视频原件，只核对容器与大小。
func (d *DB) StageVideo(ctx context.Context, path string) (*photo.Staged, error) {
	folder, err := d.writer.Folder()
	if err != nil {
		return nil, err
	}
	return photo.PrepareVideo(ctx, folder.Path, path)
}

// CommitVideo 先发布原件，再以短事务登记原件索引、媒体和唯一转码任务。
// 同一内容只登记一份原件；重复导入复用已有任务状态，不重复排队。
func (d *DB) CommitVideo(ctx context.Context, owner string, s *photo.Staged) (video.Record, error) {
	var empty video.Record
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
	_, err = tx.ExecContext(ctx, `INSERT INTO blob(digest,size,format,width,height,duration_ms) VALUES(?,?,?,0,0,0) ON CONFLICT(digest) DO NOTHING`, s.Digest, s.Size, s.Format)
	if err != nil {
		return empty, err
	}
	s.ID = uuid.NewString()
	var known bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM asset WHERE owner_id=? AND digest=?)", owner, s.Digest).Scan(&known); err != nil {
		return empty, err
	}
	s.Reused = s.Reused && known
	result, err := tx.ExecContext(ctx, `INSERT INTO asset(id,owner_id,digest,original_name)
 SELECT ?,?,digest,? FROM blob WHERE digest=? AND size=? AND format=?`,
		s.ID, owner, s.Name, s.Digest, s.Size, s.Format)
	if err != nil {
		return empty, err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return empty, photo.ErrDamaged
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO job(id,kind,digest,version,state) VALUES(?,?,?,?,'queued')
 ON CONFLICT(kind,digest,version) DO NOTHING`, uuid.NewString(), jobKindVideo, s.Digest, video.Version); err != nil {
		return empty, err
	}
	record, err := videoRecord(ctx, tx, owner, s.ID)
	if err != nil {
		return empty, err
	}
	if err := finishUpload(ctx, tx, owner, s); err != nil {
		return empty, err
	}
	if err := tx.Commit(); err != nil {
		return empty, err
	}
	record.Reused = s.Reused
	d.NotifyVideoJobs()
	return record, nil
}

// 读取单条视频的元数据、任务状态与已发布派生文件标记。查询在调用方给定的连接或事务上执行。
func videoRecord(ctx context.Context, q reader, owner, id string) (video.Record, error) {
	var r video.Record
	err := q.QueryRowContext(ctx, `SELECT a.id,a.original_name,b.format,b.size,b.width,b.height,b.duration_ms,
 coalesce(j.state,''),coalesce(j.progress,0),coalesce(j.error,''),
 EXISTS(SELECT 1 FROM rendition r WHERE r.digest=a.digest AND r.kind='poster' AND r.version=?),
 EXISTS(SELECT 1 FROM rendition r WHERE r.digest=a.digest AND r.kind='preview' AND r.version=?)
 FROM visible_asset a JOIN blob b USING(digest)
 LEFT JOIN job j ON j.kind=? AND j.digest=a.digest AND j.version=?
 WHERE a.owner_id=? AND a.id=? AND b.format IN (`+videoFormats+`)`,
		video.Version, video.Version, jobKindVideo, video.Version, owner, id).
		Scan(&r.ID, &r.Name, &r.Format, &r.Size, &r.Width, &r.Height, &r.DurationMs, &r.State, &r.Progress, &r.Error, &r.Poster, &r.Preview)
	return r, err
}

// Videos 仅返回当前账号最近导入的 20 条视频及其预览任务状态。
func (d *DB) Videos(ctx context.Context, owner string) ([]video.Record, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT a.id,a.original_name,b.format,b.size,b.width,b.height,b.duration_ms,
 coalesce(j.state,''),coalesce(j.progress,0),coalesce(j.error,''),
 EXISTS(SELECT 1 FROM rendition r WHERE r.digest=a.digest AND r.kind='poster' AND r.version=?),
 EXISTS(SELECT 1 FROM rendition r WHERE r.digest=a.digest AND r.kind='preview' AND r.version=?)
 FROM visible_asset a JOIN blob b USING(digest)
 LEFT JOIN job j ON j.kind=? AND j.digest=a.digest AND j.version=?
 WHERE a.owner_id=? AND b.format IN (`+videoFormats+`) ORDER BY a.rowid DESC LIMIT 20`,
		video.Version, video.Version, jobKindVideo, video.Version, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []video.Record{}
	for rows.Next() {
		var r video.Record
		if err := rows.Scan(&r.ID, &r.Name, &r.Format, &r.Size, &r.Width, &r.Height, &r.DurationMs, &r.State, &r.Progress, &r.Error, &r.Poster, &r.Preview); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// videoDigest 按归属和媒体编号定位视频，不接受调用方给出的文件路径。
func (d *DB) videoDigest(ctx context.Context, owner, id string) (string, error) {
	var digest string
	err := d.sql.QueryRowContext(ctx, `SELECT a.digest FROM visible_asset a JOIN blob b USING(digest)
 WHERE a.owner_id=? AND a.id=? AND b.format IN (`+videoFormats+`)`, owner, id).Scan(&digest)
	return digest, err
}

// renditionName 绑定来源摘要、用途和参数版本；同一媒体只保留一份有效派生文件。
func renditionName(digest, kind string) string {
	ext := "mp4"
	if kind == "poster" {
		ext = "jpg"
	}
	return digest + "-" + kind + "-v" + strconv.Itoa(video.Version) + "." + ext
}

// VideoPoster 返回已发布的海报 JPEG。缺少或损坏时返回 video.ErrPending，损坏会标记任务待重试。
func (d *DB) VideoPoster(ctx context.Context, owner, id string) ([]byte, error) {
	digest, err := d.videoDigest(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	var size int64
	var sum string
	err = d.sql.QueryRowContext(ctx, `SELECT size,sha256 FROM rendition WHERE digest=? AND kind='poster' AND version=?`, digest, video.Version).Scan(&size, &sum)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, video.ErrPending
	}
	if err != nil {
		return nil, err
	}
	folder, err := d.writer.Folder()
	if err != nil {
		return nil, err
	}
	data, err := readRendition(folder.Path, renditionName(digest, "poster"), size, sum, video.PosterLimit)
	if err != nil {
		d.retireRendition(digest, "renditionDamaged")
		return nil, video.ErrPending
	}
	return data, nil
}

// OpenVideoPreview 打开已发布的 MP4 预览并复核大小与摘要，供按 Range 授权的播放器读取。
// 缺少或损坏时返回 video.ErrPending，损坏会标记任务待重试。
func (d *DB) OpenVideoPreview(ctx context.Context, owner, id string) (*os.File, int64, error) {
	digest, err := d.videoDigest(ctx, owner, id)
	if err != nil {
		return nil, 0, err
	}
	var size int64
	var sum string
	err = d.sql.QueryRowContext(ctx, `SELECT size,sha256 FROM rendition WHERE digest=? AND kind='preview' AND version=?`, digest, video.Version).Scan(&size, &sum)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, video.ErrPending
	}
	if err != nil {
		return nil, 0, err
	}
	folder, err := d.writer.Folder()
	if err != nil {
		return nil, 0, err
	}
	f, err := openRendition(folder.Path, renditionName(digest, "preview"), size, sum, video.PreviewLimit)
	if err != nil {
		d.retireRendition(digest, "renditionDamaged")
		return nil, 0, video.ErrPending
	}
	return f, size, nil
}

// readRendition 读取并核对整份派生文件，用于海报这类小文件。
func readRendition(folder, name string, size int64, sum string, limit int64) ([]byte, error) {
	if size < 1 || size > limit || !validDigest(sum) {
		return nil, video.ErrPending
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir, err := root.OpenRoot("renditions")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	f, err := dir.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != size {
		return nil, video.ErrPending
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) != size || fmtDigest(data) != sum {
		return nil, video.ErrPending
	}
	return data, nil
}

// openRendition 校验完整字节后回到开头，交给按 Range 读取的调用方。
func openRendition(folder, name string, size int64, sum string, limit int64) (*os.File, error) {
	if size < 1 || size > limit || !validDigest(sum) {
		return nil, video.ErrPending
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir, err := root.OpenRoot("renditions")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	f, err := dir.Open(name)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
		}
	}()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != size {
		return nil, video.ErrPending
	}
	h := sha256.New()
	if n, err := io.Copy(h, io.LimitReader(f, limit+1)); err != nil || n != size || hex.EncodeToString(h.Sum(nil)) != sum {
		return nil, video.ErrPending
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}
	ok = true
	return f, nil
}

func fmtDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func validDigest(sum string) bool {
	if len(sum) != 64 || strings.ContainsAny(sum, " \t\r\n") {
		return false
	}
	_, err := hex.DecodeString(sum)
	return err == nil && strings.ToLower(sum) == sum
}

// retireRendition 在已发布文件损坏时撤销派生记录并把任务改回失败，让用户可显式重试。
func (d *DB) retireRendition(digest, code string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM rendition WHERE digest=? AND version=?", digest, video.Version); err != nil {
		return
	}
	if _, err := tx.ExecContext(ctx, `UPDATE job SET state='failed', error=?, progress=0, lease_until=NULL, updated_at=? WHERE kind=? AND digest=? AND version=? AND state='done'`,
		code, nowText(), jobKindVideo, digest, video.Version); err != nil {
		return
	}
	tx.Commit()
}

// RetryVideo 把失败或已取消的任务重新排队；已就绪或进行中的任务保持不变。
func (d *DB) RetryVideo(ctx context.Context, owner, id string) (video.Record, error) {
	var empty video.Record
	digest, err := d.videoDigest(ctx, owner, id)
	if err != nil {
		return empty, err
	}
	// 在唤醒工作线程之前读取本次提交的状态。Return the committed retry state before the worker claims it.
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE job SET state='queued', progress=0, error='', lease_until=NULL, updated_at=?
 WHERE kind=? AND digest=? AND version=? AND state IN ('failed','cancelled')`, nowText(), jobKindVideo, digest, video.Version); err != nil {
		return empty, err
	}
	record, err := videoRecord(ctx, tx, owner, id)
	if err != nil {
		return empty, err
	}
	if err = tx.Commit(); err != nil {
		return empty, err
	}
	d.NotifyVideoJobs()
	return record, nil
}

// CancelVideo 取消排队或运行中的任务；正在运行的转码进程会被终止，临时输出随任务清理。
// 已完成、已失败或已取消的任务保持原状态。
func (d *DB) CancelVideo(ctx context.Context, owner, id string) (video.Record, error) {
	var empty video.Record
	digest, err := d.videoDigest(ctx, owner, id)
	if err != nil {
		return empty, err
	}
	var jobID string
	err = d.sql.QueryRowContext(ctx, `UPDATE job SET state='cancelled',lease_until=NULL,updated_at=?
 WHERE kind=? AND digest=? AND version=? AND state IN ('queued','running') RETURNING id`, nowText(), jobKindVideo, digest, video.Version).Scan(&jobID)
	if err == nil {
		d.cancelVideoContext(jobID)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return empty, err
	}
	return videoRecord(ctx, d.sql, owner, id)
}

// videoJobFile 是队列运行所需的最小任务信息。
type videoJob struct {
	id     string
	digest string
}

func nowText() string { return time.Now().UTC().Format(time.RFC3339) }

// 未发布派生文件的临时前缀，启动恢复时按此前缀清理。
var renditionTempPrefixes = []string{".video-", ".poster-"}

func renditionTempName(digest, kind string) string {
	prefix := renditionTempPrefixes[1]
	ext := ".jpg"
	if kind == "preview" {
		prefix, ext = renditionTempPrefixes[0], ".mp4"
	}
	return prefix + digest[:16] + "-" + rand.Text()[:12] + ext
}

// 确保 renditions 目录存在并返回受限句柄。
func openRenditions(folder string) (*os.Root, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	if err := root.Mkdir("renditions", 0700); err != nil && !errors.Is(err, os.ErrExist) {
		root.Close()
		return nil, err
	}
	dir, err := root.OpenRoot("renditions")
	root.Close()
	if err != nil {
		return nil, err
	}
	return dir, nil
}

// renditionPath 返回 renditions 目录内的绝对路径，仅用于交给隔离的转码进程。
func renditionPath(folder, name string) string {
	return filepath.Join(folder, "renditions", name)
}
