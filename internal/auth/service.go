// 账户验证和会话生命周期。Authentication and session lifetime.

// Package auth 管理单机档案的管理员身份及仅在本次运行有效的会话。
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/StarTraceDev/HomeMemo/internal/database"
	"golang.org/x/crypto/argon2"
)

var (
	// ErrPassword 表示新密码为空白、长度超限或编码无效。
	ErrPassword = errors.New("invalid password")
	// ErrMismatch 表示确认密码不一致。
	ErrMismatch = errors.New("password mismatch")
	// ErrExists 表示档案已初始化。
	ErrExists = errors.New("administrator exists")
	// ErrDenied 表示身份验证失败。
	ErrDenied = errors.New("authentication failed")
	// ErrWait 表示连续失败后的本机冷却期尚未结束。
	ErrWait = errors.New("try again later")
	// ErrLocked 表示会话缺失或失效。
	ErrLocked = errors.New("archive locked")
)

// 只执行本版本已知的参数组合，避免从磁盘读取任意计算成本。
const profile = "argon2id-v19-m65536-t3-p1"

func derive(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 3, 64*1024, 1, 32)
}

func randomID(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Service 对应一个独占打开的档案。串行验证限制内存峰值，锁定与读取在同一把锁内完成。
type Service struct {
	pending                  pendingCode
	mu                       sync.Mutex
	db                       *database.DB
	now                      func() time.Time
	failures                 int
	retryAt                  time.Time
	token, accountID, viewer string
}

// New 为已打开的本机档案建立锁定状态，不恢复上次运行的会话。
func New(db *database.DB) *Service { return &Service{db: db, now: time.Now} }

// Initialized 只返回是否已设置管理员，不向未登录者披露档案标识。
func (s *Service) Initialized(ctx context.Context) (bool, error) {
	a, err := s.db.Administrator(ctx)
	return a != nil, err
}

func (s *Service) issue(a *database.Administrator) string {
	s.pending = pendingCode{}
	s.token = randomID(32)
	s.accountID = a.ID
	s.viewer = ""
	s.failures = 0
	s.retryAt = time.Time{}
	return s.token
}

// Create 仅在首次设置时接受 15 至 256 个 Unicode 码点，保留密码中的空格。
func (s *Service) Create(ctx context.Context, password, confirmation string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if exists, err := s.Initialized(ctx); err != nil {
		return "", err
	} else if exists {
		return "", ErrExists
	}
	if err := ValidatePassword(password, confirmation); err != nil {
		return "", err
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	a, err := s.db.AddAdministrator(ctx, database.Administrator{
		ID: randomID(16), Profile: profile, Salt: salt, Verifier: derive(password, salt),
	})
	if err != nil {
		return "", err
	}
	if a == nil {
		return "", ErrExists
	}
	return s.issue(a), nil
}

// Unlock 校验密码并更换会话。连续五次失败后本次进程暂停验证 30 秒。
func (s *Service) Unlock(ctx context.Context, password string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.now().Before(s.retryAt) {
		return "", ErrWait
	}
	a, err := s.db.Administrator(ctx)
	if err != nil {
		return "", err
	}
	if a == nil {
		return "", ErrDenied
	}
	if a.Profile != profile || len(a.Salt) != 16 || len(a.Verifier) != 32 {
		return "", database.ErrInvalid
	}
	if len(password) > 1024 || subtle.ConstantTimeCompare(derive(password, a.Salt), a.Verifier) != 1 {
		s.failures++
		if s.failures >= 5 {
			s.retryAt = s.now().Add(30 * time.Second)
			s.failures = 0
		}
		return "", ErrDenied
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return s.issue(a), nil
}

// Lock 立即撤销当前桌面会话，重复调用安全。
func (s *Service) Lock() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revoke()
}

// Archive 仅向当前会话返回档案标识，拒绝空值、旧会话和其他档案的凭据。
func (s *Service) Archive(ctx context.Context, token string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.authorizedArchive(ctx, token)
}

// 调用方持有 mu 直到读写完成，不能在验证和实际操作之间切换会话。
func (s *Service) authorizedArchive(ctx context.Context, token string) (string, error) {
	if s.viewer != "" || s.token == "" || subtle.ConstantTimeCompare([]byte(s.token), []byte(token)) != 1 {
		return "", ErrLocked
	}
	return s.db.AdministratorArchive(ctx, s.accountID)
}

// ValidatePassword 允许初始化入口在创建目录之前核对管理员密码。
func ValidatePassword(password, confirmation string) error {
	if len(password) > 1024 || !utf8.ValidString(password) || strings.TrimSpace(password) == "" {
		return ErrPassword
	}
	if n := utf8.RuneCountInString(password); n < 15 || n > 256 {
		return ErrPassword
	}
	if password != confirmation {
		return ErrMismatch
	}
	return nil
}
