package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/google/uuid"
)

// People 返回指定档案的人物，新建记录排在前面。同名人物按 ID 分开读取。
func (d *DB) People(ctx context.Context, archive string) ([]person.Profile, error) {
	rows, err := d.sql.QueryContext(ctx, `
 SELECT p.id,p.revision,p.name,p.aliases,
        coalesce(json_extract(p.birth,'$.original'),''),coalesce(json_extract(p.death,'$.original'),''),
        coalesce(b.name,''),coalesce(e.name,''),p.bio,p.notes
 FROM person p
 LEFT JOIN person_place b ON b.person_id=p.id AND b.kind='birth'
 LEFT JOIN person_place e ON e.person_id=p.id AND e.kind='death'
 WHERE p.archive_id=? ORDER BY p.rowid DESC`, archive)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	people := []person.Profile{}
	for rows.Next() {
		var p person.Profile
		var aliases string
		if err := rows.Scan(&p.ID, &p.Revision, &p.Name, &aliases, &p.Birth, &p.Death, &p.BirthPlace, &p.DeathPlace, &p.Bio, &p.Notes); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(aliases), &p.Aliases); err != nil {
			return nil, err
		}
		people = append(people, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return people, nil
}

func dateValue(d person.Date) (sql.NullString, error) {
	if d.Precision == "unknown" {
		return sql.NullString{}, nil
	}
	data, err := json.Marshal(d)
	return sql.NullString{String: string(data), Valid: err == nil}, err
}

// SavePerson 原子写入人物与生卒地点。编辑必须携带读取时的版本，不能在更新失败时改为新建。
func (d *DB) SavePerson(ctx context.Context, archive string, p person.Profile) (person.Profile, error) {
	var empty person.Profile
	birth, death, err := p.Normalize()
	if err != nil {
		return empty, err
	}
	aliases, err := json.Marshal(p.Aliases)
	if err != nil {
		return empty, err
	}
	b, err := dateValue(birth)
	if err != nil {
		return empty, err
	}
	e, err := dateValue(death)
	if err != nil {
		return empty, err
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()
	if p.ID == "" && p.Revision == 0 {
		p.ID = uuid.NewString()
		p.Revision = 1
		_, err = tx.ExecContext(ctx, `INSERT INTO person(id,archive_id,name,aliases,birth,death,bio,notes)
   VALUES(?,?,?,?,?,?,?,?)`, p.ID, archive, p.Name, string(aliases), b, e, p.Bio, p.Notes)
	} else {
		err = tx.QueryRowContext(ctx, `UPDATE person SET name=?,aliases=?,birth=?,death=?,bio=?,notes=?,
   revision=revision+1,updated_at=CURRENT_TIMESTAMP WHERE archive_id=? AND id=? AND revision=?
   RETURNING revision`, p.Name, string(aliases), b, e, p.Bio, p.Notes, archive, p.ID, p.Revision).Scan(&p.Revision)
		if errors.Is(err, sql.ErrNoRows) {
			return empty, person.ErrConflict
		}
	}
	if err != nil {
		return empty, err
	}
	if err := savePlace(ctx, tx, p.ID, "birth", p.BirthPlace); err != nil {
		return empty, err
	}
	if err := savePlace(ctx, tx, p.ID, "death", p.DeathPlace); err != nil {
		return empty, err
	}
	if err := tx.Commit(); err != nil {
		return empty, err
	}
	return p, nil
}

func savePlace(ctx context.Context, tx *sql.Tx, id, kind, name string) error {
	if name == "" {
		_, err := tx.ExecContext(ctx, "DELETE FROM person_place WHERE person_id=? AND kind=?", id, kind)
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO person_place(id,person_id,kind,name) VALUES(?,?,?,?)
  ON CONFLICT(person_id,kind) DO UPDATE SET name=excluded.name`, uuid.NewString(), id, kind, name)
	return err
}
