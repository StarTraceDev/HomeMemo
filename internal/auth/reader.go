// 只读阅读包导出。Offline reading copy export.

package auth

import (
	"context"
	"reflect"

	"github.com/StarTraceDev/HomeMemo/internal/reader"
)

func (s *Service) readingBook(ctx context.Context, token string, r reader.Request) (reader.Book, error) {
	archive, err := s.authorizedArchive(ctx, token)
	if err != nil {
		return reader.Book{}, err
	}
	lib, err := s.db.Stories(ctx, archive, s.accountID)
	if err != nil {
		return reader.Book{}, err
	}
	people, err := s.db.People(ctx, archive)
	if err != nil {
		return reader.Book{}, err
	}
	return reader.Select(r, lib, people)
}

// ExportReader 在锁外处理媒体，发布前重新检查会话、所选版本、人物及附件归属。
func (s *Service) ExportReader(ctx context.Context, token, dest string, r reader.Request) (string, error) {
	s.mu.Lock()
	book, err := s.readingBook(ctx, token, r)
	s.mu.Unlock()
	if err != nil {
		return "", err
	}
	target, err := s.db.ReadingDestination(dest)
	if err != nil {
		return "", err
	}
	files, err := reader.Stage(ctx, target, book, func(id string) ([]byte, error) {
		if data, ok := r.Audio[id]; ok {
			f, _, err := s.OpenRecording(ctx, token, id)
			if err != nil {
				return nil, err
			}
			if err := f.Close(); err != nil {
				return nil, err
			}
			return reader.WAV(data)
		}
		return s.PhotoPreview(ctx, token, id, true)
	})
	if err != nil {
		return "", err
	}
	defer files.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.readingBook(ctx, token, r)
	if err != nil {
		return "", err
	}
	if !reflect.DeepEqual(book, current) {
		return "", reader.ErrSelection
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return files.Publish()
}
