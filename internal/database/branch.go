// 支系授权及操作记录。Branch permissions and audit history.

package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
	"github.com/StarTraceDev/HomeMemo/internal/person"
)

func eventHash(prev string, e audience.Event) string {
	data, _ := json.Marshal(e)
	return fmt.Sprintf("%x", sha256.Sum256(append([]byte(prev), data...)))
}

func logBranch(ctx context.Context, tx *sql.Tx, actor, action, root, target string) error {
	e := audience.Event{Actor: actor, Action: action, Root: root, Target: target, Created: time.Now().UTC().Format(time.RFC3339Nano)}
	var prev string
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(position),0)+1,coalesce((SELECT digest FROM branch_event ORDER BY position DESC LIMIT 1),'') FROM branch_event").Scan(&e.Position, &prev); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO branch_event VALUES(?,?,?,?,?,?,?)", e.Position, actor, action, root, target, e.Created, eventHash(prev, e))
	return err
}

func branchHistory(ctx context.Context, q reader, d *audience.Directory) error {
	d.Managers = []audience.Manager{}
	d.Events = []audience.Event{}
	rows, err := q.QueryContext(ctx, "SELECT root,manager FROM branch_manager ORDER BY root")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var m audience.Manager
		if err := rows.Scan(&m.Root, &m.Manager); err != nil {
			return err
		}
		d.Managers = append(d.Managers, m)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	events, err := q.QueryContext(ctx, "SELECT position,actor,action,root,target,created_at,digest FROM branch_event ORDER BY position")
	if err != nil {
		return err
	}
	defer events.Close()
	prev := ""
	roles := map[string]string{}
	for events.Next() {
		var e audience.Event
		var hash string
		if err := events.Scan(&e.Position, &e.Actor, &e.Action, &e.Root, &e.Target, &e.Created, &hash); err != nil {
			return err
		}
		if e.Position != len(d.Events)+1 || hash != eventHash(prev, e) {
			return ErrInvalid
		}
		if e.Action == "dates" {
			if roles[e.Root] != e.Actor {
				return ErrInvalid
			}
		} else {
			if e.Actor != d.Owner {
				return ErrInvalid
			}
			if e.Action == "assign" {
				roles[e.Root] = e.Target
			} else {
				if roles[e.Root] != e.Target {
					return ErrInvalid
				}
				delete(roles, e.Root)
			}
		}
		prev = hash
		d.Events = append(d.Events, e)
	}
	if err := events.Err(); err != nil {
		return err
	}
	if len(roles) != len(d.Managers) {
		return ErrInvalid
	}
	for _, m := range d.Managers {
		if roles[m.Root] != m.Manager {
			return ErrInvalid
		}
	}
	return nil
}

// AssignBranch 在同一事务比较原任人、核验新任人并记录职责变更。
func (d *DB) AssignBranch(ctx context.Context, owner, root, from, to string) error {
	if from == to {
		return audience.ErrRule
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var actor, old string
	err = tx.QueryRowContext(ctx, "SELECT person_id,coalesce((SELECT manager FROM branch_manager WHERE root=?),'') FROM owner_binding WHERE owner_id=?", root, owner).Scan(&actor, &old)
	if err != nil || old != from || root == actor {
		return audience.ErrRule
	}
	if from != "" && to != "" {
		return nominate(ctx, tx, actor, root, from, to)
	}
	if from != "" {
		if _, err := tx.ExecContext(ctx, "DELETE FROM branch_manager WHERE root=?", root); err != nil {
			return err
		}
	}
	action, target := "revoke", from
	if to != "" {
		action, target = "assign", to
		res, err := tx.ExecContext(ctx, "INSERT INTO branch_manager SELECT ?,person_id FROM viewer_secret WHERE person_id=?", root, to)
		if err != nil {
			return audience.ErrRule
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return audience.ErrRule
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO branch_scope SELECT root,link FROM branch_edges WHERE root=?", root); err != nil {
			return err
		}
	}
	if err := logBranch(ctx, tx, actor, action, root, target); err != nil {
		return err
	}
	return tx.Commit()
}

const managedLinks = ` FROM branch_scope s JOIN branch_edges USING(root,link) JOIN branch_manager USING(root)
 JOIN viewer_secret v ON v.person_id=manager JOIN relationship r ON r.id=s.link
 JOIN person p ON p.id=r.from_id JOIN person c ON c.id=r.to_id WHERE manager=?`

// BranchLinks 只查询任命时和当前都在支系内的关系。
func (d *DB) BranchLinks(ctx context.Context, viewer string) ([]audience.BranchLink, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT root,r.id,r.revision,p.name,c.name,coalesce(json_extract(started,'$.original'),''),coalesce(json_extract(ended,'$.original'),'')`+managedLinks+" ORDER BY root,r.id", viewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	links := []audience.BranchLink{}
	for rows.Next() {
		var l audience.BranchLink
		if err := rows.Scan(&l.Root, &l.ID, &l.Revision, &l.Parent, &l.Child, &l.Start, &l.End); err != nil {
			return nil, err
		}
		links = append(links, l)
	}
	return links, rows.Err()
}

// BranchDates 仅允许修改支系内关系日期。端点、状态和关系类型均取自数据库。
func (d *DB) BranchDates(ctx context.Context, viewer, root, id string, revision int, start, end string) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r := person.Relationship{Start: start, End: end}
	if err := tx.QueryRowContext(ctx, "SELECT r.from_id,r.to_id,r.kind,r.status"+managedLinks+" AND root=? AND r.id=? AND r.revision=?", viewer, root, id, revision).Scan(&r.FromID, &r.ToID, &r.Kind, &r.Status); err != nil {
		return audience.ErrRule
	}
	a, b, err := r.Normalize()
	if err != nil {
		return err
	}
	first, err := dateValue(a)
	if err != nil {
		return err
	}
	last, err := dateValue(b)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, "UPDATE relationship SET started=?,ended=?,revision=revision+1,updated_at=CURRENT_TIMESTAMP WHERE id=? AND revision=?", first, last, id, revision)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return audience.ErrRule
	}
	if err := logBranch(ctx, tx, viewer, "dates", root, id); err != nil {
		return err
	}
	return tx.Commit()
}
