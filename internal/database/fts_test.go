//go:build sqlite_fts5

// 全文检索能力测试。Full-text indexing support tests.

package database

import "testing"

func TestEmbeddedFTS5(t *testing.T) {
	settings, _ := fixture(t)
	db, err := Open(t.Context(), writer(t, settings))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.sql.Exec("CREATE VIRTUAL TABLE temp.terms USING fts5(content); INSERT INTO terms(content) VALUES ('家人 老宅')"); err != nil {
		t.Fatal(err)
	}
	if scalar(t, db.sql, "SELECT count(*) FROM terms WHERE terms MATCH '老宅'") != "1" {
		t.Fatal("index lookup failed")
	}
}
