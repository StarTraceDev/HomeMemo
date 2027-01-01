// 权限撤销与可见性检查。Access revocation and visibility checks.

package database

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"slices"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
)

// 在关系变更事务前后读取已保存的授权。分支范围收缩由迁移中的触发器完成。
func grants(ctx context.Context, tx *sql.Tx) (map[audience.Loss]bool, error) {
	out := map[audience.Loss]bool{}
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return nil, err
	}
	if version < 9 {
		return out, nil
	}
	rows, err := tx.QueryContext(ctx, "SELECT kind,item_id,approved FROM visibility")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var entry audience.Loss
		var raw string
		var ids []string
		if err := rows.Scan(&entry.Kind, &entry.ID, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &ids); err != nil {
			return nil, err
		}
		// 版本变化本身不能撤权，差集按成员和资料标识计算。
		for _, id := range ids {
			entry.Person = id
			out[entry] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if version < 10 {
		return out, nil
	}
	links, err := tx.QueryContext(ctx, "SELECT manager,link FROM branch_manager JOIN branch_scope USING(root)")
	if err != nil {
		return nil, err
	}
	defer links.Close()
	for links.Next() {
		entry := audience.Loss{Kind: "branch"}
		if err := links.Scan(&entry.Person, &entry.ID); err != nil {
			return nil, err
		}
		out[entry] = true
	}
	return out, links.Err()
}

func reviewLosses(ctx context.Context, tx *sql.Tx, before map[audience.Loss]bool, confirmed []audience.Loss) error {
	after, err := grants(ctx, tx)
	if err != nil {
		return err
	}
	lost := []audience.Loss{}
	for l := range before {
		if !after[l] {
			lost = append(lost, l)
		}
	}
	slices.SortFunc(lost, func(a, b audience.Loss) int {
		return cmp.Or(cmp.Compare(a.Person, b.Person), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID))
	})
	if !slices.Equal(lost, confirmed) {
		if len(lost) == 0 {
			return audience.ErrRule
		}
		return &audience.Review{Losses: lost}
	}
	return nil
}
