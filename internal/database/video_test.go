// 视频原件与预览访问测试。Video originals and preview access tests.

package database

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/video"
	"github.com/StarTraceDev/HomeMemo/migrations"
)

// 测试需要本机 FFmpeg 与 FFprobe 生成合成视频；缺失时记为未验证并跳过。
func videoTools(t *testing.T) {
	t.Helper()
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("%s not available; video pipeline remains unverified here", name)
		}
	}
}

func videoAccount(t *testing.T, db *DB) string {
	t.Helper()
	archive := scalar(t, db.sql, "SELECT id FROM archive")
	owner := "c" + strings.Repeat("a", 31)
	if _, err := db.sql.Exec("INSERT INTO account(id,archive_id,role,profile,salt,verifier) VALUES(?,?,'admin','argon2id-v19-m65536-t3-p1',randomblob(16),randomblob(32))", owner, archive); err != nil {
		t.Fatal(err)
	}
	return owner
}

// 生成只含测试图案的合成视频，避免任何真实家庭资料。
func syntheticVideo(t *testing.T, dir, name string, width, height, seconds int) string {
	t.Helper()
	path := filepath.Join(dir, name)
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", fmt.Sprintf("testsrc=duration=%d:size=%dx%d:rate=10", seconds, width, height),
		"-f", "lavfi", "-i", fmt.Sprintf("sine=frequency=440:duration=%d", seconds),
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", path}
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("generate video: %v %s", err, out)
	}
	return path
}

func importVideo(t *testing.T, db *DB, owner, path string) (string, string) {
	t.Helper()
	staged, err := db.StageVideo(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer staged.Close()
	record, err := db.CommitVideo(t.Context(), owner, staged)
	if err != nil {
		t.Fatal(err)
	}
	return record.ID, staged.Digest
}

func waitVideoState(t *testing.T, db *DB, owner, id, want string) videoView {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for {
		record, err := videoState(t.Context(), db.sql, owner, id)
		if err != nil {
			t.Fatal(err)
		}
		if record.State == want {
			return record
		}
		if time.Now().After(deadline) || (want == "done" && record.State == "failed") {
			t.Fatalf("video %s stuck in %s (%s), want %s", id, record.State, record.Error, want)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

type videoView struct {
	State    string
	Error    string
	Width    int
	Height   int
	Duration int64
	Poster   bool
	Preview  bool
	Progress int
}

func videoState(ctx context.Context, q reader, owner, id string) (videoView, error) {
	var r videoView
	var progress int
	err := q.QueryRowContext(ctx, `SELECT coalesce(j.state,''),coalesce(j.error,''),b.width,b.height,b.duration_ms,
 EXISTS(SELECT 1 FROM rendition r WHERE r.digest=a.digest AND r.kind='poster' AND r.version=1),
 EXISTS(SELECT 1 FROM rendition r WHERE r.digest=a.digest AND r.kind='preview' AND r.version=1), coalesce(j.progress,0)
 FROM asset a JOIN blob b USING(digest) LEFT JOIN job j ON j.kind='video_preview' AND j.digest=a.digest AND j.version=1
 WHERE a.owner_id=? AND a.id=?`, owner, id).Scan(&r.State, &r.Error, &r.Width, &r.Height, &r.Duration, &r.Poster, &r.Preview, &progress)
	r.Progress = progress
	return r, err
}

func fileDigest(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestVideoQueuePublishesPreviewAndKeepsOriginal(t *testing.T) {
	videoTools(t)
	ctx := t.Context()
	settings, path := fixture(t)
	db, err := Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	owner := videoAccount(t, db)
	db.StartVideoJobs()
	dir := t.TempDir()
	source := syntheticVideo(t, dir, "家庭录像.mp4", 640, 360, 2)
	before := fileDigest(t, source)
	id, digest := importVideo(t, db, owner, source)
	done := waitVideoState(t, db, owner, id, "done")
	if !done.Poster || !done.Preview || done.Width != 640 || done.Height != 360 || done.Duration < 1800 || done.Duration > 2200 {
		t.Fatalf("unexpected result: %+v", done)
	}
	// 原件按内容摘要保存，哈希保持不变；列表和播放只使用派生文件。
	original := filepath.Join(filepath.Dir(filepath.Dir(path)), "originals", digest)
	if fileDigest(t, original) != before {
		t.Fatal("original changed")
	}
	poster, err := db.VideoPoster(ctx, owner, id)
	if err != nil || len(poster) < 4 || !bytes.HasPrefix(poster, []byte{0xff, 0xd8}) {
		t.Fatalf("poster: %v", err)
	}
	preview, size, err := db.OpenVideoPreview(ctx, owner, id)
	if err != nil {
		t.Fatal(err)
	}
	head := make([]byte, 12)
	if _, err := preview.ReadAt(head, 0); err != nil || string(head[4:8]) != "ftyp" || size < 1000 {
		t.Fatalf("preview: %v %d", err, size)
	}
	preview.Close()
	// 同一内容重复导入只增加媒体记录，不重复排队，也不重复生成派生文件。
	againID, _ := importVideo(t, db, owner, source)
	again := waitVideoState(t, db, owner, againID, "done")
	if !again.Preview || againID == id {
		t.Fatal("duplicate import did not reuse result")
	}
	if scalar(t, db.sql, "SELECT count(*) FROM job") != "1" || scalar(t, db.sql, "SELECT count(*) FROM rendition") != "2" {
		t.Fatal("duplicate job or rendition")
	}
	list, err := db.Videos(ctx, owner)
	if err != nil || len(list) != 2 || list[0].ID != againID || !list[0].Preview || list[1].ID != id || !list[1].Poster {
		t.Fatalf("videos: %+v %v", list, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	// 重新打开后状态仍为完成，不需要再次转码。
	db, err = Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if v, err := videoState(ctx, db.sql, owner, id); err != nil || v.State != "done" {
		t.Fatal("state lost after reopen", v, err)
	}
}

func TestVideoFailureRetryAndCancel(t *testing.T) {
	videoTools(t)
	ctx := t.Context()
	settings, _ := fixture(t)
	db, err := Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	owner := videoAccount(t, db)
	dir := t.TempDir()
	// 头部像 MP4 但内容损坏：导入保留原件，任务失败并给出可定位的错误码。
	broken := filepath.Join(dir, "坏视频.mp4")
	if err := os.WriteFile(broken, append([]byte{0, 0, 0, 24}, []byte("ftypisom")...), 0600); err != nil {
		t.Fatal(err)
	}
	brokenID, digest := importVideo(t, db, owner, broken)
	if v, err := videoState(ctx, db.sql, owner, brokenID); err != nil || v.State != "queued" {
		t.Fatal("job not queued", v, err)
	}
	// 未启动队列时可以取消，取消后再重试才重新排队。
	if v, err := db.CancelVideo(ctx, owner, brokenID); err != nil || v.State != "cancelled" {
		t.Fatal("cancel queued", v, err)
	}
	if v, err := db.RetryVideo(ctx, owner, brokenID); err != nil || v.State != "queued" {
		t.Fatal("retry cancelled", v, err)
	}
	db.StartVideoJobs()
	failed := waitVideoState(t, db, owner, brokenID, "failed")
	if failed.Error != "videoUnreadable" || failed.Poster || failed.Preview {
		t.Fatalf("corrupt video: %+v", failed)
	}
	if _, err := db.VideoPoster(ctx, owner, brokenID); !errors.Is(err, video.ErrPending) {
		t.Fatalf("poster for failed video: %v", err)
	}
	if _, _, err := db.OpenVideoPreview(ctx, owner, brokenID); !errors.Is(err, video.ErrPending) {
		t.Fatalf("preview for failed video: %v", err)
	}
	// 原件保留；重试复用同一任务行，尝试次数累加。
	if v, err := db.RetryVideo(ctx, owner, brokenID); err != nil || v.State != "queued" {
		t.Fatal("retry failed", v, err)
	}
	waitVideoState(t, db, owner, brokenID, "failed")
	var attempts, assets int
	if err := db.sql.QueryRow("SELECT attempts FROM job WHERE digest=?", digest).Scan(&attempts); err != nil || attempts != 2 {
		t.Fatal("attempts not counted", attempts, err)
	}
	if err := db.sql.QueryRow("SELECT count(*) FROM asset WHERE digest=?", digest).Scan(&assets); err != nil || assets != 1 {
		t.Fatal("original record lost after failure", assets, err)
	}
}

func TestVideoJobRecoveryAndAdoption(t *testing.T) {
	videoTools(t)
	ctx := t.Context()
	settings, path := fixture(t)
	db, err := Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	owner := videoAccount(t, db)
	db.StartVideoJobs()
	source := syntheticVideo(t, t.TempDir(), "clip.mp4", 320, 240, 2)
	id, digest := importVideo(t, db, owner, source)
	waitVideoState(t, db, owner, id, "done")
	folder := filepath.Dir(filepath.Dir(path))
	previewFile := filepath.Join(folder, "renditions", renditionName(digest, "preview"))
	posterFile := filepath.Join(folder, "renditions", renditionName(digest, "poster"))
	published := fileDigest(t, previewFile)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	// 模拟进程在转码中途被终止：任务停在 running，残留未发布的临时文件。
	keep := filepath.Join(folder, "renditions", ".keep")
	if err := os.WriteFile(keep, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	tempFile := filepath.Join(folder, "renditions", ".video-"+digest[:16]+"-interrupted.mp4")
	if err := os.WriteFile(tempFile, []byte("partial"), 0600); err != nil {
		t.Fatal(err)
	}
	db, err = Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.sql.Exec("UPDATE job SET state='running', progress=40, lease_until=? WHERE digest=?", time.Now().Add(-time.Minute).UTC().Format(time.RFC3339), digest); err != nil {
		t.Fatal(err)
	}
	// 重启接管：清理临时文件，复用已发布的完整结果，不重新转码。
	db.StartVideoJobs()
	if v := waitVideoState(t, db, owner, id, "done"); !v.Preview || v.Progress != 100 {
		t.Fatalf("adopted job: %+v", v)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tempFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("temporary file not cleaned")
	}
	if fileDigest(t, previewFile) != published {
		t.Fatal("published preview rewritten")
	}
	// 已发布文件损坏时撤销记录并重新生成。
	if err := os.WriteFile(previewFile, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.OpenVideoPreview(ctx, owner, id); !errors.Is(err, video.ErrPending) {
		t.Fatal("damaged preview served", err)
	}
	if v, err := db.RetryVideo(ctx, owner, id); err != nil || v.State != "queued" {
		t.Fatal("retry damaged", v, err)
	}
	if v := waitVideoState(t, db, owner, id, "done"); !v.Preview || !v.Poster {
		t.Fatalf("regenerated: %+v", v)
	}
	if fileDigest(t, previewFile) != published {
		t.Fatal("regenerated preview differs from deterministic output")
	}
	if info, err := os.Stat(posterFile); err != nil || info.Size() < 100 {
		t.Fatal("poster not regenerated", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	// 恢复旧备份后任务表为空，打开时按视频原件补齐排队任务。
	db, err = Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.sql.Exec("DELETE FROM job"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if v, err := videoState(ctx, db.sql, owner, id); err != nil || v.State != "queued" {
		t.Fatalf("rebuilt job: %+v %v", v, err)
	}
}

func TestVideoMissingTool(t *testing.T) {
	ctx := t.Context()
	settings, _ := fixture(t)
	db, err := Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	owner := videoAccount(t, db)
	t.Setenv("HOMEMEMO_FFPROBE", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("HOMEMEMO_FFMPEG", filepath.Join(t.TempDir(), "missing"))
	dir := t.TempDir()
	source := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(source, append([]byte{0, 0, 0, 24}, []byte("ftypisom")...), 0600); err != nil {
		t.Fatal(err)
	}
	id, digest := importVideo(t, db, owner, source)
	db.StartVideoJobs()
	failed := waitVideoState(t, db, owner, id, "failed")
	if failed.Error != "toolMissing" {
		t.Fatalf("expected toolMissing, got %+v", failed)
	}
	var assets int
	if err := db.sql.QueryRow("SELECT count(*) FROM asset WHERE digest=?", digest).Scan(&assets); err != nil || assets != 1 {
		t.Fatal("original not retained", assets, err)
	}
}

func TestVideoUpgradeFromV13(t *testing.T) {
	ctx := t.Context()
	settings, path := fixture(t)
	db, err := open(ctx, writer(t, settings), migrations.SQL()[:13])
	if err != nil {
		t.Fatal(err)
	}
	archive := scalar(t, db.sql, "SELECT id FROM archive")
	owner := strings.Repeat("d", 32)
	digest := strings.Repeat("e", 64)
	person := "11111111-1111-1111-1111-111111111111"
	assetID := "44444444-4444-4444-4444-444444444444"
	residence := "66666666-6666-6666-6666-666666666666"
	for _, query := range []string{
		`INSERT INTO account(id,archive_id,role,profile,salt,verifier) VALUES('` + owner + `','` + archive + `','admin','argon2id-v19-m65536-t3-p1',randomblob(16),randomblob(32))`,
		`INSERT INTO person(id,archive_id,name,aliases,bio,notes) VALUES('` + person + `','` + archive + `','奶奶','[]','','')`,
		`INSERT INTO blob VALUES('` + digest + `',10,'jpeg',2,2)`,
		`INSERT INTO asset(id,owner_id,digest,original_name) VALUES('` + assetID + `','` + owner + `','` + digest + `','照片.jpg')`,
		`INSERT INTO portrait(person_id,stage,asset_id) VALUES('` + person + `','adult','` + assetID + `')`,
		`INSERT INTO residence(id,person_id,name,period,address,photo) VALUES('` + residence + `','` + person + `','老宅','','','` + assetID + `')`,
	} {
		if _, err := db.sql.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if scalar(t, db.sql, "PRAGMA user_version") != strconv.Itoa(len(migrations.SQL())) {
		t.Fatal("not upgraded")
	}
	if scalar(t, db.sql, "SELECT count(*) FROM blob") != "1" || scalar(t, db.sql, "SELECT duration_ms FROM blob") != "0" {
		t.Fatal("blob rows not preserved")
	}
	if scalar(t, db.sql, "SELECT count(*) FROM asset") != "1" || scalar(t, db.sql, "SELECT count(*) FROM portrait") != "1" {
		t.Fatal("references lost")
	}
	if files, err := filepath.Glob(filepath.Join(filepath.Dir(path), "before-v13-*.sqlite")); err != nil || len(files) != 1 {
		t.Fatal("missing v13 snapshot")
	}
	// 重建后的触发器仍拒绝把非照片当作曾居地照片，并允许视频入库。
	if _, err := db.sql.Exec("INSERT INTO residence(id,person_id,name,period,address,photo) VALUES(?,?,?,?,?,?)", "77777777-7777-7777-7777-777777777777", person, "新房", "", "", "missing"); err == nil {
		t.Fatal("residence photo trigger lost")
	}
	if _, err := db.sql.Exec("INSERT INTO blob(digest,size,format,width,height) VALUES(?,100,'mp4',0,0)", strings.Repeat("f", 64)); err != nil {
		t.Fatal("video format rejected", err)
	}
	if _, err := db.sql.Exec("INSERT INTO blob(digest,size,format,width,height) VALUES(?,100,'jpeg',0,0)", strings.Repeat("1", 64)); err == nil {
		t.Fatal("photo dimensions no longer validated")
	}
}

func TestVideoSharedAccess(t *testing.T) {
	videoTools(t)
	ctx := t.Context()
	settings, _ := fixture(t)
	db, err := Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	owner := videoAccount(t, db)
	archive := scalar(t, db.sql, "SELECT id FROM archive")
	me, err := db.SavePerson(ctx, archive, person.Profile{Name: "本人"})
	if err != nil {
		t.Fatal(err)
	}
	viewer, err := db.SavePerson(ctx, archive, person.Profile{Name: "成员"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.BindOwner(ctx, owner, me.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.VerifyMember(ctx, owner, viewer.ID, "viewer", make([]byte, 16), make([]byte, 32)); err != nil {
		t.Fatal(err)
	}
	db.StartVideoJobs()
	source := syntheticVideo(t, t.TempDir(), "shared.mp4", 320, 240, 1)
	id, _ := importVideo(t, db, owner, source)
	waitVideoState(t, db, owner, id, "done")
	// 未授权时成员不能取得归属，也看不到共享媒体。
	if _, err := db.SharedAssetOwner(ctx, viewer.ID, id); err == nil {
		t.Fatal("unshared video exposed")
	}
	if lib, err := db.Shared(ctx, viewer.ID); err != nil || len(lib.Media) != 0 {
		t.Fatalf("unshared library: %+v %v", lib, err)
	}
	item := audience.Selection{Kind: "asset", ID: id, Rule: audience.Rule{Mode: "people", Add: []string{viewer.ID}}}
	preview, err := db.Audience(ctx, owner, item, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Audience(ctx, owner, preview, true); err != nil {
		t.Fatal(err)
	}
	sharedOwner, err := db.SharedAssetOwner(ctx, viewer.ID, id)
	if err != nil || sharedOwner != owner {
		t.Fatal("shared video owner", sharedOwner, err)
	}
	lib, err := db.Shared(ctx, viewer.ID)
	if err != nil || len(lib.Media) != 1 || lib.Media[0].ID != id || lib.Media[0].Name != "mp4" {
		t.Fatalf("shared library: %+v %v", lib, err)
	}
	if _, err := db.VideoPoster(ctx, owner, id); err != nil {
		t.Fatal("shared poster", err)
	}
	if _, _, err := db.OpenVideoPreview(ctx, owner, id); err != nil {
		t.Fatal("shared preview", err)
	}
}

func TestVideoRelocationRebuildsPreview(t *testing.T) {
	videoTools(t)
	settings, _ := fixture(t)
	db, err := Open(t.Context(), writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	owner := videoAccount(t, db)
	db.StartVideoJobs()
	id, _ := importVideo(t, db, owner, syntheticVideo(t, t.TempDir(), "move.mp4", 640, 360, 2))
	waitVideoState(t, db, owner, id, "done")
	next, err := db.Relocate(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	waitVideoState(t, next, owner, id, "done")
	if _, err := next.VideoPoster(t.Context(), owner, id); err != nil {
		t.Fatal(err)
	}
	if db.stopVideoJobs() {
		t.Fatal("source worker still active")
	}
}
