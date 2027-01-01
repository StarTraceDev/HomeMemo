// 只读阅读包导出。Offline reading copy export.

package main

import (
	"context"
	"errors"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/reader"
)

// ExportReader 只接受内容选择。导出位置必须经原生目录选择器确认。
func (a *Access) ExportReader(token string, r reader.Request) Reply {
	if !a.importMu.TryLock() {
		return Reply{Code: "importBusy"}
	}
	defer a.importMu.Unlock()
	a.mu.RLock()
	s, pick := a.service, a.pickReader
	a.mu.RUnlock()
	if s == nil || pick == nil {
		return Reply{Code: "unavailable"}
	}
	if _, err := s.Archive(context.Background(), token); err != nil {
		return failure(err)
	}
	if !r.Confirmed || len(r.Stories) == 0 {
		return Reply{Code: "readerSelection"}
	}
	dest, err := pick()
	if err != nil {
		return failure(err)
	}
	if dest == "" {
		return Reply{Code: "cancelled"}
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.service != s {
		return Reply{Code: "locked"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	name, err := s.ExportReader(ctx, token, dest, r)
	switch {
	case errors.Is(err, reader.ErrSelection):
		return Reply{Code: "readerSelection"}
	case errors.Is(err, database.ErrArchiveTarget):
		return Reply{Code: "readerDestination"}
	case err != nil:
		return failure(err)
	}
	return Reply{Code: "ok", ReaderFolder: name}
}
