//go:build production

// SQLite档案打开与完整性检查测试。SQLite archive startup and integrity checks tests.

package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/database"
)

func TestDatabaseMessageHidesPaths(t *testing.T) {
	seen := map[string]bool{}
	for _, err := range []error{database.ErrInvalid, database.ErrRemote, database.ErrNewer, errors.New("SQL failure")} {
		msg := databaseMessage(fmt.Errorf("/private/synthetic/data.sqlite: %w", err))
		if seen[msg] || strings.Contains(msg, "synthetic") || !strings.Contains(msg, "\n") {
			t.Fatalf("ambiguous or unsafe prompt %q", msg)
		}
		seen[msg] = true
	}
}
