// 回收站、恢复与原件清理。Recycle records and retry interrupted file removal.
package database

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"time"
)

var ErrTrashPending = errors.New("cleanup pending")
var ErrTrash = errors.New("invalid trash operation")

// TrashRequest 回收站操作。One owner-authorized operation.
type TrashRequest struct {
	Action  string `json:"action"`
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Confirm bool   `json:"confirm"`
}

// TrashItem 只读列表项。Metadata for one recycled item.
type TrashItem struct {
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Expires int64  `json:"expires"`
}

const retention = 30 * 24 * 60 * 60

func recycled(ctx context.Context, q reader, kind, id string) bool {
	var yes bool
	return q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM trash WHERE kind=? AND item_id=?)", kind, id).Scan(&yes) != nil || yes
}

// Trash 仅处理当前管理员的资料。Scope mutations and the resulting list to one owner.
func (d *DB) Trash(ctx context.Context, archive, owner string, r TrashRequest) ([]TrashItem, error) {
	if r.Action == "list" {
		// 重试中断的文件清理，按管理员范围逐项处理到期资料。Retry cleanup and expire only this owner's entries.
		if err := d.removePending(ctx); err != nil {
			return nil, err
		}
		for {
			expired := TrashRequest{Action: "purge", Confirm: true}
			err := d.sql.QueryRowContext(ctx, "SELECT kind,item_id FROM trash WHERE owner_id=? AND deleted_at<=? LIMIT 1", owner, time.Now().Unix()-retention).Scan(&expired.Kind, &expired.ID)
			if errors.Is(err, sql.ErrNoRows) {
				break
			}
			if err != nil {
				return nil, err
			}
			if err = d.changeTrash(ctx, archive, owner, expired); err != nil {
				return nil, err
			}
		}
	} else {
		if !r.Confirm || (r.Kind != "story" && r.Kind != "asset") {
			return nil, ErrTrash
		}
		if err := d.changeTrash(ctx, archive, owner, r); err != nil {
			return nil, err
		}
	}
	rows, err := d.sql.QueryContext(ctx, `SELECT t.kind,t.item_id,coalesce(a.original_name,r.title),t.deleted_at
 FROM trash t LEFT JOIN asset a ON t.kind='asset' AND a.id=t.item_id
 LEFT JOIN story s ON t.kind='story' AND s.id=t.item_id
 LEFT JOIN story_revision r ON r.story_id=s.id AND r.revision=s.revision
 WHERE t.owner_id=? ORDER BY t.deleted_at DESC,t.rowid DESC`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []TrashItem{}
	for rows.Next() {
		var item TrashItem
		if err := rows.Scan(&item.Kind, &item.ID, &item.Name, &item.Expires); err != nil {
			return nil, err
		}
		item.Expires += retention
		items = append(items, item)
	}
	return items, rows.Err()
}

func (d *DB) changeTrash(ctx context.Context, archive, owner string, r TrashRequest) error {
	if r.Action == "purge" {
		if !d.exchange.TryLock() {
			return ErrTrashPending
		}
		defer d.exchange.Unlock()
		if r.Kind == "asset" && d.stopVideoJobs() {
			defer d.StartVideoJobs()
		}
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if !owned(ctx, tx, owner, r.Kind, r.ID) {
		return ErrTrash
	}
	now := time.Now().Unix()
	switch r.Action {
	case "move":
		_, err = tx.ExecContext(ctx, "INSERT INTO trash VALUES(?,?,?,?)", r.Kind, r.ID, owner, now)
	case "restore", "purge":
		var stamp int64
		err = tx.QueryRowContext(ctx, "DELETE FROM trash WHERE kind=? AND item_id=? AND owner_id=? RETURNING deleted_at", r.Kind, r.ID, owner).Scan(&stamp)
		if err != nil {
			return ErrTrash
		}
		if r.Action == "restore" && stamp+retention <= now {
			return ErrTrash
		}
		if r.Action == "purge" {
			err = purge(ctx, tx, r)
		}
	default:
		return ErrTrash
	}
	if err != nil {
		return err
	}
	if r.Kind == "story" {
		if err = indexStory(ctx, tx, archive, r.ID); err != nil {
			return err
		}
	}
	if r.Action == "move" && r.Kind == "asset" {
		// 重新上传相同的文件应产生新记录。Do not return a deleted asset on a subsequent upload.
		if _, err = tx.ExecContext(ctx, "DELETE FROM upload WHERE asset_id=?", r.ID); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO trash_event VALUES(?,?,?,?,?)", owner, r.Action, r.Kind, r.ID, now); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if r.Action == "purge" && r.Kind == "asset" {
		return d.removePending(ctx)
	}
	return nil
}

// purge 事务内移除历史引用并压紧附件序号。Preserve the order of surviving attachments in every revision.
func purge(ctx context.Context, tx *sql.Tx, r TrashRequest) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM visibility WHERE kind=? AND item_id=?", r.Kind, r.ID); err != nil {
		return err
	}
	if r.Kind == "story" {
		for _, table := range []string{"story_tag", "story_asset", "story_person", "story_revision"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE story_id=?", r.ID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM tag WHERE NOT EXISTS(SELECT 1 FROM story_tag WHERE tag_id=tag.id)"); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM story WHERE id=?", r.ID)
		return err
	}
	var digest string
	if err := tx.QueryRowContext(ctx, "SELECT digest FROM asset WHERE id=?", r.ID).Scan(&digest); err != nil {
		return err
	}
	for _, statement := range []string{
		"DELETE FROM portrait WHERE asset_id=?1",
		"INSERT OR REPLACE INTO residence(rowid,id,person_id,name,period,address,photo) SELECT rowid,id,person_id,name,period,address,'' FROM residence WHERE photo=?1",
		`CREATE TEMP TABLE kept_links AS SELECT story_id,revision,row_number() OVER(PARTITION BY story_id,revision ORDER BY position)-1 AS pos,asset_id FROM story_asset
 WHERE asset_id<>?1 AND (story_id,revision) IN (SELECT story_id,revision FROM story_asset WHERE asset_id=?1)`,
		"DELETE FROM story_asset WHERE (story_id,revision) IN (SELECT story_id,revision FROM story_asset WHERE asset_id=?1)",
		"INSERT INTO story_asset SELECT * FROM kept_links",
		"DROP TABLE kept_links",
		"DELETE FROM asset WHERE id=?1",
	} {
		var args []any
		if strings.Contains(statement, "?1") {
			args = []any{r.ID}
		}
		if _, err := tx.ExecContext(ctx, statement, args...); err != nil {
			return err
		}
	}
	var shared, pinned bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM asset WHERE digest=?1),EXISTS(SELECT 1 FROM snapshot_item WHERE digest=?1)", digest).Scan(&shared, &pinned); err != nil {
		return err
	}
	if shared {
		return nil
	}
	if pinned {
		return ErrTrashPending
	}
	for _, table := range []string{"job", "rendition", "blob"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE digest=?", digest); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO pending_removal VALUES(?)", digest)
	return err
}

// removePending 只删除已提交且未被重新引用的文件。Never unlink a digest that has been imported again.
func (d *DB) removePending(ctx context.Context) error {
	// 等待进行中的照片生成，防止删除后又发布缓存。Drain photo generation before unlinking.
	d.previews.Lock()
	defer d.previews.Unlock()
	folder, err := d.writer.Folder()
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(folder.Path)
	if err != nil {
		return ErrTrashPending
	}
	defer root.Close()
	for {
		var digest string
		err = d.sql.QueryRowContext(ctx, "SELECT digest FROM pending_removal LIMIT 1").Scan(&digest)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil || !validDigest(digest) {
			return ErrTrashPending
		}
		var live bool
		if err = d.sql.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM blob WHERE digest=?)", digest).Scan(&live); err != nil {
			return err
		}
		if !live {
			for _, path := range []string{"renditions/" + digest + "-thumb-v1", "renditions/" + digest + "-screen-v1", "renditions/" + renditionName(digest, "preview"), "renditions/" + renditionName(digest, "poster"), "originals/" + digest} {
				if err = root.Remove(path); err != nil && !os.IsNotExist(err) {
					return ErrTrashPending
				}
			}
		}
		if _, err = d.sql.ExecContext(ctx, "DELETE FROM pending_removal WHERE digest=?", digest); err != nil {
			return err
		}
	}
}
