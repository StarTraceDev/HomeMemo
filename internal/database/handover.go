// 支系接任必须由本人确认，不扩大原范围。Transfer only the reviewed branch scope to its verified nominee.
package database

import (
	"context"
	"database/sql"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
	"github.com/google/uuid"
)

// Offer 不包含资料内容的接任摘要。A nomination without private content.
type Offer struct {
	ID      string `json:"id"`
	Root    string `json:"root"`
	Nominee string `json:"nominee"`
	Count   int    `json:"count"`
}

func branchScope(ctx context.Context, tx *sql.Tx, root string) (string, error) {
	var scope string
	err := tx.QueryRowContext(ctx, `SELECT json_group_array(link ORDER BY link) FROM branch_scope
 JOIN branch_edges USING(root,link) WHERE root=?`, root).Scan(&scope)
	return scope, err
}

func nominate(ctx context.Context, tx *sql.Tx, actor, root, from, to string) error {
	scope, err := branchScope(ctx, tx, root)
	if err != nil {
		return err
	}
	id := uuid.NewString()
	if _, err := tx.ExecContext(ctx, "INSERT INTO nomination VALUES(?,?,?,?,?)", id, root, from, to, scope); err != nil {
		return audience.ErrRule
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO handover_event(id,action,actor,root) VALUES(?,'nominate',?,?)", id, actor, root); err != nil {
		return err
	}
	return tx.Commit()
}

// Offers 受邀者只可查看自己的提名，尚无权查看关系和资料。Expose no relationship details before acceptance.
func (d *DB) Offers(ctx context.Context, owner, viewer string) ([]Offer, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT n.id,n.root,n.nominee,json_array_length(n.scope)
 FROM nomination n WHERE n.nominee=? OR EXISTS(SELECT 1 FROM owner_binding WHERE owner_id=?) ORDER BY n.rowid`, viewer, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Offer{}
	for rows.Next() {
		var item Offer
		if err := rows.Scan(&item.ID, &item.Root, &item.Nominee, &item.Count); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ResolveOffer 审核时重新核对原任、范围及接任身份。Reject stale invitations without changing the current manager.
func (d *DB) ResolveOffer(ctx context.Context, owner, viewer, id, action string) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var root, previous, nominee, scope, issuer, account string
	err = tx.QueryRowContext(ctx, `SELECT n.root,n.previous,n.nominee,n.scope,b.person_id,b.owner_id
 FROM nomination n JOIN branch_manager m ON m.root=n.root AND m.manager=n.previous
 JOIN viewer_secret v ON v.person_id=n.nominee CROSS JOIN owner_binding b WHERE n.id=?`, id).Scan(&root, &previous, &nominee, &scope, &issuer, &account)
	if err != nil {
		return audience.ErrRule
	}
	actor := viewer
	switch action {
	case "cancel":
		if owner == account {
			actor = issuer
		} else if viewer != nominee {
			return audience.ErrRule
		}
	case "accept":
		if viewer != nominee {
			return audience.ErrRule
		}
		current, err := branchScope(ctx, tx, root)
		if err != nil || current != scope {
			return audience.ErrRule
		}
		if _, err := tx.ExecContext(ctx, "UPDATE branch_manager SET manager=? WHERE root=? AND manager=?", nominee, root, previous); err != nil {
			return err
		}
		if err := logBranch(ctx, tx, issuer, "assign", root, nominee); err != nil {
			return err
		}
	default:
		return audience.ErrRule
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM nomination WHERE id=?", id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO handover_event(id,action,actor,root) VALUES(?,?,?,?)", id, action, actor, root); err != nil {
		return err
	}
	return tx.Commit()
}
