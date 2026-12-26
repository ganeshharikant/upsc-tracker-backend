package report

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	ListParticipants(ctx context.Context, challengeID int64) ([]Participant, error)
	GetParticipant(ctx context.Context, challengeID, userID int64) (Participant, error)
	GetDaily(ctx context.Context, challengeID, userID int64, istDate string) (DailyReport, error)
	GetPeriod(ctx context.Context, challengeID, userID int64, startDate, endDate string) (PeriodReport, error)
	GetHeatmap(ctx context.Context, challengeID, userID int64) ([]HeatmapDay, error)
}

type PGRepository struct {
	pool *pgxpool.Pool
}

func NewPGRepository(pool *pgxpool.Pool) *PGRepository {
	return &PGRepository{pool: pool}
}

func (r *PGRepository) ListParticipants(ctx context.Context, challengeID int64) ([]Participant, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT u.id, u.username
		FROM challenge_members cm
		JOIN users u ON u.id = cm.user_id
		WHERE cm.challenge_id = $1
		ORDER BY cm.joined_at ASC, u.id ASC
	`, challengeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]Participant, 0)
	for rows.Next() {
		var p Participant
		if err := rows.Scan(&p.ID, &p.Username); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

func (r *PGRepository) GetParticipant(ctx context.Context, challengeID, userID int64) (Participant, error) {
	var p Participant
	err := r.pool.QueryRow(ctx, `
		SELECT u.id, u.username
		FROM challenge_members cm
		JOIN users u ON u.id = cm.user_id
		WHERE cm.challenge_id = $1 AND cm.user_id = $2
	`, challengeID, userID).Scan(&p.ID, &p.Username)
	if errors.Is(err, pgx.ErrNoRows) {
		return Participant{}, ErrParticipantNotFound
	}
	return p, err
}

func (r *PGRepository) GetDaily(ctx context.Context, challengeID, userID int64, istDate string) (DailyReport, error) {
	out := DailyReport{
		Date:   istDate,
		UserID: userID,
		Slots:  make([]SlotRecord, 0),
	}

	rows, err := r.pool.Query(ctx, `
		SELECT sl.id, sl.slot_type, sub.name, sl.title, sl.status,
		       sl.started_at, sl.ended_at, sl.active_seconds, sl.questions_attempted
		FROM slots sl
		LEFT JOIN subjects sub ON sub.id = sl.subject_id
		WHERE sl.challenge_id = $1
		  AND sl.user_id = $2
		  AND sl.status IN ('completed', 'auto_closed')
		  AND (sl.started_at AT TIME ZONE 'Asia/Kolkata')::date = $3::date
		ORDER BY sl.started_at ASC, sl.id ASC
	`, challengeID, userID, istDate)
	if err != nil {
		return DailyReport{}, err
	}
	defer rows.Close()

	for rows.Next() {
		var rec SlotRecord
		if err := rows.Scan(
			&rec.ID, &rec.SlotType, &rec.SubjectName, &rec.Title, &rec.Status,
			&rec.StartedAt, &rec.EndedAt, &rec.ActiveSeconds, &rec.QuestionsAttempted,
		); err != nil {
			return DailyReport{}, err
		}
		if rec.SlotType == "study" {
			out.StudySeconds += rec.ActiveSeconds
		} else {
			out.TestSeconds += rec.ActiveSeconds
		}
		out.Slots = append(out.Slots, rec)
	}
	if err := rows.Err(); err != nil {
		return DailyReport{}, err
	}
	out.TotalSeconds = out.StudySeconds + out.TestSeconds
	return out, nil
}

func (r *PGRepository) GetPeriod(ctx context.Context, challengeID, userID int64, startDate, endDate string) (PeriodReport, error) {
	out := PeriodReport{
		PeriodStart: startDate,
		PeriodEnd:   endDate,
		Subjects:    make([]SubjectBreakdown, 0),
	}

	err := r.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN slot_type = 'study' THEN active_seconds ELSE 0 END), 0)::int,
			COALESCE(SUM(CASE WHEN slot_type = 'test' THEN active_seconds ELSE 0 END), 0)::int
		FROM slots
		WHERE challenge_id = $1
		  AND user_id = $2
		  AND status IN ('completed', 'auto_closed')
		  AND (started_at AT TIME ZONE 'Asia/Kolkata')::date BETWEEN $3::date AND $4::date
	`, challengeID, userID, startDate, endDate).Scan(&out.StudySeconds, &out.TestSeconds)
	if err != nil {
		return PeriodReport{}, err
	}
	out.TotalSeconds = out.StudySeconds + out.TestSeconds

	rows, err := r.pool.Query(ctx, `
		SELECT COALESCE(sub.name, 'Unassigned'),
		       COALESCE(SUM(sl.active_seconds), 0)::int,
		       COUNT(*)::int
		FROM slots sl
		LEFT JOIN subjects sub ON sub.id = sl.subject_id
		WHERE sl.challenge_id = $1
		  AND sl.user_id = $2
		  AND sl.slot_type = 'study'
		  AND sl.status IN ('completed', 'auto_closed')
		  AND (sl.started_at AT TIME ZONE 'Asia/Kolkata')::date BETWEEN $3::date AND $4::date
		GROUP BY COALESCE(sub.name, 'Unassigned')
		ORDER BY SUM(sl.active_seconds) DESC, COALESCE(sub.name, 'Unassigned') ASC
	`, challengeID, userID, startDate, endDate)
	if err != nil {
		return PeriodReport{}, err
	}
	defer rows.Close()

	for rows.Next() {
		var sb SubjectBreakdown
		if err := rows.Scan(&sb.SubjectName, &sb.StudySeconds, &sb.SlotCount); err != nil {
			return PeriodReport{}, err
		}
		out.Subjects = append(out.Subjects, sb)
	}
	return out, rows.Err()
}

func (r *PGRepository) GetHeatmap(ctx context.Context, challengeID, userID int64) ([]HeatmapDay, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT TO_CHAR((started_at AT TIME ZONE 'Asia/Kolkata')::date, 'YYYY-MM-DD') AS day_str,
		       COALESCE(SUM(CASE WHEN slot_type = 'study' THEN active_seconds ELSE 0 END), 0)::int,
		       COALESCE(SUM(CASE WHEN slot_type = 'test' THEN active_seconds ELSE 0 END), 0)::int
		FROM slots
		WHERE challenge_id = $1
		  AND user_id = $2
		  AND status IN ('completed', 'auto_closed')
		GROUP BY (started_at AT TIME ZONE 'Asia/Kolkata')::date
		ORDER BY (started_at AT TIME ZONE 'Asia/Kolkata')::date ASC
	`, challengeID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	days := make([]HeatmapDay, 0)
	for rows.Next() {
		var d HeatmapDay
		if err := rows.Scan(&d.Date, &d.StudySeconds, &d.TestSeconds); err != nil {
			return nil, err
		}
		d.TotalSeconds = d.StudySeconds + d.TestSeconds
		days = append(days, d)
	}
	return days, rows.Err()
}
