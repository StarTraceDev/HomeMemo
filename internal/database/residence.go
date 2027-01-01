// 曾居地、房屋照片与地址。Residence history, photos and addresses.

package database

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/google/uuid"
	"github.com/mattn/go-sqlite3"
)

func readHomes(ctx context.Context, q reader, archive, focus string) (map[string][]person.Home, error) {
	rows, err := q.QueryContext(ctx, `SELECT r.person_id,r.id,r.name,r.period,r.address,r.photo
 FROM residence r JOIN person p ON p.id=r.person_id WHERE p.archive_id=? AND (?='' OR p.id=?) ORDER BY r.rowid`, archive, focus, focus)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]person.Home{}
	for rows.Next() {
		var id string
		var h person.Home
		if err := rows.Scan(&id, &h.ID, &h.Name, &h.Period, &h.Address, &h.Photo); err != nil {
			return nil, err
		}
		if uuid.Validate(h.ID) != nil || (h.Photo != "" && uuid.Validate(h.Photo) != nil) {
			return nil, ErrInvalid
		}
		out[id] = append(out[id], h)
	}
	for _, list := range out {
		if err := person.OrderHomes(list); err != nil {
			return nil, err
		}
	}
	return out, rows.Err()
}

// 与人物版本更新共用事务。省略字段保留旧记录，明确提交空数组才清空。
func saveHomes(ctx context.Context, tx *sql.Tx, archive string, p *person.Profile) error {
	if p.Homes == nil && p.Revision == 1 {
		return nil
	}
	data, err := readHomes(ctx, tx, archive, p.ID)
	if err != nil {
		return err
	}
	old := data[p.ID]
	if p.Homes == nil {
		p.Homes = old
		return nil
	}
	p.Homes = slices.Clone(p.Homes)
	if err := person.OrderHomes(p.Homes); err != nil {
		return err
	}
	if slices.Equal(old, p.Homes) {
		return nil
	}
	previous := map[string]person.Home{}
	for _, h := range old {
		previous[h.ID] = h
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM residence WHERE person_id=?", p.ID); err != nil {
		return err
	}
	for i, h := range p.Homes {
		if h.Photo != "" && uuid.Validate(h.Photo) != nil {
			return person.ErrFields
		}
		if h.ID == "" {
			h.ID = uuid.NewString()
			p.Homes[i] = h
		} else {
			prior, ok := previous[h.ID]
			if !ok {
				return person.ErrFields
			}
			delete(previous, h.ID)
			// 改地址不影响粗略地点。更换地点或年代后必须重新确认两份名单。
			if prior != h {
				both := prior.Name != h.Name || prior.Period != h.Period || prior.Photo != h.Photo
				if _, err := tx.ExecContext(ctx, `UPDATE visibility SET approved='[]',revision=revision+1
     WHERE item_id=? AND (kind='address' OR (kind='home' AND ?))`, h.ID, both); err != nil {
					return err
				}
				if h.Address == "" {
					if _, err := tx.ExecContext(ctx, "DELETE FROM visibility WHERE kind='address' AND item_id=?", h.ID); err != nil {
						return err
					}
				}
			}
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO residence(id,person_id,name,period,address,photo) VALUES(?,?,?,?,?,?)", h.ID, p.ID, h.Name, h.Period, h.Address, h.Photo); err != nil {
			var constraint sqlite3.Error
			if errors.As(err, &constraint) && constraint.ExtendedCode == sqlite3.ErrConstraintTrigger {
				return person.ErrFields
			}
			return err
		}
	}
	for id := range previous {
		if _, err := tx.ExecContext(ctx, "DELETE FROM visibility WHERE kind IN ('home','address') AND item_id=?", id); err != nil {
			return err
		}
	}
	return nil
}
