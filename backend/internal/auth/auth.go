package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"time"

	"m365dev-keepalive-ng/internal/db"

	"golang.org/x/crypto/bcrypt"
)

const (
	sessionCookieName = "session"
	sessionTTL        = 24 * time.Hour
	sessionKeyPrefix  = "session:"
)

// Service handles local password auth and session management.
type Service struct {
	db *db.DB
}

func New(database *db.DB) *Service {
	return &Service{db: database}
}

// IsSetupDone returns true if the app password has been configured.
func (s *Service) IsSetupDone() (bool, error) {
	_, ok, err := s.db.ConfigGet("setup_done")
	return ok, err
}

// Setup stores the initial bcrypt-hashed password.
func (s *Service) Setup(password string) error {
	if len(password) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	if err := s.db.ConfigSet("password_hash", string(hash)); err != nil {
		return err
	}
	return s.db.ConfigSet("setup_done", "1")
}

// ClearAllSessions deletes every active session from the database.
func (s *Service) ClearAllSessions() error {
	return s.db.DeleteAllSessions()
}

// Login verifies the password and returns a session token on success.
func (s *Service) Login(password string) (string, error) {
	hash, ok, err := s.db.ConfigGet("password_hash")
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New("app not set up")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return "", errors.New("invalid password")
	}

	if err := s.ClearAllSessions(); err != nil {
		return "", fmt.Errorf("clear sessions: %w", err)
	}

	token, err := generateToken()
	if err != nil {
		return "", err
	}
	expiry := time.Now().Add(sessionTTL).Format(time.RFC3339)
	if err := s.db.ConfigSet(sessionKeyPrefix+token, expiry); err != nil {
		return "", err
	}
	return token, nil
}

// ChangePassword verifies the current password, stores the new password hash, and clears sessions.
func (s *Service) ChangePassword(currentPassword, newPassword string) error {
	hash, ok, err := s.db.ConfigGet("password_hash")
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("app not set up")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(currentPassword)); err != nil {
		return errors.New("invalid current password")
	}
	if len(newPassword) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	if err := s.db.ConfigSet("password_hash", string(newHash)); err != nil {
		return err
	}
	return s.ClearAllSessions()
}

// Logout invalidates the session token.
func (s *Service) Logout(token string) error {
	return s.db.ConfigDelete(sessionKeyPrefix + token)
}

// ValidateSession returns true if the token is valid and not expired.
func (s *Service) ValidateSession(token string) (bool, error) {
	if token == "" {
		return false, nil
	}
	expStr, ok, err := s.db.ConfigGet(sessionKeyPrefix + token)
	if err != nil || !ok {
		return false, err
	}
	expiry, err := time.Parse(time.RFC3339, expStr)
	if err != nil {
		return false, nil
	}
	if time.Now().After(expiry) {
		_ = s.db.ConfigDelete(sessionKeyPrefix + token)
		return false, nil
	}
	return true, nil
}

// Middleware rejects requests without a valid session cookie.
func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		valid, err := s.ValidateSession(cookie.Value)
		if err != nil || !valid {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// SessionCookie builds the Set-Cookie header value for a session token.
func SessionCookie(token string, expiry time.Time) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiry,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	}
}

// ClearCookie returns a cookie that clears the session.
func ClearCookie() *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	}
}

// TokenFromRequest extracts the session token from the request cookie.
func TokenFromRequest(r *http.Request) string {
	c, err := r.Cookie(sessionCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

func generateToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return hex.EncodeToString(b), nil
}
