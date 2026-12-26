package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrValidation = errors.New("validation failed")
	usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)
)

const (
	SessionCookieName = "upsc_session"
	SessionTTL        = 30 * 24 * time.Hour
)

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

func (e *ValidationError) Unwrap() error {
	return ErrValidation
}

type Service struct {
	repo        Repository
	challengeID int64
}

func NewService(repo Repository, challengeID int64) *Service {
	if challengeID <= 0 {
		challengeID = 1
	}
	return &Service{repo: repo, challengeID: challengeID}
}

func HashCode(code string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(code))))
	return hex.EncodeToString(sum[:])
}

func HashSessionToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func generateSessionToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *Service) Register(ctx context.Context, email, username, password, inviteCode string) (User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	username = strings.TrimSpace(username)
	inviteCode = strings.TrimSpace(inviteCode)

	if inviteCode == "" {
		return User{}, &ValidationError{Message: "invitation code is required"}
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return User{}, &ValidationError{Message: "a valid email address is required"}
	}
	if !usernameRegex.MatchString(username) {
		return User{}, &ValidationError{Message: "username must be 3-32 characters using letters, numbers, _, ., or -"}
	}
	if len(password) < 8 || len(password) > 72 {
		return User{}, &ValidationError{Message: "password must be between 8 and 72 characters"}
	}

	hashBytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}

	return s.repo.RegisterWithInvite(ctx, s.challengeID, email, username, string(hashBytes), HashCode(inviteCode))
}

func (s *Service) Login(ctx context.Context, username, password string) (User, string, time.Time, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return User{}, "", time.Time{}, ErrInvalidCredentials
	}

	stored, err := s.repo.GetUserByUsername(ctx, username)
	if err != nil {
		return User{}, "", time.Time{}, ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(stored.PasswordHash), []byte(password)); err != nil {
		return User{}, "", time.Time{}, ErrInvalidCredentials
	}

	token, err := generateSessionToken()
	if err != nil {
		return User{}, "", time.Time{}, err
	}

	expiresAt := time.Now().UTC().Add(SessionTTL)
	if err := s.repo.CreateSession(ctx, stored.ID, HashSessionToken(token), expiresAt); err != nil {
		return User{}, "", time.Time{}, err
	}

	return stored.User, token, expiresAt, nil
}

func (s *Service) Authenticate(ctx context.Context, rawToken string) (User, error) {
	if strings.TrimSpace(rawToken) == "" {
		return User{}, ErrSessionNotFound
	}
	return s.repo.GetUserBySessionTokenHash(ctx, HashSessionToken(rawToken))
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	if strings.TrimSpace(rawToken) == "" {
		return nil
	}
	return s.repo.RevokeSession(ctx, HashSessionToken(rawToken))
}
