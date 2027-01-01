// 备份检查与恢复前验证。Backup inspection and restore validation.

package database

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"

	"github.com/StarTraceDev/HomeMemo/internal/backup"
	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/migrations"
	"github.com/google/uuid"
)

// Inspection 仅包含预检通过后的标识与计数，不携带凭据、人物或原件。
type Inspection struct {
	Archive string         `json:"archive"`
	Account string         `json:"-"`
	Counts  map[string]int `json:"counts"`
	Hash    string         `json:"hash"`
}

// Preflight 在隔离内存库使用受信任的本机迁移和约束重建记录，绝不执行包内 SQL。
func Preflight(ctx context.Context, p *backup.Payload) (Inspection, error) {
	db, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	if err != nil {
		return Inspection{}, err
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	return inspect(ctx, p, db)
}

func inspect(ctx context.Context, p *backup.Payload, db *sql.DB) (Inspection, error) {
	var m struct {
		Archive, Snapshot string
		Format, BatchSize int
		Counts            map[string]int
	}
	raw, err := os.ReadFile(p.Files["manifest.json"])
	if err != nil || json.Unmarshal(raw, &m) != nil {
		return Inspection{}, ErrInvalid
	}
	if m.Format > currentFormat {
		return Inspection{}, ErrNewer
	}
	_, err = hex.DecodeString(m.Archive)
	if err != nil || len(m.Archive) != 32 || uuid.Validate(m.Snapshot) != nil || m.Format < 1 || m.BatchSize != batchSize || len(m.Counts) != len(recordTables(m.Format)) || m.Counts["archive"] != 1 || m.Counts["account"] != 1 {
		return Inspection{}, ErrInvalid
	}
	expected, err := exchangeManifest(m.Archive, m.Snapshot, m.Format, m.Counts)
	if err != nil || !bytes.Equal(expected, raw) {
		return Inspection{}, ErrInvalid
	}
	if err := apply(ctx, db, m.Archive, migrations.SQL(), 0); err != nil {
		return Inspection{}, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Inspection{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM archive"); err != nil {
		return Inspection{}, err
	}
	for _, e := range recordTables(m.Format) {
		n, ok := m.Counts[e.table]
		if !ok || n < 0 || n > batchSize*len(p.Files) {
			return Inspection{}, ErrInvalid
		}
		for part := 0; part == 0 || n > 0; part++ {
			name := "records/" + e.table + ".json"
			if part > 0 {
				name = fmt.Sprintf("records/%s-%06d.json", e.table, part)
			}
			if err := loadBatch(ctx, tx, p.Files[name], e.table, e.columns, min(batchSize, n)); err != nil {
				return Inspection{}, fmt.Errorf("%s: %w", name, errors.Join(ErrInvalid, err))
			}
			n -= batchSize
		}
	}
	if _, err := validate(ctx, tx, m.Archive, migrations.SQL()); err != nil {
		return Inspection{}, err
	}
	if err := tx.Commit(); err != nil {
		return Inspection{}, err
	}
	var owner string
	if err := db.QueryRowContext(ctx, "SELECT id FROM account WHERE role='admin' AND archive_id=?", m.Archive).Scan(&owner); err != nil {
		return Inspection{}, ErrInvalid
	}
	if _, err := hex.DecodeString(owner); err != nil {
		return Inspection{}, ErrInvalid
	}
	if _, err := readHomes(ctx, db, m.Archive, ""); err != nil {
		return Inspection{}, ErrInvalid
	}
	if err := verifyAudience(ctx, db, owner); err != nil {
		return Inspection{}, err
	}
	if err := verifyReferences(ctx, db); err != nil {
		return Inspection{}, err
	}
	// 按同一格式再次生成清单，以发现额外分卷、字段强制转换和缺失的原件。
	seen := map[string]bool{"manifest.json": true, "README.txt": true}
	if p.Files["README.txt"] == "" {
		return Inspection{}, ErrInvalid
	}
	check := func(name string, expected []byte) error {
		actual, err := os.ReadFile(p.Files[name])
		if err != nil || !bytes.Equal(actual, expected) {
			return fmt.Errorf("%s: %w", name, ErrInvalid)
		}
		seen[name] = true
		return nil
	}
	counts, err := records(ctx, db, m.Format, check)
	if err != nil {
		return Inspection{}, err
	}
	if !reflect.DeepEqual(m.Counts, counts) {
		return Inspection{}, ErrInvalid
	}
	if err := browse(ctx, db, check); err != nil {
		return Inspection{}, err
	}
	rows, err := db.QueryContext(ctx, "SELECT digest,format,size FROM blob")
	if err != nil {
		return Inspection{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var o original
		if err := rows.Scan(&o.digest, &o.format, &o.size); err != nil {
			return Inspection{}, err
		}
		if err := checkFile(p.Files[o.path()], o); err != nil {
			return Inspection{}, fmt.Errorf("%s: %w", o.path(), err)
		}
		seen[o.path()] = true
	}
	if err := rows.Err(); err != nil {
		return Inspection{}, err
	}
	if len(seen) != len(p.Files) {
		return Inspection{}, ErrInvalid
	}
	return Inspection{Archive: m.Archive, Account: owner, Counts: counts, Hash: p.CipherHash}, nil
}

func checkFile(path string, o original) error {
	if o.size <= 0 || o.size > maxOriginal(o.format) {
		return ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return ErrInvalid
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, o.size+1))
	if err != nil || n != o.size || hex.EncodeToString(h.Sum(nil)) != o.digest {
		return ErrInvalid
	}
	return nil
}

func loadBatch(ctx context.Context, tx *sql.Tx, path, table, columns string, n int) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ErrInvalid
	}
	var batch []map[string]json.RawMessage
	if json.Unmarshal(raw, &batch) != nil || batch == nil || len(batch) != n {
		return ErrInvalid
	}
	keys := strings.Split(columns, ",")
	args := strings.Repeat("?,", len(keys)-1) + "?"
	if table == "account" {
		// 隔离库没有可登录的旧身份。安装前必须使用新的管理员口令替换占位值。
		columns += ",profile,salt,verifier"
		args += ",'argon2id-v19-m65536-t3-p1',randomblob(16),randomblob(32)"
	}
	// table 与 columns 只取自代码中的实体白名单。
	stmt, err := tx.PrepareContext(ctx, "INSERT INTO "+table+"("+columns+") VALUES("+args+")")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, row := range batch {
		if len(row) != len(keys) {
			return ErrInvalid
		}
		values := make([]any, len(keys))
		for i, key := range keys {
			v, ok := row[key]
			if !ok {
				return ErrInvalid
			}
			if string(v) == "null" {
				continue
			}
			switch key {
			case "occurred", "birth", "death", "started", "ended":
				var d person.Date
				if json.Unmarshal(v, &d) != nil {
					return ErrInvalid
				}
				parsed, err := person.ParseDate(d.Original)
				if err != nil || parsed != d {
					return ErrInvalid
				}
				values[i] = string(v)
			case "rule":
				values[i] = string(v)
			case "aliases", "approved":
				var aliases []string
				if json.Unmarshal(v, &aliases) != nil {
					return ErrInvalid
				}
				values[i] = string(v)
			case "revision", "position", "created_version", "size", "width", "height", "duration_ms", "deleted_at":
				var num int64
				if json.Unmarshal(v, &num) != nil {
					return ErrInvalid
				}
				values[i] = num
			default:
				var text string
				if json.Unmarshal(v, &text) != nil || strings.ContainsRune(text, 0) {
					return ErrInvalid
				}
				values[i] = text
			}
		}
		if _, err := stmt.ExecContext(ctx, values...); err != nil {
			return err
		}
	}
	return nil
}

func verifyReferences(ctx context.Context, db *sql.DB) error {
	for _, query := range []string{
		`SELECT 1 FROM story s LEFT JOIN story_revision r ON r.story_id=s.id GROUP BY s.id HAVING count(r.revision)<>s.revision OR max(r.revision)<>s.revision LIMIT 1`,
		`SELECT 1 FROM story_asset GROUP BY story_id,revision HAVING max(position)+1<>count(*) LIMIT 1`,
		`SELECT 1 FROM story_person GROUP BY story_id,revision HAVING max(position)+1<>count(*) LIMIT 1`,
		`WITH RECURSIVE links(a,b) AS (SELECT from_id,to_id FROM relationship WHERE is_parent UNION SELECT a,to_id FROM links JOIN relationship ON b=from_id WHERE is_parent) SELECT 1 FROM links WHERE a=b LIMIT 1`,
	} {
		var bad int
		if err := db.QueryRowContext(ctx, query).Scan(&bad); !errors.Is(err, sql.ErrNoRows) {
			return errors.Join(err, ErrInvalid)
		}
	}
	return nil
}
