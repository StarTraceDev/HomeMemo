// 视频任务调度、恢复与发布。Video job scheduling, recovery and publication.

package database

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/photo"
	"github.com/StarTraceDev/HomeMemo/internal/video"
	"github.com/google/uuid"
)

const (
	// jobKindVideo 是视频预览任务的唯一类型，同一原件、用途和版本只保留一行。
	jobKindVideo = "video_preview"
	// videoLease 是运行中任务的租约。队列定期续租，进程异常退出后由下一次启动接管。
	videoLease = 5 * time.Minute
)

// videoJobs 是单个档案进程内的转码队列状态。独占目录锁保证同一档案只有一个写进程。
type videoJobs struct {
	mu      sync.Mutex
	cancel  context.CancelFunc
	wake    chan struct{}
	cancels map[string]context.CancelFunc
	wg      sync.WaitGroup
}

// StartVideoJobs 启动后台视频转码队列，默认一次只处理一个任务。重复调用安全。
func (d *DB) StartVideoJobs() {
	d.jobs.mu.Lock()
	defer d.jobs.mu.Unlock()
	if d.jobs.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.jobs.cancel = cancel
	d.jobs.wake = make(chan struct{}, 1)
	d.jobs.cancels = map[string]context.CancelFunc{}
	d.jobs.wg.Add(1)
	go d.runVideoJobs(ctx)
}

// stopVideoJobs 终止当前转码并等待队列退出，之后才允许关闭数据库。
func (d *DB) stopVideoJobs() bool {
	d.jobs.mu.Lock()
	cancel := d.jobs.cancel
	d.jobs.cancel = nil
	d.jobs.wake = nil
	d.jobs.mu.Unlock()
	if cancel != nil {
		cancel()
		d.jobs.wg.Wait()
	}
	return cancel != nil
}

// NotifyVideoJobs 唤醒等待中的队列；队列未启动时静默忽略。
func (d *DB) NotifyVideoJobs() {
	d.jobs.mu.Lock()
	wake := d.jobs.wake
	d.jobs.mu.Unlock()
	if wake == nil {
		return
	}
	select {
	case wake <- struct{}{}:
	default:
	}
}

func (d *DB) cancelVideoContext(id string) {
	d.jobs.mu.Lock()
	cancel := d.jobs.cancels[id]
	d.jobs.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (d *DB) runVideoJobs(ctx context.Context) {
	defer d.jobs.wg.Done()
	for {
		if ctx.Err() != nil {
			return
		}
		if err := d.recoverVideoJobs(ctx); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
	for {
		if ctx.Err() != nil {
			return
		}
		job, ok, err := d.claimVideoJob(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
			continue
		}
		if !ok {
			select {
			case <-ctx.Done():
				return
			case <-d.wakeChannel():
			case <-time.After(2 * time.Second):
			}
			continue
		}
		d.runVideoJob(ctx, job)
	}
}

func (d *DB) wakeChannel() <-chan struct{} {
	d.jobs.mu.Lock()
	defer d.jobs.mu.Unlock()
	return d.jobs.wake
}

// 只清理队列生成的临时文件。Preserve unrelated hidden files during recovery.
var temporaryVideo = regexp.MustCompile(`^\.(video-[a-f0-9]{16}-[A-Za-z0-9]+\.mp4|poster-[a-f0-9]{16}-[A-Za-z0-9]+\.jpg)$`)

// recoverVideoJobs 接管上次进程中断遗留的运行中任务，并清理未发布的临时派生文件。
// 独占目录锁意味着旧的转码进程已不存在，遗留租约一律视为过期。
func (d *DB) recoverVideoJobs(ctx context.Context) error {
	folder, err := d.writer.Folder()
	if err != nil {
		return err
	}
	if _, err := d.sql.ExecContext(ctx, `UPDATE job SET state='queued', progress=0, lease_until=NULL, updated_at=? WHERE kind=? AND state='running'`, nowText(), jobKindVideo); err != nil {
		return err
	}
	root, err := os.OpenRoot(folder.Path)
	if err != nil {
		return err
	}
	defer root.Close()
	if info, err := root.Lstat("renditions"); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil || !info.IsDir() {
		return errors.Join(ErrInvalid, err)
	}
	dir, err := root.OpenRoot("renditions")
	if err != nil {
		return err
	}
	defer dir.Close()
	entries, err := os.ReadDir(filepath.Join(folder.Path, "renditions"))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() && temporaryVideo.MatchString(entry.Name()) {
			if err := dir.Remove(entry.Name()); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

// claimVideoJob 认领最早的排队任务或租约过期的运行中任务，并在同一事务内写入租约和尝试次数。
func (d *DB) claimVideoJob(ctx context.Context) (videoJob, bool, error) {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return videoJob{}, false, err
	}
	defer tx.Rollback()
	now := time.Now().UTC()
	var job videoJob
	err = tx.QueryRowContext(ctx, `SELECT id,digest FROM job WHERE kind=?
 AND (state='queued' OR (state='running' AND (lease_until IS NULL OR lease_until < ?))) ORDER BY rowid LIMIT 1`,
		jobKindVideo, now.Format(time.RFC3339)).Scan(&job.id, &job.digest)
	if errors.Is(err, sql.ErrNoRows) {
		return videoJob{}, false, nil
	}
	if err != nil {
		return videoJob{}, false, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE job SET state='running', attempts=attempts+1, progress=0, error='', lease_until=?, updated_at=?
 WHERE id=? AND (state='queued' OR state='running')`, now.Add(videoLease).Format(time.RFC3339), now.Format(time.RFC3339), job.id)
	if err != nil {
		return videoJob{}, false, err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return videoJob{}, false, err
	}
	return job, true, tx.Commit()
}

type jobOutcome int

const (
	// outcomeDone 表示任务已完成或已由其他路径终结，不再改库。
	outcomeDone jobOutcome = iota
	// outcomeFailed 表示任务失败，记录错误码供界面定位和重试。
	outcomeFailed
	// outcomeCancelled 表示任务已被取消，保留取消状态。
	outcomeCancelled
	// outcomeRelease 表示应用退出等中断，任务交还队列供下次启动接管。
	outcomeRelease
)

func (d *DB) runVideoJob(appCtx context.Context, job videoJob) {
	jobCtx, cancel := context.WithCancel(appCtx)
	d.jobs.mu.Lock()
	if d.jobs.cancels != nil {
		d.jobs.cancels[job.id] = cancel
	}
	d.jobs.mu.Unlock()
	defer func() {
		cancel()
		d.jobs.mu.Lock()
		delete(d.jobs.cancels, job.id)
		d.jobs.mu.Unlock()
	}()
	// 填补领取任务与注册取消函数之间的窗口。Catch cancellation before the handler was registered.
	var running bool
	if err := d.sql.QueryRowContext(jobCtx, "SELECT EXISTS(SELECT 1 FROM job WHERE id=? AND state='running')", job.id).Scan(&running); err != nil {
		d.releaseVideoJob(job.id)
		return
	}
	if !running {
		return
	}
	outcome, code := d.executeVideoJob(appCtx, jobCtx, job)
	switch outcome {
	case outcomeFailed:
		d.failVideoJob(job.id, code)
	case outcomeRelease:
		d.releaseVideoJob(job.id)
	case outcomeCancelled:
		d.cancelVideoRow(job.id)
	}
}

// executeVideoJob 探测原件、生成海报和预览并在核对后发布。任何失败都不改动原件。
func (d *DB) executeVideoJob(appCtx, jobCtx context.Context, job videoJob) (jobOutcome, string) {
	interrupted := func() (jobOutcome, string) {
		if appCtx.Err() != nil {
			return outcomeRelease, ""
		}
		return outcomeCancelled, ""
	}
	folder, err := d.writer.Folder()
	if err != nil {
		return outcomeRelease, ""
	}
	// 发布前复查媒体是否仍被引用；已删除的媒体不再生成派生文件。
	var size int64
	err = d.sql.QueryRowContext(jobCtx, `SELECT b.size FROM blob b WHERE b.digest=? AND b.format IN (`+videoFormats+`) AND EXISTS(SELECT 1 FROM asset a WHERE a.digest=b.digest)`, job.digest).Scan(&size)
	if errors.Is(err, sql.ErrNoRows) {
		return outcomeCancelled, ""
	}
	if err != nil {
		return interrupted()
	}
	// 已发布且完整的结果直接复用，重启后不重复转码或覆盖。
	if done, err := d.adoptVideoRenditions(jobCtx, folder.Path, job.digest); err != nil {
		if jobCtx.Err() != nil {
			return interrupted()
		}
		return outcomeRelease, ""
	} else if done {
		d.completeVideoJob(job.id)
		return outcomeDone, ""
	}
	// 交给转码进程前重新核对原件完整字节，原件损坏只标记失败，不删除原件。
	original, err := photo.OpenOriginal(jobCtx, folder.Path, job.digest, size)
	if err != nil {
		if errors.Is(err, photo.ErrDamaged) {
			return outcomeFailed, "damagedOriginal"
		}
		if jobCtx.Err() != nil {
			return interrupted()
		}
		return outcomeFailed, "unreadableOriginal"
	}
	original.Close()
	originalPath := filepath.Join(folder.Path, "originals", job.digest)
	meta, err := video.Probe(jobCtx, originalPath)
	if err != nil {
		if jobCtx.Err() != nil {
			return interrupted()
		}
		switch {
		case errors.Is(err, video.ErrToolMissing):
			return outcomeFailed, "toolMissing"
		case errors.Is(err, video.ErrTooLong):
			return outcomeFailed, "videoTooLong"
		case errors.Is(err, video.ErrInvalid):
			return outcomeFailed, "videoUnreadable"
		default:
			return outcomeFailed, "videoUnreadable"
		}
	}
	// 探测成功即补齐尺寸和时长，供列表展示；任务失败时仍保留这些元数据。
	if _, err := d.sql.ExecContext(jobCtx, `UPDATE blob SET width=?,height=?,duration_ms=? WHERE digest=? AND format IN (`+videoFormats+`)`,
		meta.Width, meta.Height, meta.DurationMs, job.digest); err != nil {
		return interrupted()
	}
	dir, err := openRenditions(folder.Path)
	if err != nil {
		if jobCtx.Err() != nil {
			return interrupted()
		}
		return outcomeFailed, "outputFailed"
	}
	defer dir.Close()
	previewTemp, posterTemp := renditionTempName(job.digest, "preview"), renditionTempName(job.digest, "poster")
	var last time.Time
	progress := func(percent int) {
		now := time.Now()
		if percent < 100 && now.Sub(last) < 500*time.Millisecond {
			return
		}
		last = now
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		d.sql.ExecContext(ctx, `UPDATE job SET progress=?, lease_until=?, updated_at=? WHERE id=? AND state='running'`,
			percent, now.UTC().Add(videoLease).Format(time.RFC3339), nowText(), job.id)
	}
	out, err := video.Render(jobCtx, originalPath, renditionPath(folder.Path, previewTemp), renditionPath(folder.Path, posterTemp), meta.DurationMs, progress)
	if err != nil {
		if jobCtx.Err() != nil {
			return interrupted()
		}
		switch {
		case errors.Is(err, video.ErrToolMissing):
			return outcomeFailed, "toolMissing"
		case errors.Is(err, video.ErrOutputLimit):
			return outcomeFailed, "previewTooLarge"
		default:
			return outcomeFailed, "decodeFailed"
		}
	}
	// 取消与发布在同一把写锁下裁决：先确认任务仍是运行中，再改名发布并登记派生记录。
	// 发布事务不跟随任务上下文取消，避免改名与登记只完成一半；取消请求经同一连接串行生效。
	publishCtx, cancelPublish := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelPublish()
	tx, err := d.sql.BeginTx(publishCtx, nil)
	if err != nil {
		dir.Remove(previewTemp)
		dir.Remove(posterTemp)
		return interrupted()
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(publishCtx, `UPDATE job SET state='done', progress=100, error='', lease_until=NULL, updated_at=? WHERE id=? AND state='running'`, nowText(), job.id)
	if err != nil {
		dir.Remove(previewTemp)
		dir.Remove(posterTemp)
		return interrupted()
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		// 任务已被取消：不发布本次输出，清理临时文件。
		dir.Remove(previewTemp)
		dir.Remove(posterTemp)
		return outcomeCancelled, ""
	}
	previewName, posterName := renditionName(job.digest, "preview"), renditionName(job.digest, "poster")
	if err := dir.Rename(previewTemp, previewName); err != nil {
		dir.Remove(previewTemp)
		dir.Remove(posterTemp)
		return outcomeFailed, "outputFailed"
	}
	if err := dir.Rename(posterTemp, posterName); err != nil {
		dir.Remove(posterTemp)
		return outcomeFailed, "outputFailed"
	}
	for _, r := range []struct {
		kind, sum     string
		size          int64
		width, height int
		duration      int64
	}{
		{"preview", out.PreviewSHA, out.PreviewSize, out.Width, out.Height, out.DurationMs},
		{"poster", out.PosterSHA, out.PosterSize, out.PosterWidth, out.PosterHeight, 0},
	} {
		if _, err := tx.ExecContext(publishCtx, `INSERT INTO rendition(digest,kind,version,size,sha256,width,height,duration_ms)
 VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(digest,kind,version) DO UPDATE SET size=excluded.size,sha256=excluded.sha256,width=excluded.width,height=excluded.height,duration_ms=excluded.duration_ms,created_at=CURRENT_TIMESTAMP`,
			job.digest, r.kind, video.Version, r.size, r.sum, r.width, r.height, r.duration); err != nil {
			return outcomeFailed, "outputFailed"
		}
	}
	if err := tx.Commit(); err != nil {
		return outcomeFailed, "outputFailed"
	}
	return outcomeDone, ""
}

// adoptVideoRenditions 复用已发布且完整的结果。记录缺失或文件损坏时撤销旧记录和文件，等待重新生成。
func (d *DB) adoptVideoRenditions(ctx context.Context, folder, digest string) (bool, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT kind,size,sha256 FROM rendition WHERE digest=? AND version=?`, digest, video.Version)
	if err != nil {
		return false, err
	}
	type published struct {
		size int64
		sum  string
	}
	found := map[string]published{}
	for rows.Next() {
		var kind, sum string
		var size int64
		if err := rows.Scan(&kind, &size, &sum); err != nil {
			rows.Close()
			return false, err
		}
		found[kind] = published{size, sum}
	}
	if err := rows.Close(); err != nil {
		return false, err
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	if len(found) == 0 {
		// 没有登记记录的同名文件来自中断的发布，直接清理后重新生成。
		d.removeRenditionFiles(folder, digest)
		return false, nil
	}
	if len(found) == 2 {
		valid := true
		for _, kind := range []string{"poster", "preview"} {
			limit := int64(video.PosterLimit)
			if kind == "preview" {
				limit = video.PreviewLimit
			}
			if _, err := openRendition(folder, renditionName(digest, kind), found[kind].size, found[kind].sum, limit); err != nil {
				valid = false
				break
			}
		}
		if valid {
			return true, nil
		}
	}
	// 记录不完整或文件损坏：撤销旧记录并清理文件，稍后重新生成。
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM rendition WHERE digest=? AND version=?", digest, video.Version); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	d.removeRenditionFiles(folder, digest)
	return false, nil
}

func (d *DB) removeRenditionFiles(folder, digest string) {
	dir, err := openRenditions(folder)
	if err != nil {
		return
	}
	defer dir.Close()
	dir.Remove(renditionName(digest, "preview"))
	dir.Remove(renditionName(digest, "poster"))
}

func (d *DB) completeVideoJob(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	d.sql.ExecContext(ctx, `UPDATE job SET state='done', progress=100, error='', lease_until=NULL, updated_at=? WHERE id=? AND state='running'`, nowText(), id)
}

func (d *DB) failVideoJob(id, code string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	d.sql.ExecContext(ctx, `UPDATE job SET state='failed', error=?, lease_until=NULL, updated_at=? WHERE id=? AND state='running'`, code, nowText(), id)
}

// releaseVideoJob 在应用退出或临时故障时把任务交还队列，下次启动接管。
func (d *DB) releaseVideoJob(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	d.sql.ExecContext(ctx, `UPDATE job SET state='queued', progress=0, lease_until=NULL, updated_at=? WHERE id=? AND state='running'`, nowText(), id)
}

func (d *DB) cancelVideoRow(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	d.sql.ExecContext(ctx, `UPDATE job SET state='cancelled', lease_until=NULL, updated_at=? WHERE id=? AND state='running'`, nowText(), id)
}

// ensureVideoJobs 为已存在但没有任务记录的视频补齐排队任务，用于恢复旧备份后重建预览。
func ensureVideoJobs(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT b.digest FROM blob b WHERE b.format IN (`+videoFormats+`)
 AND EXISTS(SELECT 1 FROM asset a WHERE a.digest=b.digest)
 AND NOT EXISTS(SELECT 1 FROM job j WHERE j.kind=? AND j.digest=b.digest AND j.version=?)`, jobKindVideo, video.Version)
	if err != nil {
		return err
	}
	var digests []string
	for rows.Next() {
		var digest string
		if err := rows.Scan(&digest); err != nil {
			rows.Close()
			return err
		}
		digests = append(digests, digest)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(digests) == 0 {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, digest := range digests {
		if _, err := tx.ExecContext(ctx, `INSERT INTO job(id,kind,digest,version,state) VALUES(?,?,?,?,'queued') ON CONFLICT(kind,digest,version) DO NOTHING`,
			uuid.NewString(), jobKindVideo, digest, video.Version); err != nil {
			return err
		}
	}
	return tx.Commit()
}
