// 亲属关系与生效日期。Family links and effective dates.

package database

import (
	"context"
	"database/sql"
	"errors"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/google/uuid"
	"github.com/mattn/go-sqlite3"
)

// Relationships 返回当前人物在档案中的直接关系。两端读取同一条记录，方向不变。
func (d *DB) Relationships(ctx context.Context, archive, focus string) ([]person.Relationship, error) {
	rows, err := d.sql.QueryContext(ctx, `
 SELECT id,revision,from_id,to_id,kind,status,
        coalesce(json_extract(started,'$.original'),''),coalesce(json_extract(ended,'$.original'),'')
 FROM relationship WHERE archive_id=? AND (from_id=? OR to_id=?) ORDER BY rowid DESC`, archive, focus, focus)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []person.Relationship{}
	for rows.Next() {
		var r person.Relationship
		if err := rows.Scan(&r.ID, &r.Revision, &r.FromID, &r.ToID, &r.Kind, &r.Status, &r.Start, &r.End); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// SaveRelationship 只在引用、版本和祖先链全部有效时提交关系，不自动扩大权限。
func (d *DB) SaveRelationship(ctx context.Context, archive string, r person.Relationship) (person.Relationship, error) {
	return d.ConfirmRelationship(ctx, archive, r, nil)
}

// ConfirmRelationship 只在撤销清单与已确认内容一致时提交。
func (d *DB) ConfirmRelationship(ctx context.Context, archive string, r person.Relationship, confirmed []audience.Loss) (person.Relationship, error) {
	var empty person.Relationship
	start, end, err := r.Normalize()
	if err != nil {
		return empty, err
	}
	first, err := dateValue(start)
	if err != nil {
		return empty, err
	}
	last, err := dateValue(end)
	if err != nil {
		return empty, err
	}
	// 先在写事务内应用候选记录，再检查最终图。反转亲子方向时旧边已被替换，
	// 并发请求也不能先后通过同一份过期的祖先链校验。
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()
	before, err := grants(ctx, tx)
	if err != nil {
		return empty, err
	}
	var parent bool
	if r.ID == "" && r.Revision == 0 {
		r.ID = uuid.NewString()
		err = tx.QueryRowContext(ctx, `INSERT INTO relationship(id,archive_id,from_id,to_id,kind,status,started,ended)
    VALUES(?,?,?,?,?,?,?,?) RETURNING revision,is_parent`,
			r.ID, archive, r.FromID, r.ToID, r.Kind, r.Status, first, last).Scan(&r.Revision, &parent)
	} else {
		err = tx.QueryRowContext(ctx, `UPDATE relationship SET from_id=?,to_id=?,kind=?,status=?,started=?,ended=?,
    revision=revision+1,updated_at=CURRENT_TIMESTAMP WHERE archive_id=? AND id=? AND revision=?
    RETURNING revision,is_parent`,
			r.FromID, r.ToID, r.Kind, r.Status, first, last, archive, r.ID, r.Revision).Scan(&r.Revision, &parent)
	}
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return empty, person.ErrConflict
		}
		var sqliteErr sqlite3.Error
		if errors.As(err, &sqliteErr) {
			switch sqliteErr.ExtendedCode {
			case sqlite3.ErrConstraintForeignKey:
				return empty, person.ErrReference
			case sqlite3.ErrConstraintUnique:
				return empty, person.ErrDuplicate
			}
		}
		return empty, err
	}
	if parent {
		// 存疑和历史亲子边同样不能形成环。UNION 以人物 ID 去重，处理多路径和已有环。
		var cycle bool
		err = tx.QueryRowContext(ctx, `WITH RECURSIVE descendants(id) AS (
    SELECT ?
    UNION
    SELECT r.to_id FROM relationship r JOIN descendants d ON r.from_id=d.id
    WHERE r.archive_id=? AND r.is_parent
   ) SELECT EXISTS(SELECT 1 FROM descendants WHERE id=?)`, r.ToID, archive, r.FromID).Scan(&cycle)
		if err != nil {
			return empty, err
		}
		if cycle {
			return empty, person.ErrCycle
		}
	}
	if err := pruneAudience(ctx, tx, archive); err != nil {
		return empty, err
	}
	if err := reviewLosses(ctx, tx, before, confirmed); err != nil {
		return empty, err
	}
	if err := tx.Commit(); err != nil {
		return empty, err
	}
	return r, nil
}
