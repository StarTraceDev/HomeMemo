// 备份检查与恢复前验证测试。Backup inspection and restore validation tests.

package database

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
	"github.com/StarTraceDev/HomeMemo/internal/backup"
	"github.com/StarTraceDev/HomeMemo/internal/person"
)

func TestPreflight(t *testing.T) {
	ctx := t.Context()
	settings, _ := fixture(t)
	db, err := Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	archive := scalar(t, db.sql, "SELECT id FROM archive")
	owner := strings.Repeat("a", 32)
	if _, err := db.sql.Exec("insert into account(id,archive_id,role,profile,salt,verifier) values(?,?,'admin','argon2id-v19-m65536-t3-p1',randomblob(16),randomblob(32))", owner, archive); err != nil {
		t.Fatal(err)
	}
	p := &backup.Payload{Dir: t.TempDir(), Files: map[string]string{}}
	err = db.Exchange(ctx, archive, p.Dir, testWriter(func(name string, data []byte) error {
		if name == "SHA256SUMS" {
			return nil
		}
		path := filepath.Join(p.Dir, strings.ReplaceAll(name, "/", "-"))
		p.Files[name] = path
		return os.WriteFile(path, data, 0600)
	}))
	if err != nil {
		t.Fatal(err)
	}
	report, err := Preflight(ctx, p)
	if err != nil || report.Archive != archive || report.Account != owner {
		t.Fatal(report, err)
	}
	for _, tc := range []struct {
		name, old, new string
		want           error
	}{
		{"manifest.json", `"prefixLength":2`, `"prefixLength":3`, ErrInvalid},
		{"manifest.json", `"format":8`, `"format":100`, ErrNewer},
		{"records/account.json", archive, strings.Repeat("b", 32), ErrInvalid},
		{"records/account.json", "admin", "other", ErrInvalid},
		{"records/account.json", `"role"`, `"salt":"injected","role"`, ErrInvalid},
		{"records/person.json", "[]", "null", ErrInvalid},
	} {
		path := p.Files[tc.name]
		original, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		edited := strings.Replace(string(original), tc.old, tc.new, 1)
		if err := os.WriteFile(path, []byte(edited), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Preflight(ctx, p); !errors.Is(err, tc.want) {
			t.Fatal(tc.name, err)
		}
		if err := os.WriteFile(path, original, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if scalar(t, db.sql, "select id from account") != owner {
		t.Fatal("current archive changed")
	}
	// 依次还原旧清单，确认新版仍能完整预检格式 5、4、3。
	downgrade := func(format int, drop ...string) {
		t.Helper()
		raw, err := os.ReadFile(p.Files["manifest.json"])
		if err != nil {
			t.Fatal(err)
		}
		var manifest map[string]any
		if err := json.Unmarshal(raw, &manifest); err != nil {
			t.Fatal(err)
		}
		manifest["format"] = format
		if format == 6 {
			// 格式 6 不含视频扩展名，blob 记录也没有 duration_ms 字段。
			extensions := manifest["extensions"].(map[string]any)
			for _, name := range []string{"mp4", "mov", "m4v", "mkv", "webm", "avi"} {
				delete(extensions, name)
			}
			raw, err := os.ReadFile(p.Files["records/blob.json"])
			if err != nil {
				t.Fatal(err)
			}
			var rows []map[string]any
			if err := json.Unmarshal(raw, &rows); err != nil {
				t.Fatal(err)
			}
			for _, row := range rows {
				delete(row, "duration_ms")
			}
			blobData, err := json.Marshal(rows)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p.Files["records/blob.json"], blobData, 0600); err != nil {
				t.Fatal(err)
			}
			schema, err := recordSchema("blob", "digest,size,format,width,height")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p.Files["schema/blob.json"], schema, 0600); err != nil {
				t.Fatal(err)
			}
		}
		counts := manifest["counts"].(map[string]any)
		for _, table := range drop {
			delete(counts, table)
			delete(p.Files, "records/"+table+".json")
			delete(p.Files, "schema/"+table+".json")
		}
		data, err := json.Marshal(manifest)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p.Files["manifest.json"], data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Preflight(ctx, p); err != nil {
			t.Fatal("format", format, err)
		}
	}
	downgrade(7, "trash")
	downgrade(6)
	downgrade(5, "tag", "story_tag")
	downgrade(4, "tag", "story_tag", "residence")
	downgrade(3, "tag", "story_tag", "residence", "portrait")

}

func TestBranchAudit(t *testing.T) {
	ctx := t.Context()
	settings, _ := fixture(t)
	db, err := Open(ctx, writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	archive := scalar(t, db.sql, "SELECT id FROM archive")
	owner := strings.Repeat("b", 32)
	if _, err := db.sql.Exec("insert into account(id,archive_id,role,profile,salt,verifier) values(?,?,'admin','argon2id-v19-m65536-t3-p1',randomblob(16),randomblob(32))", owner, archive); err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for range 3 {
		p, err := db.SavePerson(ctx, archive, person.Profile{Name: "测试"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	if err := db.BindOwner(ctx, owner, ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := db.VerifyMember(ctx, owner, ids[1], "demo", make([]byte, 16), make([]byte, 32)); err != nil {
		t.Fatal(err)
	}
	link, err := db.SaveRelationship(ctx, archive, person.Relationship{FromID: ids[1], ToID: ids[2], Kind: "parent", Status: "confirmed"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AssignBranch(ctx, owner, ids[1], "", ids[1]); err != nil {
		t.Fatal(err)
	}
	// 在交接最后一步模拟写入失败。Fail the final audit write after the role update.
	if err := db.VerifyMember(ctx, owner, ids[2], "next", make([]byte, 16), make([]byte, 32)); err != nil {
		t.Fatal(err)
	}
	if err := db.AssignBranch(ctx, owner, ids[1], ids[1], ids[2]); err != nil {
		t.Fatal(err)
	}
	offer := scalar(t, db.sql, "SELECT id FROM nomination")
	if _, err := db.sql.Exec("CREATE TRIGGER fail_accept BEFORE INSERT ON handover_event WHEN NEW.action='accept' BEGIN SELECT RAISE(ABORT,'test'); END;"); err != nil {
		t.Fatal(err)
	}
	unchanged := func() {
		t.Helper()
		if scalar(t, db.sql, "SELECT manager FROM branch_manager") != ids[1] ||
			scalar(t, db.sql, "SELECT id FROM nomination") != offer ||
			scalar(t, db.sql, "SELECT count(*) FROM branch_event") != "1" ||
			scalar(t, db.sql, "SELECT count(*) FROM handover_event") != "1" {
			t.Fatal("failed handover changed authority, nomination or audit")
		}
	}
	if err := db.ResolveOffer(ctx, "", ids[2], offer, "accept"); err == nil || !strings.Contains(err.Error(), "test") {
		t.Fatal("audit failure not reached", err)
	}
	unchanged()
	if _, err := db.sql.Exec("DROP TRIGGER fail_accept"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.sql.Exec("CREATE TRIGGER fail_event BEFORE INSERT ON branch_event BEGIN SELECT RAISE(ABORT,'test'); END;"); err != nil {
		t.Fatal(err)
	}
	if db.BranchDates(ctx, ids[1], ids[1], link.ID, 1, "1990", "") == nil || scalar(t, db.sql, "SELECT revision FROM relationship") != "1" {
		t.Fatal("missing rollback")
	}
	link.Status = "uncertain"
	_, err = db.SaveRelationship(ctx, archive, link)
	var review *audience.Review
	if !errors.As(err, &review) || len(review.Losses) != 1 || review.Losses[0].Person != ids[1] || review.Losses[0].Kind != "branch" {
		t.Fatal(err)
	}
	link, err = db.ConfirmRelationship(ctx, archive, link, review.Losses)
	if err != nil {
		t.Fatal(err)
	}
	link.Status = "confirmed"
	if _, err := db.SaveRelationship(ctx, archive, link); err != nil {
		t.Fatal(err)
	}
	if n := scalar(t, db.sql, "SELECT count(*) FROM branch_scope"); n != "0" {
		t.Fatal("scope restored")
	}
	// 恢复关系不会恢复原授权。Reconfirming the link cannot revive an obsolete offer.
	if _, err := db.sql.Exec("DROP TRIGGER fail_event"); err != nil {
		t.Fatal(err)
	}
	if err := db.ResolveOffer(ctx, "", ids[2], offer, "accept"); !errors.Is(err, audience.ErrRule) {
		t.Fatal("stale scope accepted", err)
	}
	unchanged()
	if err := db.ResolveOffer(ctx, "", ids[2], offer, "cancel"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.sql.Exec("UPDATE branch_event SET created_at='edited'"); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(verifyAudience(ctx, db.sql, owner), ErrInvalid) {
		t.Fatal("changed audit accepted")
	}
}
