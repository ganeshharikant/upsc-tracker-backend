package ranking

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	GetWeeklyEntries(ctx context.Context, challengeID int64, weekStart, weekEnd string) ([]Entry, error)
	ListWeekStarts(ctx context.Context, challengeID int64) ([]string, error)
}

type PGRepository struct {
	pool *pgxpool.Pool
}

func NewPGRepository(pool *pgxpool.Pool) *PGRepository {
	return &PGRepository{pool: pool}
}

func (r *PGRepository) GetWeeklyEntries(ctx context.Context, challengeID int64, weekStart, weekEnd string) ([]Entry, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT u.id, u.username,
		       COALESCE(SUM(sl.active_seconds), 0)::int AS study_seconds,
		       COUNT(sl.id)::int AS study_slots_count
		FROM challenge_members cm
		JOIN users u ON u.id = cm.user_id
		LEFT JOIN slots sl
		       ON sl.user_id = cm.user_id
		      AND sl.challenge_id = cm.challenge_id
		      AND sl.slot_type = 'study'
		      AND sl.status IN ('completed', 'auto_closed')
		      AND (sl.started_at AT TIME ZONE 'Asia/Kolkata')::date BETWEEN $2::date AND $3::date
		WHERE cm.challenge_id = $1
		GROUP BY u.id, u.username
		ORDER BY u.id ASC
	`, challengeID, weekStart, weekEnd)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := make([]Entry, 0)
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.UserID, &e.Username, &e.StudySeconds, &e.StudySlotsCount); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

func (r *PGRepository) ListWeekStarts(ctx context.Context, challengeID int64) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT TO_CHAR(DATE_TRUNC('week', (started_at AT TIME ZONE 'Asia/Kolkata'))::date, 'YYYY-MM-DD') AS week_start
		FROM slots
		WHERE challenge_id = $1
		  AND slot_type = 'study'
		  AND status IN ('completed', 'auto_closed')
		ORDER BY week_start ASC
	`, challengeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	weeks := make([]string, 0)
	for rows.Next() {
		var w string
		if err := rows.Scan(&w); err != nil {
			return nil, err
		}
		weeks = append(weeks, w)
	}
	return weeks, rows.Err()
}
