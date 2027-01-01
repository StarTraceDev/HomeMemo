// 资料受众与授权名单。Access lists and sharing rules.

package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/StarTraceDev/HomeMemo/internal/audience"
	"github.com/StarTraceDev/HomeMemo/internal/database"
	"github.com/StarTraceDev/HomeMemo/internal/story"
)

var loginPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,47}$`)

// BindOwner 一次核验内容主人身份。人物切换不能更改此绑定。
func (s *Service) BindOwner(ctx context.Context, token, id string, confirmed bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return err
	}
	if !confirmed {
		return audience.ErrRule
	}
	return s.db.BindOwner(ctx, s.accountID, id)
}

// VerifyMember 由管理员核实后为只读成员设置凭据。不能覆盖现有有效账号。
func (s *Service) VerifyMember(ctx context.Context, token, id, login, password, repeat string, confirmed bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return err
	}
	login = strings.ToLower(strings.TrimSpace(login))
	if !confirmed || !loginPattern.MatchString(login) {
		return audience.ErrRule
	}
	if password != repeat {
		return ErrMismatch
	}
	if n := utf8.RuneCountInString(password); n < 15 || n > 256 || !utf8.ValidString(password) || strings.TrimSpace(password) == "" {
		return ErrPassword
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	return s.db.VerifyMember(ctx, s.accountID, id, login, salt, derive(password, salt))
}

// UnlockMember 开启独立只读会话，失败限流与管理员入口共用。
func (s *Service) UnlockMember(ctx context.Context, login, password string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.now().Before(s.retryAt) {
		return "", ErrWait
	}
	id, salt, verifier, err := s.db.ViewerCredentials(ctx, strings.ToLower(strings.TrimSpace(login)))
	if err != nil || len(salt) != 16 || len(verifier) != 32 {
		salt = make([]byte, 16)
		verifier = make([]byte, 32)
		id = ""
	}
	if len(password) > 1024 || subtle.ConstantTimeCompare(derive(password, salt), verifier) != 1 || id == "" {
		s.failures++
		if s.failures >= 5 {
			s.failures = 0
			s.retryAt = s.now().Add(30 * time.Second)
		}
		return "", ErrDenied
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.pending = pendingCode{}
	s.token, s.accountID, s.viewer = randomID(32), "", id
	s.failures, s.retryAt = 0, time.Time{}
	return s.token, nil
}

// Audiences 返回内容主人的核验成员和逐项授权，不接受客户端指定身份。
func (s *Service) Audiences(ctx context.Context, token string) (audience.Directory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return audience.Directory{}, err
	}
	return s.db.Audiences(ctx, s.accountID)
}

// Audience 在会话锁内预览或确认资料的查看范围。
func (s *Service) Audience(ctx context.Context, token string, item audience.Selection, save bool) (audience.Selection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return audience.Selection{}, err
	}
	return s.db.Audience(ctx, s.accountID, item, save)
}

// Shared 按当前只读会话返回可见内容。
func (s *Service) Shared(ctx context.Context, token string) (story.Library, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.viewer == "" || s.token == "" || subtle.ConstantTimeCompare([]byte(s.token), []byte(token)) != 1 {
		return story.Library{}, ErrLocked
	}
	return s.db.Shared(ctx, s.viewer)
}

// MediaOwner 在媒体读取前后重新核验单个对象。此判断不授予修改、下载或导出权。
func (s *Service) MediaOwner(ctx context.Context, token, id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.viewer == "" {
		if _, err := s.authorizedArchive(ctx, token); err != nil {
			return "", err
		}
		return s.accountID, nil
	}
	if s.token == "" || subtle.ConstantTimeCompare([]byte(s.token), []byte(token)) != 1 {
		return "", ErrLocked
	}
	owner, err := s.db.SharedAssetOwner(ctx, s.viewer, id)
	if err != nil {
		return "", errors.Join(ErrDenied, err)
	}
	return owner, nil
}

// AssignBranch 仅允许管理员确认任免，分支管理员不能转授权限。
func (s *Service) AssignBranch(ctx context.Context, token, root, from, to string, confirmed bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return err
	}
	if !confirmed {
		return audience.ErrRule
	}
	return s.db.AssignBranch(ctx, s.accountID, root, from, to)
}

// BranchLinks 独立读取成员获准维护的关系，不开放人物目录。
func (s *Service) BranchLinks(ctx context.Context, token string) ([]audience.BranchLink, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.viewer == "" || s.token == "" || subtle.ConstantTimeCompare([]byte(s.token), []byte(token)) != 1 {
		return nil, ErrLocked
	}
	return s.db.BranchLinks(ctx, s.viewer)
}

// BranchDates 由会话提供操作者身份。
func (s *Service) BranchDates(ctx context.Context, token, root, id string, revision int, start, end string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.viewer == "" || s.token == "" || subtle.ConstantTimeCompare([]byte(s.token), []byte(token)) != 1 {
		return ErrLocked
	}
	return s.db.BranchDates(ctx, s.viewer, root, id, revision, start, end)
}

// Offers 以实际会话确认提名人和候选人。Use the authenticated session for both parties.
func (s *Service) Offers(ctx context.Context, token, id, action string, confirmed bool) ([]database.Offer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token == "" || subtle.ConstantTimeCompare([]byte(s.token), []byte(token)) != 1 {
		return nil, ErrLocked
	}
	if action != "list" {
		if !confirmed {
			return nil, audience.ErrRule
		}
		if err := s.db.ResolveOffer(ctx, s.accountID, s.viewer, id, action); err != nil {
			return nil, err
		}
	}
	return s.db.Offers(ctx, s.accountID, s.viewer)
}
