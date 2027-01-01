// 资料受众与授权名单。Access lists and sharing rules.

package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/story"
)

// BindOwner 将管理员作为内容主人与本人档案一次性关联。不能重新认领他人账号。
func (d *DB) BindOwner(ctx context.Context, owner, id string) error {
	result, err := d.sql.ExecContext(ctx, `INSERT INTO owner_binding SELECT a.id,p.id FROM account a JOIN person p ON p.archive_id=a.archive_id
 WHERE a.id=? AND p.id=? AND NOT EXISTS(SELECT 1 FROM viewer WHERE person_id=p.id)`, owner, id)
	if err != nil {
		return errors.Join(audience.ErrRule, err)
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return audience.ErrRule
	}
	return nil
}

// VerifyMember 仅创建核验过的成员，或为恢复后尚无凭据的同名账号设置新密码。
func (d *DB) VerifyMember(ctx context.Context, owner, id, login string, salt, verifier []byte) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var valid bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM owner_binding b JOIN account a ON b.owner_id=a.id JOIN person p ON p.archive_id=a.archive_id WHERE b.owner_id=? AND b.person_id<>? AND p.id=?)`, owner, id, id).Scan(&valid)
	if err != nil || !valid {
		return errors.Join(audience.ErrRule, err)
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO viewer VALUES(?,?) ON CONFLICT(person_id) DO NOTHING", id, login); err != nil {
		return errors.Join(audience.ErrRule, err)
	}
	result, err := tx.ExecContext(ctx, "INSERT INTO viewer_secret SELECT person_id,?,? FROM viewer WHERE person_id=? AND login=?", salt, verifier, id, login)
	if err != nil {
		return errors.Join(audience.ErrRule, err)
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return audience.ErrRule
	}
	return tx.Commit()
}

// ViewerCredentials 只为通过核验且已设置凭据的账号提供登录材料。
func (d *DB) ViewerCredentials(ctx context.Context, login string) (id string, salt, verifier []byte, err error) {
	err = d.sql.QueryRowContext(ctx, "SELECT person_id,salt,verifier FROM viewer JOIN viewer_secret USING(person_id) WHERE login=?", login).Scan(&id, &salt, &verifier)
	return
}

type accessGraph struct {
	directory        audience.Directory
	links            []audience.Link
	active, verified []string
}

func graph(ctx context.Context, q reader, owner string) (accessGraph, error) {
	g := accessGraph{directory: audience.Directory{Members: []audience.Member{}, Rules: []audience.Selection{}}}
	err := q.QueryRowContext(ctx, "SELECT person_id FROM owner_binding WHERE owner_id=?", owner).Scan(&g.directory.Owner)
	if errors.Is(err, sql.ErrNoRows) {
		return g, nil
	}
	if err != nil {
		return g, err
	}
	rows, err := q.QueryContext(ctx, `SELECT v.person_id,v.login,s.person_id IS NOT NULL FROM viewer v LEFT JOIN viewer_secret s USING(person_id) ORDER BY v.login`)
	if err != nil {
		return g, err
	}
	defer rows.Close()
	for rows.Next() {
		var m audience.Member
		if err := rows.Scan(&m.Person, &m.Login, &m.Active); err != nil {
			return g, err
		}
		g.verified = append(g.verified, m.Person)
		if m.Active {
			g.active = append(g.active, m.Person)
		}
		g.directory.Members = append(g.directory.Members, m)
	}
	if err := rows.Err(); err != nil {
		return g, err
	}
	edges, err := q.QueryContext(ctx, `SELECT from_id,to_id,kind FROM relationship WHERE status='confirmed'`)
	if err != nil {
		return g, err
	}
	defer edges.Close()
	for edges.Next() {
		var l audience.Link
		if err := edges.Scan(&l.From, &l.To, &l.Kind); err != nil {
			return g, err
		}
		g.links = append(g.links, l)
	}
	if err := edges.Err(); err != nil {
		return g, err
	}
	rules, err := q.QueryContext(ctx, "SELECT kind,item_id,revision,rule,approved FROM visibility WHERE owner_id=?", owner)
	if err != nil {
		return g, err
	}
	defer rules.Close()
	for rules.Next() {
		var item audience.Selection
		var rule, approved string
		if err := rules.Scan(&item.Kind, &item.ID, &item.Revision, &rule, &approved); err != nil {
			return g, err
		}
		if json.Unmarshal([]byte(rule), &item.Rule) != nil || json.Unmarshal([]byte(approved), &item.Approved) != nil {
			return g, ErrInvalid
		}
		g.directory.Rules = append(g.directory.Rules, item)
	}
	return g, rules.Err()
}

// Audiences 仅读取当前主人保存的名单。
func (d *DB) Audiences(ctx context.Context, owner string) (audience.Directory, error) {
	g, err := graph(ctx, d.sql, owner)
	if err == nil {
		err = branchHistory(ctx, d.sql, &g.directory)
	}
	return g.directory, err
}

func owned(ctx context.Context, q reader, owner, kind, id string) bool {
	if kind == "home" || kind == "address" {
		var ok bool
		err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM residence r JOIN person p ON p.id=r.person_id
 JOIN account a ON a.archive_id=p.archive_id WHERE a.id=? AND r.id=? AND (?='home' OR r.address<>''))`, owner, id, kind).Scan(&ok)
		return err == nil && ok
	}
	if kind != "asset" && kind != "story" {
		return false
	}
	var ok bool
	err := q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM "+kind+" WHERE owner_id=? AND id=?)", owner, id).Scan(&ok)
	return err == nil && ok
}

// Audience 预览与写入都重新计算受众，保存时同一事务核对版本、资料主人与完整名单。
func (d *DB) Audience(ctx context.Context, owner string, item audience.Selection, save bool) (audience.Selection, error) {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return item, err
	}
	defer tx.Rollback()
	if !owned(ctx, tx, owner, item.Kind, item.ID) || recycled(ctx, tx, item.Kind, item.ID) {
		return item, audience.ErrRule
	}
	g, err := graph(ctx, tx, owner)
	if err != nil {
		return item, err
	}
	ids, err := audience.Resolve(g.directory.Owner, item.Rule, g.active, g.links)
	if err != nil {
		return item, err
	}
	// 名单预览必须对应同一份地点资料和同一版上层授权，首次授权也要防止过期确认。
	var archive string
	if item.Kind == "home" || item.Kind == "address" {
		var profileRevision, homeRevision int
		err = tx.QueryRowContext(ctx, `SELECT p.archive_id,p.revision FROM residence r JOIN person p ON p.id=r.person_id WHERE r.id=?`, item.ID).Scan(&archive, &profileRevision)
		if err != nil {
			return item, err
		}
		if item.Kind == "address" {
			for _, r := range g.directory.Rules {
				if r.Kind == "home" && r.ID == item.ID {
					homeRevision = r.Revision
				}
			}
			ids = g.restrictAddress(item.ID, ids)
		}
		if save && (item.ProfileRevision != profileRevision || item.HomeRevision != homeRevision) {
			return item, audience.ErrRule
		}
		item.ProfileRevision, item.HomeRevision = profileRevision, homeRevision
	}
	revision := 0
	for _, r := range g.directory.Rules {
		if item.Kind == r.Kind && item.ID == r.ID {
			revision = r.Revision
		}
	}
	if save {
		if item.Revision != revision || !slices.Equal(item.Approved, ids) {
			return item, audience.ErrRule
		}
		rule, err := json.Marshal(item.Rule)
		if err != nil {
			return item, err
		}
		approved, err := json.Marshal(ids)
		if err != nil {
			return item, err
		}
		revision++
		_, err = tx.ExecContext(ctx, `INSERT INTO visibility VALUES(?,?,?,?,?,?)
   ON CONFLICT(kind,item_id) DO UPDATE SET revision=excluded.revision,rule=excluded.rule,approved=excluded.approved`, owner, item.Kind, item.ID, revision, string(rule), string(approved))
		if err != nil {
			return item, err
		}
		if item.Kind == "home" {
			if err := pruneAudience(ctx, tx, archive); err != nil {
				return item, err
			}
		}
	}
	item.Approved, item.Revision = ids, revision
	return item, tx.Commit()
}

// 精确地址的有效名单不能超过曾居地名单，撤回地点后重新开放也不能恢复旧门牌授权。
func (g accessGraph) restrictAddress(id string, ids []string) []string {
	for _, home := range g.directory.Rules {
		if home.Kind == "home" && home.ID == id {
			allowed, err := g.retained(home)
			if err != nil {
				return []string{}
			}
			return slices.DeleteFunc(ids, func(person string) bool { _, ok := slices.BinarySearch(allowed, person); return !ok })
		}
	}
	return []string{}
}

// 保留已批准且仍符合关系的成员。恢复后的登录状态单独验证。
func (g accessGraph) retained(r audience.Selection) ([]string, error) {
	current, err := audience.Resolve(g.directory.Owner, r.Rule, g.verified, g.links)
	if err != nil {
		return nil, err
	}
	if r.Kind == "address" {
		current = g.restrictAddress(r.ID, current)
	}
	return slices.DeleteFunc(current, func(id string) bool { _, ok := slices.BinarySearch(r.Approved, id); return !ok }), nil
}

// 与关系变更同一事务撤销失效授权，恢复关系也须再次预览批准。
func pruneAudience(ctx context.Context, tx *sql.Tx, archive string) error {
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version < 9 {
		return nil
	}
	var owner string
	err := tx.QueryRowContext(ctx, "SELECT owner_id FROM owner_binding JOIN account ON account.id=owner_id WHERE archive_id=?", archive).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	g, err := graph(ctx, tx, owner)
	if err != nil {
		return err
	}
	for _, r := range g.directory.Rules {
		ids, err := g.retained(r)
		if err != nil {
			return err
		}
		if slices.Equal(ids, r.Approved) {
			continue
		}
		data, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE visibility SET revision=revision+1,approved=? WHERE owner_id=? AND kind=? AND item_id=?", string(data), owner, r.Kind, r.ID); err != nil {
			return err
		}
	}
	return nil
}

func (g accessGraph) permits(viewer string, r audience.Selection) bool {
	if !slices.Contains(r.Approved, viewer) {
		return false
	}
	current, err := audience.Resolve(g.directory.Owner, r.Rule, g.verified, g.links)
	return err == nil && slices.Contains(current, viewer)
}

func (d *DB) view(ctx context.Context, viewer string) (Administrator, accessGraph, error) {
	a, err := d.Administrator(ctx)
	if err != nil || a == nil {
		return Administrator{}, accessGraph{}, ErrInvalid
	}
	g, err := graph(ctx, d.sql, a.ID)
	if err != nil || !slices.Contains(g.active, viewer) {
		return Administrator{}, accessGraph{}, audience.ErrRule
	}
	return *a, g, nil
}

// SharedAssetOwner 只在当前成员可查看此媒体时返回原件归属。
func (d *DB) SharedAssetOwner(ctx context.Context, viewer, id string) (string, error) {
	a, g, err := d.view(ctx, viewer)
	if err == nil {
		for _, r := range g.directory.Rules {
			if r.Kind == "asset" && r.ID == id && g.permits(viewer, r) && d.HasAsset(ctx, a.ID, id) {
				return a.ID, nil
			}
		}
	}
	return "", audience.ErrRule
}

// Shared 仅返回已授权的正文与独立可见的附件，排除人物索引、原件名称和未获准记录。
func (d *DB) Shared(ctx context.Context, viewer string) (story.Library, error) {
	out := story.Library{Stories: []story.Entry{}, Media: []story.Media{}}
	a, g, err := d.view(ctx, viewer)
	if err != nil {
		return out, err
	}
	lib, err := d.Stories(ctx, a.ArchiveID, a.ID)
	if err != nil {
		return out, err
	}
	homes, addresses := map[string]bool{}, map[string]bool{}
	allowed, stories := map[string]bool{}, map[string]bool{}
	for _, r := range g.directory.Rules {
		if g.permits(viewer, r) {
			if r.Kind == "asset" {
				allowed[r.ID] = true
			} else if r.Kind == "story" {
				stories[r.ID] = true
			} else if r.Kind == "home" {
				homes[r.ID] = true
			} else if r.Kind == "address" {
				addresses[r.ID] = true
			}
		}
	}
	// 只有地点、地址和照片各自获准，才返回对应字段。成员不接收人物编号。
	if len(homes) > 0 {
		rows, err := d.sql.QueryContext(ctx, `SELECT r.id,r.name,r.period,r.address,coalesce((SELECT id FROM visible_asset WHERE id=r.photo),'') FROM residence r JOIN person p ON p.id=r.person_id WHERE p.archive_id=? ORDER BY r.rowid`, a.ArchiveID)
		if err != nil {
			return out, err
		}
		defer rows.Close()
		for rows.Next() {
			var h person.Home
			if err := rows.Scan(&h.ID, &h.Name, &h.Period, &h.Address, &h.Photo); err != nil {
				return out, err
			}
			if !homes[h.ID] {
				continue
			}
			if !addresses[h.ID] {
				h.Address = ""
			}
			if !allowed[h.Photo] {
				h.Photo = ""
			}
			out.Homes = append(out.Homes, h)
		}
		if err := rows.Err(); err != nil {
			return out, err
		}
		if err := person.OrderHomes(out.Homes); err != nil {
			return out, err
		}
	}
	for _, m := range lib.Media {
		if allowed[m.ID] {
			m.Name = m.Format
			out.Media = append(out.Media, m)
		}
	}
	for _, e := range lib.Stories {
		if !stories[e.ID] {
			continue
		}
		e.Narrator, e.People = "", []string{}
		e.Assets = slices.DeleteFunc(e.Assets, func(id string) bool { return !allowed[id] })
		out.Stories = append(out.Stories, e)
	}
	return out, nil
}

// 预检使用归档中的核验映射验证引用，导入时没有任何有效成员登录材料。
func verifyAudience(ctx context.Context, db *sql.DB, owner string) error {
	g, err := graph(ctx, db, owner)
	if err != nil {
		return err
	}
	if err := branchHistory(ctx, db, &g.directory); err != nil {
		return err
	}
	var invalid bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT root,link FROM branch_scope EXCEPT SELECT root,link FROM branch_edges)").Scan(&invalid); err != nil || invalid {
		return ErrInvalid
	}
	if g.directory.Owner == "" {
		var n int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM viewer").Scan(&n); err != nil || n != 0 {
			return ErrInvalid
		}
		return nil
	}
	verified := []string{}
	for _, m := range g.directory.Members {
		if m.Person == g.directory.Owner {
			return ErrInvalid
		}
		verified = append(verified, m.Person)
	}
	for _, r := range g.directory.Rules {
		if !owned(ctx, db, owner, r.Kind, r.ID) {
			return ErrInvalid
		}
		if ids, err := g.retained(r); err != nil || !slices.Equal(ids, r.Approved) {
			return ErrInvalid
		}
		for _, id := range r.Approved {
			if !slices.Contains(verified, id) {
				return ErrInvalid
			}
		}
	}
	return nil
}
