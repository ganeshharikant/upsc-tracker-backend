package user

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrAvatarNotFound = errors.New("avatar not found")

type Avatar struct {
	UserID      int64
	ContentType string
	Data        []byte
	UpdatedAt   time.Time
}

type Repository interface {
	UpsertAvatar(ctx context.Context, userID int64, contentType string, data []byte) error
	GetAvatar(ctx context.Context, userID int64) (Avatar, error)
}

type PGRepository struct {
	pool *pgxpool.Pool
}

func NewPGRepository(pool *pgxpool.Pool) *PGRepository {
	return &PGRepository{pool: pool}
}

func (r *PGRepository) UpsertAvatar(ctx context.Context, userID int64, contentType string, data []byte) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO avatars (user_id, content_type, data, updated_at)
		VALUES ($1, $2, $3, NOW())
		ON CONFLICT (user_id) DO UPDATE
		SET content_type = EXCLUDED.content_type,
		    data = EXCLUDED.data,
		    updated_at = NOW()
	`, userID, contentType, data)
	return err
}

func (r *PGRepository) GetAvatar(ctx context.Context, userID int64) (Avatar, error) {
	var a Avatar
	err := r.pool.QueryRow(ctx, `
		SELECT user_id, content_type, data, updated_at
		FROM avatars
		WHERE user_id = $1
	`, userID).Scan(&a.UserID, &a.ContentType, &a.Data, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Avatar{}, ErrAvatarNotFound
	}
	return a, err
}
