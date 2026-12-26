package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidInvite       = errors.New("invalid invitation code")
	ErrInviteUsed          = errors.New("invitation code has already been used")
	ErrInviteExpired       = errors.New("invitation code has expired")
	ErrInviteEmailMismatch = errors.New("email does not match invitation")
	ErrChallengeFull       = errors.New("challenge participant limit reached")
	ErrUsernameTaken       = errors.New("username is already taken")
	ErrEmailTaken          = errors.New("email is already registered")
	ErrInvalidCredentials  = errors.New("invalid username or password")
	ErrSessionNotFound     = errors.New("session not found or expired")
)

type User struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	HasAvatar bool      `json:"has_avatar"`
	CreatedAt time.Time `json:"created_at"`
}

type StoredUser struct {
	User
	PasswordHash string
}

type Repository interface {
	RegisterWithInvite(ctx context.Context, challengeID int64, email, username, passwordHash, codeHash string) (User, error)
	GetUserByUsername(ctx context.Context, username string) (StoredUser, error)
	CreateSession(ctx context.Context, userID int64, tokenHash string, expiresAt time.Time) error
	GetUserBySessionTokenHash(ctx context.Context, tokenHash string) (User, error)
	RevokeSession(ctx context.Context, tokenHash string) error
}

type PGRepository struct {
	pool *pgxpool.Pool
}

func NewPGRepository(pool *pgxpool.Pool) *PGRepository {
	return &PGRepository{pool: pool}
}

func (r *PGRepository) RegisterWithInvite(ctx context.Context, challengeID int64, email, username, passwordHash, codeHash string) (User, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return User{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var participantLimit int
	err = tx.QueryRow(ctx, `
		SELECT participant_limit
		FROM challenges
		WHERE id = $1
		FOR UPDATE
	`, challengeID).Scan(&participantLimit)
	if err != nil {
		return User{}, err
	}

	var currentMembers int
	err = tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM challenge_members
		WHERE challenge_id = $1
	`, challengeID).Scan(&currentMembers)
	if err != nil {
		return User{}, err
	}
	if currentMembers >= participantLimit {
		return User{}, ErrChallengeFull
	}

	var inviteID int64
	var invitedEmail string
	var usedAt *time.Time
	var expiresAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT id, invited_email, used_at, expires_at
		FROM invitations
		WHERE challenge_id = $1 AND code_hash = $2
		FOR UPDATE
	`, challengeID, codeHash).Scan(&inviteID, &invitedEmail, &usedAt, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrInvalidInvite
	}
	if err != nil {
		return User{}, err
	}

	if usedAt != nil {
		return User{}, ErrInviteUsed
	}
	if expiresAt != nil && expiresAt.Before(time.Now().UTC()) {
		return User{}, ErrInviteExpired
	}
	if !strings.EqualFold(strings.TrimSpace(invitedEmail), strings.TrimSpace(email)) {
		return User{}, ErrInviteEmailMismatch
	}

	var user User
	err = tx.QueryRow(ctx, `
		INSERT INTO users (username, email, password_hash, role)
		VALUES ($1, $2, $3, 'participant')
		RETURNING id, username, email, role, created_at
	`, username, strings.ToLower(strings.TrimSpace(email)), passwordHash).Scan(
		&user.ID, &user.Username, &user.Email, &user.Role, &user.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if strings.Contains(pgErr.ConstraintName, "email") {
				return User{}, ErrEmailTaken
			}
			return User{}, ErrUsernameTaken
		}
		return User{}, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO challenge_members (challenge_id, user_id)
		VALUES ($1, $2)
	`, challengeID, user.ID); err != nil {
		return User{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE invitations
		SET used_by = $1, used_at = NOW()
		WHERE id = $2
	`, user.ID, inviteID); err != nil {
		return User{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return User{}, err
	}

	return user, nil
}

func (r *PGRepository) GetUserByUsername(ctx context.Context, username string) (StoredUser, error) {
	var u StoredUser
	err := r.pool.QueryRow(ctx, `
		SELECT u.id, u.username, u.email, u.role, u.password_hash, u.created_at,
		       EXISTS (SELECT 1 FROM avatars a WHERE a.user_id = u.id) AS has_avatar
		FROM users u
		WHERE LOWER(u.username) = LOWER($1)
	`, strings.TrimSpace(username)).Scan(
		&u.ID, &u.Username, &u.Email, &u.Role, &u.PasswordHash, &u.CreatedAt, &u.HasAvatar,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return StoredUser{}, ErrInvalidCredentials
	}
	return u, err
}

func (r *PGRepository) CreateSession(ctx context.Context, userID int64, tokenHash string, expiresAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO login_sessions (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)
	`, userID, tokenHash, expiresAt)
	return err
}

func (r *PGRepository) GetUserBySessionTokenHash(ctx context.Context, tokenHash string) (User, error) {
	var u User
	err := r.pool.QueryRow(ctx, `
		SELECT u.id, u.username, u.email, u.role, u.created_at,
		       EXISTS (SELECT 1 FROM avatars a WHERE a.user_id = u.id) AS has_avatar
		FROM login_sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1
		  AND s.revoked_at IS NULL
		  AND s.expires_at > NOW()
	`, tokenHash).Scan(
		&u.ID, &u.Username, &u.Email, &u.Role, &u.CreatedAt, &u.HasAvatar,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrSessionNotFound
	}
	return u, err
}

func (r *PGRepository) RevokeSession(ctx context.Context, tokenHash string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE login_sessions
		SET revoked_at = NOW()
		WHERE token_hash = $1 AND revoked_at IS NULL
	`, tokenHash)
	return err
}
