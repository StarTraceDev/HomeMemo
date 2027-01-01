// 人物档案的查询和编辑。Person lookup and editing.

package auth

import (
	"context"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
	"github.com/StarTraceDev/HomeMemo/internal/person"
)

// People 只向当前档案的有效管理员会话提供本机人物目录。
func (s *Service) People(ctx context.Context, token string) ([]person.Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, err := s.authorizedArchive(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.db.People(ctx, id)
}

// SavePerson 在同一临界区验证会话并提交，确保锁定返回后旧请求不能继续写入。
func (s *Service) SavePerson(ctx context.Context, token string, p person.Profile) (person.Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, err := s.authorizedArchive(ctx, token)
	if err != nil {
		return person.Profile{}, err
	}
	return s.db.SavePerson(ctx, id, p)
}

// Relationships 只向本档案的有效管理员会话返回人物关系。
func (s *Service) Relationships(ctx context.Context, token, focus string) ([]person.Relationship, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	archive, err := s.authorizedArchive(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.db.Relationships(ctx, archive, focus)
}

// SaveRelationship 在本次会话内登记或修订关系，双方均不由此获得访问权限。
func (s *Service) SaveRelationship(ctx context.Context, token string, r person.Relationship) (person.Relationship, error) {
	return s.ConfirmRelationship(ctx, token, r, nil)
}

// ConfirmRelationship 只在撤销清单与已确认内容一致时提交。
func (s *Service) ConfirmRelationship(ctx context.Context, token string, r person.Relationship, confirmed []audience.Loss) (person.Relationship, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	archive, err := s.authorizedArchive(ctx, token)
	if err != nil {
		return person.Relationship{}, err
	}
	return s.db.ConfirmRelationship(ctx, archive, r, confirmed)
}
