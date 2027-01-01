// 管理员恢复的事务和审计。Atomic credential changes and local recovery events.
package database

import (
	"context"
	"database/sql"
	"errors"
)

// RecoveryVerifier 仅读取验证材料。Never store or return plaintext codes.
func (d *DB) RecoveryVerifier(ctx context.Context, owner string) (salt, verifier []byte, err error) {
	err = d.sql.QueryRowContext(ctx, "SELECT salt,verifier FROM recovery WHERE owner_id=?", owner).Scan(&salt, &verifier)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, nil
	}
	return
}

// RecoveryEvent 不记录输入内容。Only record the account, event and time.
func (d *DB) RecoveryEvent(ctx context.Context, owner, action string) error {
	_, err := d.sql.ExecContext(ctx, "INSERT INTO recovery_event(owner_id,action) VALUES(?,?)", owner, action)
	return err
}

// ChangeRecovery 在同一事务消费一次性凭据、写入密码和审计。Consume the verified code and replace the password together.
func (d *DB) ChangeRecovery(ctx context.Context, owner string, salt, verifier, consume []byte) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	action := "activated"
	if consume == nil {
		_, err = tx.ExecContext(ctx, "INSERT INTO recovery VALUES(?,?,?) ON CONFLICT(owner_id) DO UPDATE SET salt=excluded.salt,verifier=excluded.verifier", owner, salt, verifier)
	} else {
		action = "used"
		var id string
		err = tx.QueryRowContext(ctx, "DELETE FROM recovery WHERE owner_id=? AND verifier=? RETURNING owner_id", owner, consume).Scan(&id)
		if err == nil {
			err = tx.QueryRowContext(ctx, "UPDATE account SET salt=?,verifier=? WHERE id=? AND role='admin' RETURNING id", salt, verifier, id).Scan(&id)
		}
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO recovery_event(owner_id,action) VALUES(?,?)", owner, action); err != nil {
		return err
	}
	return tx.Commit()
}
