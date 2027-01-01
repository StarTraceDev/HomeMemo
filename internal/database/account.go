// 管理员账户与凭据。Administrator accounts and credentials.

package database

import (
	"context"
	"database/sql"
	"errors"
)

// Administrator 保存本机账号的验证材料，只供业务层使用，禁止传给前端。
type Administrator struct {
	ID, ArchiveID, Profile string
	Salt, Verifier         []byte
}

// Administrator 返回首位管理员。仅空库返回 nil, nil，查询错误不能触发初始化。
func (d *DB) Administrator(ctx context.Context) (*Administrator, error) {
	var a Administrator
	err := d.sql.QueryRowContext(ctx, `SELECT id,archive_id,profile,salt,verifier FROM account WHERE role='admin'`).
		Scan(&a.ID, &a.ArchiveID, &a.Profile, &a.Salt, &a.Verifier)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// AddAdministrator 从当前档案取得归属关系。已存在时返回 nil, nil，绝不覆盖旧凭据。
func (d *DB) AddAdministrator(ctx context.Context, a Administrator) (*Administrator, error) {
	// 跨调用的最终互斥由唯一键保证。只在密码计算结束后执行单条原子写入。
	err := d.sql.QueryRowContext(ctx, `INSERT INTO account(id,archive_id,role,profile,salt,verifier)
 SELECT ?,id,'admin',?,?,? FROM archive WHERE singleton=1
 ON CONFLICT(archive_id,role) DO NOTHING RETURNING archive_id`, a.ID, a.Profile, a.Salt, a.Verifier).Scan(&a.ArchiveID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// AdministratorArchive 仅当当前账号仍是档案管理员时返回对应的档案标识。
func (d *DB) AdministratorArchive(ctx context.Context, id string) (string, error) {
	var archive string
	err := d.sql.QueryRowContext(ctx, `SELECT archive_id FROM account WHERE id=? AND role='admin'`, id).Scan(&archive)
	if err != nil {
		return "", err
	}
	return archive, nil
}
