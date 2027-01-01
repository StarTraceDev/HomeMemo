// 一致性档案交换与校验。Consistent archive exchange and validation.

package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/StarTraceDev/HomeMemo/internal/backup"
	"github.com/StarTraceDev/HomeMemo/internal/photo"
	"github.com/StarTraceDev/HomeMemo/internal/video"
	"github.com/StarTraceDev/HomeMemo/migrations"
	"github.com/google/uuid"
)

// ErrExchangeBusy 表示本档案已有快照正在生成。
var ErrExchangeBusy = errors.New("snapshot in progress")

type original struct {
	digest, format string
	size           int64
}

func (o original) path() string {
	ext := o.format
	if ext == "jpeg" {
		ext = "jpg"
	}
	return "originals/" + o.digest[:2] + "/" + o.digest + "." + ext
}

// maxOriginal 是单个原件的读取上限：视频单独放宽，其余媒体保持 64 MiB。
func maxOriginal(format string) int64 {
	if video.IsFormat(format) {
		return video.MaxBytes
	}
	return 64 << 20
}

// Exchange 只交给受信任的归档写入器。调用方必须丢弃所有未成功结束的输出。
// 单连接在线备份期间暂停主库变更，之后在独立副本读取，不长期占用主库。
// 原件以流式写入并同步复核摘要，大视频不会整段读入内存。
func (d *DB) Exchange(ctx context.Context, archive, dest string, out backup.Writer) (result error) {
	if !d.exchange.TryLock() {
		return ErrExchangeBusy
	}
	defer d.exchange.Unlock()
	folder, err := d.writer.Folder()
	if err != nil {
		return err
	}
	if folder.ID != archive || out == nil {
		return ErrInvalid
	}
	target, err := d.ReadingDestination(dest)
	if err != nil {
		return err
	}
	if err := photo.CheckSpace(target, 0); err != nil {
		return err
	}
	// 内存副本不在目标磁盘留下包含登录凭据的明文数据库。
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	defer func() { result = errors.Join(result, db.Close()) }()
	if err := copyPages(ctx, d.sql, db); err != nil {
		return err
	}
	if _, err := validate(ctx, db, archive, migrations.SQL()); err != nil {
		return err
	}
	id := uuid.NewString()
	items, err := d.pin(ctx, db, id, target)
	if err != nil {
		return err
	}
	defer func() {
		// 即使用户取消，也要在释放独占权之前解除原件引用。
		_, err := d.sql.Exec("DELETE FROM snapshot_item WHERE snapshot_id=?", id)
		result = errors.Join(result, err)
	}()
	var sums strings.Builder
	write := func(name string, data []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), name)
		return out.File(name, data)
	}
	if err := write("README.txt", []byte(`HomeMemo · 家庭档案 / Family archive
核对 SHA256SUMS 后打开 index.html。请保护解密后的全部文件。
Verify SHA256SUMS before opening index.html. Protect all decrypted files.
manifest.json describes the format, counts and file naming rules.
records/ contains JSON data and story history. schema/ describes each volume.
originals/ contains original files. index/media.csv maps imports to files.
Login credentials are excluded. Keep the encrypted backup and your private key separate.
本包不含旧登录凭据。媒体及故事的使用权仍归各自权利人。
Rights to family content remain with the respective rights holders.
`)); err != nil {
		return err
	}
	counts, err := records(ctx, db, currentFormat, write)
	if err != nil {
		return err
	}
	if err := browse(ctx, db, write); err != nil {
		return err
	}
	for _, o := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		f, err := photo.OpenOriginal(ctx, folder.Path, o.digest, o.size)
		if err != nil {
			return fmt.Errorf("%s: %w", o.path(), err)
		}
		hash := sha256.New()
		streamErr := out.Stream(o.path(), o.size, io.TeeReader(f, hash))
		if err := errors.Join(streamErr, f.Close()); err != nil {
			return fmt.Errorf("%s: %w", o.path(), err)
		}
		if fmt.Sprintf("%x", hash.Sum(nil)) != o.digest {
			return fmt.Errorf("%s: %w", o.path(), photo.ErrDamaged)
		}
		fmt.Fprintf(&sums, "%x  %s\n", hash.Sum(nil), o.path())
	}
	manifest, err := exchangeManifest(archive, id, currentFormat, counts)
	if err != nil {
		return err
	}
	if err := write("manifest.json", manifest); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := out.File("SHA256SUMS", []byte(sums.String())); err != nil {
		return err
	}
	return ctx.Err()
}

func (d *DB) pin(ctx context.Context, db *sql.DB, id, target string) ([]original, error) {
	rows, err := db.QueryContext(ctx, "SELECT digest,format,size FROM blob ORDER BY digest")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []original
	var size uint64
	for rows.Next() {
		var o original
		if err := rows.Scan(&o.digest, &o.format, &o.size); err != nil {
			return nil, err
		}
		if len(o.digest) != 64 || o.size < 1 || o.size > maxOriginal(o.format) {
			return nil, ErrInvalid
		}
		size += uint64(o.size) + 1024
		items = append(items, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var pages, bytes uint64
	if err := db.QueryRowContext(ctx, "SELECT page_count,page_size FROM pragma_page_count,pragma_page_size").Scan(&pages, &bytes); err != nil {
		return nil, err
	}
	if err := photo.CheckSpace(target, size+pages*bytes*2); err != nil {
		return nil, err
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, o := range items {
		if _, err := tx.ExecContext(ctx, "INSERT INTO snapshot_item(snapshot_id,digest) VALUES(?,?)", id, o.digest); err != nil {
			return nil, err
		}
	}
	return items, tx.Commit()
}

func exchangeManifest(archive, id string, format int, counts map[string]int) ([]byte, error) {
	extensions := map[string]string{"jpeg": "jpg", "png": "png", "mp3": "mp3", "m4a": "m4a", "wav": "wav"}
	// 格式 7 起包含视频原件；旧格式清单保持原有扩展名集合，预检按原格式逐字节重建。
	if format >= 7 {
		for _, ext := range video.Formats() {
			extensions[ext] = ext
		}
	}
	return json.Marshal(map[string]any{
		"format": format, "archive": archive, "snapshot": id, "counts": counts,
		"batchSize": batchSize, "records": "records/{table}.json", "continuation": "records/{table}-%06d.json", "firstContinuation": 1,
		"originals": "originals/{prefix}/{sha256}.{extension}", "prefixLength": 2,
		"extensions": extensions,
	})
}
