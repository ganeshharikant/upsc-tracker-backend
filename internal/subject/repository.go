package subject

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	Create(ctx context.Context, userID int64, name string) (Subject, error)
	ListByUser(ctx context.Context, userID int64) ([]Subject, error)
	GetByID(ctx context.Context, id int64) (Subject, error)
	UpdateName(ctx context.Context, id, userID int64, name string) (Subject, error)
}

type PGRepository struct {
	pool *pgxpool.Pool
}

func NewPGRepository(pool *pgxpool.Pool) *PGRepository {
	return &PGRepository{pool: pool}
}

func (r *PGRepository) Create(ctx context.Context, userID int64, name string) (Subject, error) {
	var s Subject
	err := r.pool.QueryRow(ctx, `
		INSERT INTO subjects (user_id, name)
		VALUES ($1, $2)
		RETURNING id, user_id, name, created_at, updated_at
	`, userID, name).Scan(&s.ID, &s.UserID, &s.Name, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Subject{}, ErrDuplicateName
		}
		return Subject{}, err
	}
	return s, nil
}

func (r *PGRepository) ListByUser(ctx context.Context, userID int64) ([]Subject, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, name, created_at, updated_at
		FROM subjects
		WHERE user_id = $1
		ORDER BY LOWER(name) ASC, id ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	subjects := make([]Subject, 0)
	for rows.Next() {
		var s Subject
		if err := rows.Scan(&s.ID, &s.UserID, &s.Name, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		subjects = append(subjects, s)
	}
	return subjects, rows.Err()
}

func (r *PGRepository) GetByID(ctx context.Context, id int64) (Subject, error) {
	var s Subject
	err := r.pool.QueryRow(ctx, `
		SELECT id, user_id, name, created_at, updated_at
		FROM subjects
		WHERE id = $1
	`, id).Scan(&s.ID, &s.UserID, &s.Name, &s.CreatedAt, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Subject{}, ErrNotFound
	}
	return s, err
}

func (r *PGRepository) UpdateName(ctx context.Context, id, userID int64, name string) (Subject, error) {
	var s Subject
	err := r.pool.QueryRow(ctx, `
		UPDATE subjects
		SET name = $3, updated_at = NOW()
		WHERE id = $1 AND user_id = $2
		RETURNING id, user_id, name, created_at, updated_at
	`, id, userID, name).Scan(&s.ID, &s.UserID, &s.Name, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Subject{}, ErrNotFound
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Subject{}, ErrDuplicateName
		}
		return Subject{}, err
	}
	return s, nil
}
