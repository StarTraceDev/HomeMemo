// 一致性档案交换与校验。Consistent archive exchange and validation.

package auth

import (
	"context"
	"io"

	"github.com/StarTraceDev/HomeMemo/internal/backup"
	"github.com/StarTraceDev/HomeMemo/internal/database"
)

// Exchange 仅供归档写入器使用。每份载荷都须经过会话检查，失败时调用方必须放弃输出。
func (s *Service) Exchange(ctx context.Context, token, dest string, out backup.Writer) error {
	archive, err := s.Archive(ctx, token)
	if err != nil {
		return err
	}
	if out == nil {
		return database.ErrInvalid
	}
	verify := func() error {
		current, err := s.Archive(ctx, token)
		if err != nil {
			return err
		}
		if current != archive {
			return ErrLocked
		}
		return nil
	}
	err = s.db.Exchange(ctx, archive, dest, guarded{verify, out})
	if err != nil {
		return err
	}
	return verify()
}

// guarded 在写入每份载荷前复核会话，流式原件在开始读取前检查一次。
type guarded struct {
	verify func() error
	out    backup.Writer
}

func (g guarded) File(name string, data []byte) error {
	if err := g.verify(); err != nil {
		return err
	}
	return g.out.File(name, data)
}

func (g guarded) Stream(name string, size int64, r io.Reader) error {
	if err := g.verify(); err != nil {
		return err
	}
	return g.out.Stream(name, size, r)
}
