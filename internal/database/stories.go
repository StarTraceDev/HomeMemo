// 家庭故事和有序附件。Family stories and ordered attachments.

package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/StarTraceDev/HomeMemo/internal/photo"
	"github.com/StarTraceDev/HomeMemo/internal/story"
	"github.com/google/uuid"
)

// Stories 使用一致的读快照，附件和讲述人按当前归属过滤，旧版本不进入普通列表。
func (d *DB) Stories(ctx context.Context, archive, owner string) (story.Library, error) {
	var empty story.Library
	tx, err := d.sql.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()
	out := story.Library{Stories: []story.Entry{}, Media: []story.Media{}}
	rows, err := tx.QueryContext(ctx, `SELECT a.id,a.original_name,b.format FROM visible_asset a JOIN blob b USING(digest)
 WHERE a.owner_id=? ORDER BY a.rowid DESC`, owner)
	if err != nil {
		return empty, err
	}
	defer rows.Close()
	for rows.Next() {
		var m story.Media
		if err := rows.Scan(&m.ID, &m.Name, &m.Format); err != nil {
			return empty, err
		}
		out.Media = append(out.Media, m)
	}
	if err := rows.Err(); err != nil {
		return empty, err
	}
	entries, err := tx.QueryContext(ctx, `SELECT s.id,s.revision,r.title,r.body,json_extract(r.occurred,'$.original'),r.place,coalesce(n.id,''),
 (SELECT json_group_array(p.id ORDER BY l.position) FROM story_person l JOIN person p ON p.id=l.person_id
 WHERE l.story_id=s.id AND l.revision=s.revision AND p.archive_id=?),
 (SELECT json_group_array(a.id ORDER BY l.position) FROM story_asset l JOIN visible_asset a ON a.id=l.asset_id
 WHERE l.story_id=s.id AND l.revision=s.revision AND a.owner_id=s.owner_id),
 (SELECT json_group_array(t.name ORDER BY t.name) FROM story_tag st JOIN tag t ON t.id=st.tag_id WHERE st.story_id=s.id)
 FROM visible_story s JOIN story_revision r ON r.story_id=s.id AND r.revision=s.revision
 LEFT JOIN person n ON n.id=r.narrator_id AND n.archive_id=?
 WHERE s.owner_id=? ORDER BY r.rowid DESC`, archive, archive, owner)
	if err != nil {
		return empty, err
	}
	defer entries.Close()
	for entries.Next() {
		var e story.Entry
		var people, assets, tags string
		if err := entries.Scan(&e.ID, &e.Revision, &e.Title, &e.Body, &e.Date, &e.Place, &e.Narrator, &people, &assets, &tags); err != nil {
			return empty, err
		}
		if err := json.Unmarshal([]byte(people), &e.People); err != nil {
			return empty, err
		}
		if err := json.Unmarshal([]byte(assets), &e.Assets); err != nil {
			return empty, err
		}
		if err := json.Unmarshal([]byte(tags), &e.Tags); err != nil {
			return empty, err
		}
		if e.Tags == nil {
			e.Tags = []string{}
		}
		out.Stories = append(out.Stories, e)
	}
	if err := entries.Err(); err != nil {
		return empty, err
	}
	return out, nil
}

func requireLink(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return story.ErrReference
	}
	return nil
}

// SaveStory 在同一事务内校验版本、写入修订和全部引用。解绑只改变新版本，不删除原件。
func (d *DB) SaveStory(ctx context.Context, archive, owner string, e story.Entry) (story.Entry, error) {
	var empty story.Entry
	date, err := e.Normalize()
	if err != nil {
		return empty, err
	}
	var recording *photo.Staged
	committed := false
	if e.Narration != "" {
		u, err := d.UploadStatus(ctx, owner, e.Narration)
		if err != nil || u.Offset != u.Info.Size {
			return empty, story.ErrReference
		}
		kind, err := photo.UploadKind(u.Info.Name, u.Info.Size)
		if err != nil || kind != "audio" {
			return empty, story.ErrReference
		}
		if u.Asset != "" {
			for _, id := range e.Assets {
				if id == u.Asset {
					return empty, story.ErrReference
				}
			}
			e.Assets = append(e.Assets, u.Asset)
		} else {
			recording, err = d.uploadStage(u)
			if err != nil {
				return empty, err
			}
			defer func() {
				if committed {
					recording.Close()
				} else {
					recording.Pause()
				}
			}()
			if _, err := recording.InspectUpload(ctx); err != nil {
				return empty, err
			}
			if err := recording.Publish(ctx); err != nil {
				return empty, err
			}
		}
		e.Narration = ""
	}
	encoded, err := json.Marshal(date)
	if err != nil {
		return empty, err
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()
	var place sql.NullString
	if e.ID == "" {
		e.ID = uuid.NewString()
		if _, err := tx.ExecContext(ctx, "INSERT INTO story(id,owner_id,revision) VALUES(?,?,1)", e.ID, owner); err != nil {
			return empty, err
		}
	} else {
		result, err := tx.ExecContext(ctx, "UPDATE story SET revision=revision+1 WHERE id=? AND owner_id=? AND revision=? AND id IN (SELECT id FROM visible_story)", e.ID, owner, e.Revision)
		if err != nil {
			return empty, err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return empty, err
		}
		if n != 1 {
			return empty, story.ErrConflict
		}
		if err := tx.QueryRowContext(ctx, "SELECT place_id FROM story_revision WHERE story_id=? AND revision=?", e.ID, e.Revision).Scan(&place); err != nil {
			return empty, err
		}
	}
	e.Revision++
	// 地名相同不合并地点，修订名称时保留本故事原地点编号。
	if e.Place == "" {
		place = sql.NullString{}
	} else if !place.Valid {
		place = sql.NullString{String: uuid.NewString(), Valid: true}
	}
	if e.Narrator != "" {
		var id string
		err := tx.QueryRowContext(ctx, "SELECT id FROM person WHERE id=? AND archive_id=?", e.Narrator, archive).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return empty, story.ErrReference
		}
		if err != nil {
			return empty, err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO story_revision(story_id,revision,author_id,title,body,occurred,place_id,place,narrator_id)
 VALUES(?,?,?,?,?,?,?,?,nullif(?,''))`, e.ID, e.Revision, owner, e.Title, e.Body, string(encoded), place, e.Place, e.Narrator)
	if err != nil {
		return empty, err
	}
	for i, id := range e.People {
		if err := requireLink(tx.ExecContext(ctx, `INSERT INTO story_person SELECT ?,?,?,id FROM person WHERE id=? AND archive_id=?`, e.ID, e.Revision, i, id, archive)); err != nil {
			return empty, err
		}
	}
	// 故事校验失败时一同回滚录音记录。Roll back the recording and story together on conflict.
	if recording != nil {
		if err := registerMedia(ctx, tx, owner, recording); err != nil {
			return empty, err
		}
		e.Assets = append(e.Assets, recording.ID)
	}
	for i, id := range e.Assets {
		if err := requireLink(tx.ExecContext(ctx, `INSERT INTO story_asset SELECT ?,?,?,id FROM visible_asset WHERE id=? AND owner_id=?`, e.ID, e.Revision, i, id, owner)); err != nil {
			return empty, err
		}
	}
	ready, err := searchReady(ctx, tx)
	if err != nil {
		return empty, err
	}
	if ready {
		if _, err := tx.ExecContext(ctx, "DELETE FROM story_tag WHERE story_id=?", e.ID); err != nil {
			return empty, err
		}
		for _, name := range e.Tags {
			var tagID string
			err := tx.QueryRowContext(ctx, "SELECT id FROM tag WHERE owner_id=? AND name=?", owner, name).Scan(&tagID)
			if errors.Is(err, sql.ErrNoRows) {
				tagID = uuid.NewString()
				_, err = tx.ExecContext(ctx, "INSERT INTO tag(id,owner_id,name) VALUES(?,?,?)", tagID, owner, name)
			}
			if err != nil {
				return empty, err
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO story_tag(story_id,tag_id) VALUES(?,?)", e.ID, tagID); err != nil {
				return empty, err
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM tag WHERE owner_id=? AND NOT EXISTS(SELECT 1 FROM story_tag WHERE tag_id=tag.id)", owner); err != nil {
			return empty, err
		}
		if err := indexStory(ctx, tx, archive, e.ID); err != nil {
			return empty, err
		}
	}
	if err := tx.Commit(); err != nil {
		return empty, err
	}
	committed = true
	return e, nil
}
