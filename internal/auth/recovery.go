// 管理员恢复码签发、验证与单次消费。Issue, confirm and redeem one-use administrator codes.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"strings"
	"time"
)

type pendingCode struct {
	salt, verifier []byte
	expires        time.Time
}

func (s *Service) rejectedCode(ctx context.Context, owner string) error {
	s.failures++
	if s.failures >= 5 {
		s.failures = 0
		s.retryAt = s.now().Add(30 * time.Second)
	}
	if err := s.db.RecoveryEvent(ctx, owner, "rejected"); err != nil {
		return err
	}
	return ErrDenied
}

func (s *Service) revoke() {
	s.pending = pendingCode{}
	s.token, s.accountID, s.viewer = "", "", ""
}

// Recovery 再次验证管理员密码，回填离线副本后才替换旧码。Require password re-entry and verify the saved copy before rotation.
func (s *Service) Recovery(ctx context.Context, token, action, value string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.authorizedArchive(ctx, token); err != nil {
		return "", err
	}
	if s.now().Before(s.retryAt) {
		return "", ErrWait
	}
	switch action {
	case "issue":
		a, err := s.db.Administrator(ctx)
		if err != nil {
			return "", err
		}
		if a == nil || a.ID != s.accountID || len(value) > 1024 || subtle.ConstantTimeCompare(derive(value, a.Salt), a.Verifier) != 1 {
			return "", s.rejectedCode(ctx, s.accountID)
		}
		code := rand.Text()
		salt := make([]byte, 16)
		rand.Read(salt)
		if err := s.db.RecoveryEvent(ctx, a.ID, "issued"); err != nil {
			return "", err
		}
		s.pending = pendingCode{salt, derive(code, salt), s.now().Add(10 * time.Minute)}
		return code, nil
	case "activate":
		p := s.pending
		if !s.now().Before(p.expires) || len(value) > 128 || subtle.ConstantTimeCompare(derive(strings.TrimSpace(value), p.salt), p.verifier) != 1 {
			return "", s.rejectedCode(ctx, s.accountID)
		}
		if err := s.db.ChangeRecovery(ctx, s.accountID, p.salt, p.verifier, nil); err != nil {
			return "", err
		}
		s.revoke()
		return "", nil
	}
	return "", ErrDenied
}

// Recover 使用成功后旧密码、恢复码和会话同时失效。A successful reset invalidates existing credentials and sessions.
func (s *Service) Recover(ctx context.Context, code, password, repeat string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.now().Before(s.retryAt) {
		return ErrWait
	}
	if err := ValidatePassword(password, repeat); err != nil {
		return err
	}
	a, err := s.db.Administrator(ctx)
	if err != nil {
		return err
	}
	if a == nil {
		return ErrDenied
	}
	salt, verifier, err := s.db.RecoveryVerifier(ctx, a.ID)
	if err != nil {
		return err
	}
	if len(code) > 128 || len(verifier) != 32 || subtle.ConstantTimeCompare(derive(strings.TrimSpace(code), salt), verifier) != 1 {
		return s.rejectedCode(ctx, a.ID)
	}
	next := make([]byte, 16)
	rand.Read(next)
	if err := s.db.ChangeRecovery(ctx, a.ID, next, derive(password, next), verifier); err != nil {
		return err
	}
	s.revoke()
	s.failures = 0
	return nil
}
