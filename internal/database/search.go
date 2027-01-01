// 中文分词与全文检索。Chinese tokenization and full-text search.

package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/search"
)

// searchReady 让旧版结构和迁移测试在尚未建立索引表时保持只读兼容。
func searchReady(ctx context.Context, q reader) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name='search_fts'").Scan(&n)
	return n > 0, err
}

func writeSearch(ctx context.Context, tx *sql.Tx, kind, id, scope, text string) error {
	ready, err := searchReady(ctx, tx)
	if err != nil || !ready {
		return err
	}
	terms := search.Split(text)
	if _, err := tx.ExecContext(ctx, "DELETE FROM search_fts WHERE kind=? AND item_id=?", kind, id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO search_fts(kind,item_id,scope_id,unigrams,bigrams,words)
 VALUES(?,?,?,?,?,?)`, kind, id, scope, terms.Unigrams, terms.Bigrams, terms.Words)
	return err
}

// indexPerson 仅索引姓名与别名，故事通过关联人物编号在查询时合并，不重复存储派生副本。
func indexPerson(ctx context.Context, tx *sql.Tx, archive string, p person.Profile) error {
	return writeSearch(ctx, tx, "person", p.ID, archive, p.Name+" "+strings.Join(p.Aliases, " "))
}

// indexStory 索引当前修订的标题、正文、地点、日期原文与标签；旧修订不进入检索。
func indexStory(ctx context.Context, tx *sql.Tx, archive, id string) error {
	ready, err := searchReady(ctx, tx)
	if err != nil || !ready {
		return err
	}
	var title, body, place, occurred, tagsJSON string
	err = tx.QueryRowContext(ctx, `SELECT r.title,r.body,r.place,coalesce(json_extract(r.occurred,'$.original'),''),
 coalesce((SELECT json_group_array(t.name) FROM story_tag st JOIN tag t ON t.id=st.tag_id WHERE st.story_id=s.id),'[]')
 FROM visible_story s JOIN story_revision r ON r.story_id=s.id AND r.revision=s.revision WHERE s.id=?`, id).
		Scan(&title, &body, &place, &occurred, &tagsJSON)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = tx.ExecContext(ctx, "DELETE FROM search_fts WHERE kind='story' AND item_id=?", id)
		return err
	}
	if err != nil {
		return err
	}
	var tags []string
	if err := json.Unmarshal([]byte(tagsJSON), &tags); err != nil {
		return err
	}
	text := strings.Join([]string{title, body, place, occurred, strings.Join(tags, " ")}, " ")
	return writeSearch(ctx, tx, "story", id, archive, text)
}

type searchDoc struct{ kind, id, scope, text string }

// rebuildSearch 从权威人物与故事表重建派生索引，旧库升级和恢复后都重新计算。
func rebuildSearch(ctx context.Context, db *sql.DB) error {
	ready, err := searchReady(ctx, db)
	if err != nil || !ready {
		return err
	}
	docs := []searchDoc{}
	rows, err := db.QueryContext(ctx, `SELECT p.id,p.archive_id,p.name,p.aliases FROM person p`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id, archive, name, aliasesJSON string
		if err := rows.Scan(&id, &archive, &name, &aliasesJSON); err != nil {
			rows.Close()
			return err
		}
		var aliases []string
		if err := json.Unmarshal([]byte(aliasesJSON), &aliases); err != nil {
			rows.Close()
			return err
		}
		docs = append(docs, searchDoc{"person", id, archive, name + " " + strings.Join(aliases, " ")})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	rows, err = db.QueryContext(ctx, `SELECT s.id,a.archive_id,r.title,r.body,r.place,coalesce(json_extract(r.occurred,'$.original'),''),
 coalesce((SELECT json_group_array(t.name) FROM story_tag st JOIN tag t ON t.id=st.tag_id WHERE st.story_id=s.id),'[]')
 FROM visible_story s JOIN account a ON a.id=s.owner_id JOIN story_revision r ON r.story_id=s.id AND r.revision=s.revision`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id, archive, title, body, place, occurred, tagsJSON string
		if err := rows.Scan(&id, &archive, &title, &body, &place, &occurred, &tagsJSON); err != nil {
			rows.Close()
			return err
		}
		var tags []string
		if err := json.Unmarshal([]byte(tagsJSON), &tags); err != nil {
			rows.Close()
			return err
		}
		text := strings.Join([]string{title, body, place, occurred, strings.Join(tags, " ")}, " ")
		docs = append(docs, searchDoc{"story", id, archive, text})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM search_fts"); err != nil {
		return err
	}
	for _, doc := range docs {
		terms := search.Split(doc.text)
		if _, err := tx.ExecContext(ctx, `INSERT INTO search_fts(kind,item_id,scope_id,unigrams,bigrams,words)
 VALUES(?,?,?,?,?,?)`, doc.kind, doc.id, doc.scope, terms.Unigrams, terms.Bigrams, terms.Words); err != nil {
			return err
		}
	}
	return tx.Commit()
}
