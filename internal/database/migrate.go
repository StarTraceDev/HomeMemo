// 数据库升级与回滚。Schema upgrades and rollback.

package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type reader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func checksum(script string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.ReplaceAll(script, "\r\n", "\n"))))
}

func validate(ctx context.Context, db reader, id string, scripts []string) (int, error) {
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, errors.Join(ErrInvalid, err)
	}
	if version > len(scripts) {
		return 0, ErrNewer
	}
	if version < 1 {
		return 0, ErrInvalid
	}
	rows, err := db.QueryContext(ctx, "SELECT version, checksum FROM schema_migrations ORDER BY version")
	if err != nil {
		return 0, errors.Join(ErrInvalid, err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var v int
		var sum string
		if err := rows.Scan(&v, &sum); err != nil {
			return 0, errors.Join(ErrInvalid, err)
		}
		n++
		if n > version || v != n || sum != checksum(scripts[n-1]) {
			return 0, ErrInvalid
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if n != version {
		return 0, ErrInvalid
	}
	var stored string
	if err := db.QueryRowContext(ctx, "SELECT id FROM archive WHERE singleton=1").Scan(&stored); err != nil || stored != id {
		return 0, errors.Join(ErrInvalid, err)
	}
	// 外键开关只约束后续写入，另查历史数据，任何坏引用都不允许继续。
	var table string
	if err := db.QueryRowContext(ctx, `SELECT "table" FROM pragma_foreign_key_check LIMIT 1`).Scan(&table); !errors.Is(err, sql.ErrNoRows) {
		return 0, errors.Join(ErrInvalid, err)
	}
	return version, nil
}

func apply(ctx context.Context, db *sql.DB, id string, scripts []string, current int) error {
	// 重建被外键引用的表时不能触发级联检查，否则删除旧表会误报违反外键。
	// 迁移期间暂时关闭外键执行，提交前由 validate 的 foreign_key_check 全量核对。
	if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil {
		return err
	}
	defer db.ExecContext(context.WithoutCancel(ctx), "PRAGMA foreign_keys=ON")
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// 整批脚本、执行记录和 user_version 同时提交。只执行编译进程序的 SQL。
	for i := current; i < len(scripts); i++ {
		version := i + 1
		if _, err := tx.ExecContext(ctx, scripts[i]); err != nil {
			return fmt.Errorf("migration %d: %w", version, err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations(version,checksum) VALUES(?,?)", version, checksum(scripts[i])); err != nil {
			return err
		}
		if version == 1 {
			if _, err := tx.ExecContext(ctx, "INSERT INTO archive(id,created_version) VALUES(?,1)", id); err != nil {
				return err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version=%d", len(scripts))); err != nil {
		return err
	}
	if _, err := validate(ctx, tx, id, scripts); err != nil {
		return err
	}
	return tx.Commit()
}
