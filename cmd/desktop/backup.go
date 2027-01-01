// 加密归档导出。Encrypted archive export.

package main

import (
	"context"
	"errors"
	"time"

	"github.com/StarTraceDev/HomeMemo/internal/backup"
	"github.com/StarTraceDev/HomeMemo/internal/database"
)

// ExportBackup 只接受用户确认的单个 age 收件人和原生选择的目录。
func (a *Access) ExportBackup(token, key string, confirmed bool) Reply {
	if !a.backupMu.TryLock() {
		return Reply{Code: "backupBusy"}
	}
	defer a.backupMu.Unlock()
	a.mu.RLock()
	s, pick := a.service, a.pickBackup
	a.mu.RUnlock()
	if s == nil || pick == nil {
		return Reply{Code: "unavailable"}
	}
	if _, err := s.Archive(context.Background(), token); err != nil {
		return failure(err)
	}
	if !confirmed {
		return Reply{Code: "backupConfirm"}
	}
	recipient, err := backup.Recipient(key)
	if err != nil {
		return Reply{Code: "backupKey"}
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
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	name, err := s.ExportBackup(ctx, token, dest, recipient)
	return backupResult(name, err)
}

func backupResult(name string, err error) Reply {
	switch {
	case errors.Is(err, backup.ErrSeparate):
		return Reply{Code: "backupSeparate"}
	case errors.Is(err, backup.ErrPhrase):
		return Reply{Code: "backupPhraseError"}
	case errors.Is(err, database.ErrArchiveTarget):
		return Reply{Code: "readerDestination"}
	case errors.Is(err, database.ErrExchangeBusy):
		return Reply{Code: "backupBusy"}
	case err != nil:
		return failure(err)
	}
	return Reply{Code: "ok", BackupFolder: name}
}

// CreateBackupKey 选择独立的密钥存放位置，私钥始终留在本机加密文件内。
func (a *Access) CreateBackupKey(token, phrase, repeat string) Reply {
	if !a.backupMu.TryLock() {
		return Reply{Code: "backupBusy"}
	}
	defer a.backupMu.Unlock()
	a.mu.RLock()
	s, pick := a.service, a.pickKey
	a.mu.RUnlock()
	if s == nil || pick == nil {
		return Reply{Code: "unavailable"}
	}
	if _, err := s.Archive(context.Background(), token); err != nil {
		return failure(err)
	}
	if phrase != repeat {
		return Reply{Code: "mismatch"}
	}
	if !backup.ValidPhrase(phrase) {
		return Reply{Code: "backupPhraseError"}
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
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	folder, key, err := s.CreateBackupKey(ctx, token, dest, phrase)
	r := backupResult(folder, err)
	r.PublicKey = key
	return r
}
