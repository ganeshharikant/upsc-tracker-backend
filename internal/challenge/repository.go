package challenge

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	GetByID(ctx context.Context, id int64) (Summary, error)
}

type PGRepository struct {
	pool *pgxpool.Pool
}

func NewPGRepository(pool *pgxpool.Pool) *PGRepository {
	return &PGRepository{pool: pool}
}

func (r *PGRepository) GetByID(ctx context.Context, id int64) (Summary, error) {
	var s Summary
	err := r.pool.QueryRow(ctx, `
		SELECT id, name, start_date, duration_days, participant_limit, timezone
		FROM challenges
		WHERE id = $1
	`, id).Scan(
		&s.ID,
		&s.Name,
		&s.StartDate,
		&s.DurationDays,
		&s.ParticipantLimit,
		&s.Timezone,
	)
	return s, err
}
