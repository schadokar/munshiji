// Package auth covers first-run setup, logins, sessions and passwords (D-021, D-022, D-054).
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/schadokar/munshiji/internal/models"
)

var (
	ErrBadCredentials  = errors.New("wrong username or password")
	ErrTooManyAttempts = errors.New("too many failed attempts, try again in a minute")
	ErrUnauthenticated = errors.New("not signed in")
)

const (
	sessionIdle   = 7 * 24 * time.Hour // C-3
	touchInterval = time.Minute        // last_seen_at is written at most this often
)

// SetupData is everything first-run setup writes in one transaction.
type SetupData struct {
	Market, BaseCurrency string
	Owner                models.Login
	Categories           []models.Category
	Tags                 []string
	Now                  time.Time
}

type SetupStore interface {
	IsSetUp(ctx context.Context) (bool, error)
	// Setup returns ErrConflict if the household row already exists.
	Setup(ctx context.Context, d SetupData) error
}

type LoginStore interface {
	CreateLogin(ctx context.Context, l models.Login) error // ErrConflict on a duplicate username
	LoginByUsername(ctx context.Context, username string) (models.Login, error)
	LoginByID(ctx context.Context, id models.ID) (models.Login, error)
	// ChangePassword sets the hash and revokes the login's sessions except keepTokenHash ("" = none kept).
	ChangePassword(ctx context.Context, id models.ID, hash string, now time.Time, keepTokenHash string) error
	DeleteLogin(ctx context.Context, id models.ID) error // its sessions go too
	// ListLogins returns every login, owner first, with the last time any of its sessions was seen (zero if never).
	ListLogins(ctx context.Context) ([]LoginInfo, error)
}

// LoginInfo is a login with its latest session activity.
type LoginInfo struct {
	models.Login
	LastSeen time.Time
}

type SessionStore interface {
	CreateSession(ctx context.Context, s models.Session) error
	Session(ctx context.Context, tokenHash string) (models.Session, error)
	TouchSession(ctx context.Context, tokenHash string, now time.Time) error
	DeleteSession(ctx context.Context, tokenHash string) error
	// RevokeOthers ends the login's sessions except keepTokenHash.
	RevokeOthers(ctx context.Context, loginID models.ID, keepTokenHash string) error
	DeleteAllSessions(ctx context.Context) error
	CountSessions(ctx context.Context, loginID models.ID) (int, error)
}

type Store interface {
	SetupStore
	LoginStore
	SessionStore
}

type PackProvider interface{ Pack() models.Pack }

type CatalogueImporter interface {
	Import(ctx context.Context) error
}

type Service struct {
	store   Store
	clock   models.Clock
	pack    PackProvider
	cat     CatalogueImporter
	limiter *limiter

	dummyOnce sync.Once
	dummyHash string
}

func New(store Store, clock models.Clock, pack PackProvider, cat CatalogueImporter) *Service {
	return &Service{store: store, clock: clock, pack: pack, cat: cat, limiter: newLimiter(clock)}
}

func (s *Service) IsSetUp(ctx context.Context) (bool, error) { return s.store.IsSetUp(ctx) }

// Setup runs once: household row, owner login and seed categories in one transaction,
// then the catalogue import (its own transaction; startup retries it if it fails).
func (s *Service) Setup(ctx context.Context, username, password string) (models.Login, error) {
	owner, err := s.newLogin(username, password, true)
	if err != nil {
		return models.Login{}, err
	}
	p := s.pack.Pack()
	err = s.store.Setup(ctx, SetupData{Market: p.Market, BaseCurrency: string(p.BaseCurrency), Owner: owner, Categories: p.Categories, Tags: p.Tags, Now: owner.CreatedAt})
	if err != nil {
		return models.Login{}, err
	}
	if err := s.cat.Import(ctx); err != nil {
		return owner, fmt.Errorf("setup done, catalogue import failed: %w", err)
	}
	return owner, nil
}

func (s *Service) newLogin(username, password string, owner bool) (models.Login, error) {
	u, err := normalizeUsername(username)
	if err != nil {
		return models.Login{}, err
	}
	if err := checkPassword(password); err != nil {
		return models.Login{}, err
	}
	h, err := hashPassword(password)
	if err != nil {
		return models.Login{}, err
	}
	return models.Login{ID: models.NewID(), Username: u, PasswordHash: h, IsOwner: owner, CreatedAt: s.clock.Now()}, nil
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Login checks the password and returns a new session token (shown to the caller once).
func (s *Service) Login(ctx context.Context, username, password string) (string, models.Login, error) {
	u, err := normalizeUsername(username)
	if err != nil {
		return "", models.Login{}, ErrBadCredentials
	}
	if !s.limiter.reserve(u) {
		return "", models.Login{}, ErrTooManyAttempts
	}
	l, err := s.store.LoginByUsername(ctx, u)
	hash := l.PasswordHash
	if errors.Is(err, models.ErrNotFound) {
		hash = s.dummy() // unknown user: still pay for one verify so timing does not leak it
	} else if err != nil {
		return "", models.Login{}, err
	}
	if !verifyPassword(hash, password) || l.ID == "" {
		return "", models.Login{}, ErrBadCredentials
	}
	s.limiter.reset(u)

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", models.Login{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := s.clock.Now()
	err = s.store.CreateSession(ctx, models.Session{TokenHash: tokenHash(token), LoginID: l.ID, LastSeenAt: now, CreatedAt: now})
	return token, l, err
}

func (s *Service) dummy() string {
	s.dummyOnce.Do(func() { s.dummyHash, _ = hashPassword("dummy-password") })
	return s.dummyHash
}

// Validate returns the login for a session token, or ErrUnauthenticated if unknown or idle for over 7 days.
func (s *Service) Validate(ctx context.Context, token string) (models.Login, error) {
	h := tokenHash(token)
	sess, err := s.store.Session(ctx, h)
	if errors.Is(err, models.ErrNotFound) {
		return models.Login{}, ErrUnauthenticated
	} else if err != nil {
		return models.Login{}, err
	}
	now := s.clock.Now()
	if now.Sub(sess.LastSeenAt) > sessionIdle {
		_ = s.store.DeleteSession(ctx, h)
		return models.Login{}, ErrUnauthenticated
	}
	if now.Sub(sess.LastSeenAt) >= touchInterval {
		if err := s.store.TouchSession(ctx, h, now); err != nil {
			return models.Login{}, err
		}
	}
	return s.store.LoginByID(ctx, sess.LoginID)
}

func (s *Service) Logout(ctx context.Context, token string) error {
	return s.store.DeleteSession(ctx, tokenHash(token))
}

// owner loads the actor and requires the owner role.
func (s *Service) owner(ctx context.Context, actor models.ID) error {
	a, err := s.store.LoginByID(ctx, actor)
	if err != nil {
		return err
	}
	if !a.IsOwner {
		return fmt.Errorf("only the owner can manage logins: %w", models.ErrForbidden)
	}
	return nil
}

func (s *Service) AddLogin(ctx context.Context, actor models.ID, username, password string) (models.Login, error) {
	if err := s.owner(ctx, actor); err != nil {
		return models.Login{}, err
	}
	l, err := s.newLogin(username, password, false)
	if err != nil {
		return models.Login{}, err
	}
	if err := s.store.CreateLogin(ctx, l); err != nil {
		return models.Login{}, err
	}
	return l, nil
}

// ResetPassword lets the owner set a member's password; all of that login's sessions end.
func (s *Service) ResetPassword(ctx context.Context, actor, target models.ID, newPassword string) error {
	if err := s.owner(ctx, actor); err != nil {
		return err
	}
	return s.setPassword(ctx, target, newPassword, "")
}

// ResetPasswordByUsername is the host-side CLI path (D-022): physical access is the trust anchor.
func (s *Service) ResetPasswordByUsername(ctx context.Context, username, newPassword string) error {
	u, err := normalizeUsername(username)
	if err != nil {
		return err
	}
	l, err := s.store.LoginByUsername(ctx, u)
	if err != nil {
		return err
	}
	return s.setPassword(ctx, l.ID, newPassword, "")
}

// ChangePassword is "My login" (D-054): needs the current password, keeps the current session.
func (s *Service) ChangePassword(ctx context.Context, id models.ID, currentToken, current, newPassword string) error {
	l, err := s.store.LoginByID(ctx, id)
	if err != nil {
		return err
	}
	if !verifyPassword(l.PasswordHash, current) {
		return ErrBadCredentials
	}
	return s.setPassword(ctx, id, newPassword, tokenHash(currentToken))
}

func (s *Service) setPassword(ctx context.Context, id models.ID, password, keepTokenHash string) error {
	if err := checkPassword(password); err != nil {
		return err
	}
	h, err := hashPassword(password)
	if err != nil {
		return err
	}
	return s.store.ChangePassword(ctx, id, h, s.clock.Now(), keepTokenHash)
}

// RemoveLogin lets the owner remove a member (never themselves).
func (s *Service) RemoveLogin(ctx context.Context, actor, target models.ID) error {
	if err := s.owner(ctx, actor); err != nil {
		return err
	}
	if actor == target {
		return fmt.Errorf("the owner cannot remove their own login: %w", models.ErrInvalid)
	}
	return s.store.DeleteLogin(ctx, target)
}

// ListLogins (owner only) lists all logins for the Settings page.
func (s *Service) ListLogins(ctx context.Context, actor models.ID) ([]LoginInfo, error) {
	if err := s.owner(ctx, actor); err != nil {
		return nil, err
	}
	return s.store.ListLogins(ctx)
}

// SessionCount is how many browsers a login is signed in on.
func (s *Service) SessionCount(ctx context.Context, id models.ID) (int, error) {
	return s.store.CountSessions(ctx, id)
}

// SignOutOthers ends the login's other sessions and keeps the one with this token.
func (s *Service) SignOutOthers(ctx context.Context, id models.ID, currentToken string) error {
	return s.store.RevokeOthers(ctx, id, tokenHash(currentToken))
}

// SignOutAll ends every session, for after a restore: the restored logins may differ, so no
// actor check here (the restore itself was owner-only).
func (s *Service) SignOutAll(ctx context.Context) error { return s.store.DeleteAllSessions(ctx) }
