package session

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	Start(ctx context.Context, userID, challengeID int64, input StartInput, now time.Time) (Slot, error)
	GetActive(ctx context.Context, userID int64, now time.Time) (*Slot, error)
	GetByID(ctx context.Context, slotID, userID int64, now time.Time) (Slot, error)
	Pause(ctx context.Context, slotID, userID int64, reason string, now time.Time) (Slot, error)
	Resume(ctx context.Context, slotID, userID int64, now time.Time) (Slot, error)
	Heartbeat(ctx context.Context, slotID, userID int64, now time.Time) (Slot, error)
	Stop(ctx context.Context, slotID, userID int64, questionsAttempted *int, now time.Time) (Slot, error)
}

type PGRepository struct {
	pool *pgxpool.Pool
}

func NewPGRepository(pool *pgxpool.Pool) *PGRepository {
	return &PGRepository{pool: pool}
}

func (r *PGRepository) Start(ctx context.Context, userID, challengeID int64, input StartInput, now time.Time) (Slot, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Slot{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Reconcile any stale active slot for this user first.
	if err := r.reconcileActiveTx(ctx, tx, userID, now); err != nil {
		return Slot{}, err
	}

	if input.SlotType == TypeStudy && input.SubjectID != nil {
		var ownerID int64
		err := tx.QueryRow(ctx, `SELECT user_id FROM subjects WHERE id = $1`, *input.SubjectID).Scan(&ownerID)
		if errors.Is(err, pgx.ErrNoRows) || ownerID != userID {
			return Slot{}, ErrSubjectNotFound
		}
		if err != nil {
			return Slot{}, err
		}
	}

	var s Slot
	err = tx.QueryRow(ctx, `
		INSERT INTO slots (
			user_id, challenge_id, subject_id, slot_type, title,
			max_duration_seconds, status, started_at, last_seen_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, 'running', $7, $7)
		RETURNING id, user_id, challenge_id, subject_id, slot_type, title,
		          max_duration_seconds, status, started_at, ended_at, last_seen_at,
		          paused_seconds, active_seconds, questions_attempted, created_at
	`, userID, challengeID, input.SubjectID, input.SlotType, input.Title, input.MaxDurationSeconds, now).Scan(
		&s.ID, &s.UserID, &s.ChallengeID, &s.SubjectID, &s.SlotType, &s.Title,
		&s.MaxDurationSeconds, &s.Status, &s.StartedAt, &s.EndedAt, &s.LastSeenAt,
		&s.PausedSeconds, &s.ActiveSeconds, &s.QuestionsAttempted, &s.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Slot{}, ErrActiveSlotExists
		}
		return Slot{}, err
	}

	if s.SubjectID != nil {
		_ = tx.QueryRow(ctx, `SELECT name FROM subjects WHERE id = $1`, *s.SubjectID).Scan(&s.SubjectName)
	}
	s.RemainingSeconds = s.MaxDurationSeconds

	if err := tx.Commit(ctx); err != nil {
		return Slot{}, err
	}
	return s, nil
}

func (r *PGRepository) GetActive(ctx context.Context, userID int64, now time.Time) (*Slot, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := r.reconcileActiveTx(ctx, tx, userID, now); err != nil {
		return nil, err
	}

	s, err := r.fetchActiveTx(ctx, tx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	computeLiveFields(&s, nil, now)
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *PGRepository) GetByID(ctx context.Context, slotID, userID int64, now time.Time) (Slot, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Slot{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	s, err := r.fetchByIDForUpdateTx(ctx, tx, slotID)
	if err != nil {
		return Slot{}, err
	}
	if s.UserID != userID {
		return Slot{}, ErrForbidden
	}

	if s.Status == StatusRunning || s.Status == StatusPaused {
		if err := r.reconcileSlotTx(ctx, tx, &s, now); err != nil {
			return Slot{}, err
		}
	}

	computeLiveFields(&s, nil, now)
	if err := tx.Commit(ctx); err != nil {
		return Slot{}, err
	}
	return s, nil
}

func (r *PGRepository) Pause(ctx context.Context, slotID, userID int64, reason string, now time.Time) (Slot, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Slot{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	s, err := r.fetchByIDForUpdateTx(ctx, tx, slotID)
	if err != nil {
		return Slot{}, err
	}
	if s.UserID != userID {
		return Slot{}, ErrForbidden
	}
	if s.SlotType != TypeStudy {
		return Slot{}, ErrTestPauseForbidden
	}

	if err := r.reconcileSlotTx(ctx, tx, &s, now); err != nil {
		return Slot{}, err
	}
	if s.Status != StatusRunning {
		return Slot{}, ErrInvalidTransition
	}

	active := clampActive(int(now.Sub(s.StartedAt).Seconds())-s.PausedSeconds, s.MaxDurationSeconds)
	if _, err := tx.Exec(ctx, `
		INSERT INTO study_pauses (slot_id, paused_at, reason)
		VALUES ($1, $2, $3)
	`, s.ID, now, reason); err != nil {
		return Slot{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE slots
		SET status = 'paused', active_seconds = $2, last_seen_at = $3
		WHERE id = $1
	`, s.ID, active, now); err != nil {
		return Slot{}, err
	}

	s.Status = StatusPaused
	s.ActiveSeconds = active
	s.LastSeenAt = now
	s.RemainingSeconds = maxInt(0, s.MaxDurationSeconds-active)

	if err := tx.Commit(ctx); err != nil {
		return Slot{}, err
	}
	return s, nil
}

func (r *PGRepository) Resume(ctx context.Context, slotID, userID int64, now time.Time) (Slot, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Slot{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	s, err := r.fetchByIDForUpdateTx(ctx, tx, slotID)
	if err != nil {
		return Slot{}, err
	}
	if s.UserID != userID {
		return Slot{}, ErrForbidden
	}
	if s.SlotType != TypeStudy {
		return Slot{}, ErrTestPauseForbidden
	}

	if err := r.reconcileSlotTx(ctx, tx, &s, now); err != nil {
		return Slot{}, err
	}
	if s.Status != StatusPaused {
		return Slot{}, ErrInvalidTransition
	}

	openPause, err := r.fetchOpenPauseTx(ctx, tx, s.ID)
	if err != nil {
		return Slot{}, err
	}
	addedPause := maxInt(0, int(now.Sub(openPause.PausedAt).Seconds()))
	totalPaused := s.PausedSeconds + addedPause

	if _, err := tx.Exec(ctx, `
		UPDATE study_pauses SET resumed_at = $2 WHERE id = $1
	`, openPause.ID, now); err != nil {
		return Slot{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE slots
		SET status = 'running', paused_seconds = $2, last_seen_at = $3
		WHERE id = $1
	`, s.ID, totalPaused, now); err != nil {
		return Slot{}, err
	}

	s.Status = StatusRunning
	s.PausedSeconds = totalPaused
	s.LastSeenAt = now
	computeLiveFields(&s, nil, now)

	if err := tx.Commit(ctx); err != nil {
		return Slot{}, err
	}
	return s, nil
}

func (r *PGRepository) Heartbeat(ctx context.Context, slotID, userID int64, now time.Time) (Slot, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Slot{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	s, err := r.fetchByIDForUpdateTx(ctx, tx, slotID)
	if err != nil {
		return Slot{}, err
	}
	if s.UserID != userID {
		return Slot{}, ErrForbidden
	}

	if err := r.reconcileSlotTx(ctx, tx, &s, now); err != nil {
		return Slot{}, err
	}
	if s.Status != StatusRunning {
		return s, tx.Commit(ctx)
	}

	active := clampActive(int(now.Sub(s.StartedAt).Seconds())-s.PausedSeconds, s.MaxDurationSeconds)
	if _, err := tx.Exec(ctx, `
		UPDATE slots SET last_seen_at = $2, active_seconds = $3 WHERE id = $1
	`, s.ID, now, active); err != nil {
		return Slot{}, err
	}

	s.LastSeenAt = now
	s.ActiveSeconds = active
	s.RemainingSeconds = maxInt(0, s.MaxDurationSeconds-active)

	if err := tx.Commit(ctx); err != nil {
		return Slot{}, err
	}
	return s, nil
}

func (r *PGRepository) Stop(ctx context.Context, slotID, userID int64, questionsAttempted *int, now time.Time) (Slot, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Slot{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	s, err := r.fetchByIDForUpdateTx(ctx, tx, slotID)
	if err != nil {
		return Slot{}, err
	}
	if s.UserID != userID {
		return Slot{}, ErrForbidden
	}

	if err := r.reconcileSlotTx(ctx, tx, &s, now); err != nil {
		return Slot{}, err
	}

	// If reconciliation already finalized it (e.g., max duration or 20m pause timeout), still save attempts for tests if provided.
	if s.Status == StatusCompleted || s.Status == StatusAutoClosed {
		if s.SlotType == TypeTest && questionsAttempted != nil && s.QuestionsAttempted == nil {
			if _, err := tx.Exec(ctx, `UPDATE slots SET questions_attempted = $2 WHERE id = $1`, s.ID, *questionsAttempted); err != nil {
				return Slot{}, err
			}
			s.QuestionsAttempted = questionsAttempted
		}
		if err := tx.Commit(ctx); err != nil {
			return Slot{}, err
		}
		return s, nil
	}

	var active int
	if s.Status == StatusPaused {
		openPause, err := r.fetchOpenPauseTx(ctx, tx, s.ID)
		if err != nil {
			return Slot{}, err
		}
		addedPause := maxInt(0, int(now.Sub(openPause.PausedAt).Seconds()))
		s.PausedSeconds += addedPause
		if _, err := tx.Exec(ctx, `UPDATE study_pauses SET resumed_at = $2 WHERE id = $1`, openPause.ID, now); err != nil {
			return Slot{}, err
		}
		active = clampActive(int(openPause.PausedAt.Sub(s.StartedAt).Seconds())-(s.PausedSeconds-addedPause), s.MaxDurationSeconds)
	} else {
		active = clampActive(int(now.Sub(s.StartedAt).Seconds())-s.PausedSeconds, s.MaxDurationSeconds)
	}

	var attempts *int
	if s.SlotType == TypeTest {
		attempts = questionsAttempted
	}

	if _, err := tx.Exec(ctx, `
		UPDATE slots
		SET status = 'completed', ended_at = $2, paused_seconds = $3, active_seconds = $4, questions_attempted = $5
		WHERE id = $1
	`, s.ID, now, s.PausedSeconds, active, attempts); err != nil {
		return Slot{}, err
	}

	s.Status = StatusCompleted
	s.EndedAt = &now
	s.ActiveSeconds = active
	s.RemainingSeconds = 0
	s.QuestionsAttempted = attempts

	if err := tx.Commit(ctx); err != nil {
		return Slot{}, err
	}
	return s, nil
}

func (r *PGRepository) reconcileActiveTx(ctx context.Context, tx pgx.Tx, userID int64, now time.Time) error {
	s, err := r.fetchActiveTx(ctx, tx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return r.reconcileSlotTx(ctx, tx, &s, now)
}

func (r *PGRepository) reconcileSlotTx(ctx context.Context, tx pgx.Tx, s *Slot, now time.Time) error {
	if s.Status == StatusRunning {
		if s.SlotType == TypeStudy && now.Sub(s.LastSeenAt) > HeartbeatGrace {
			pauseStart := s.LastSeenAt
			elapsedAtPause := maxInt(0, int(pauseStart.Sub(s.StartedAt).Seconds())-s.PausedSeconds)
			if elapsedAtPause >= s.MaxDurationSeconds {
				endedAt := s.StartedAt.Add(time.Duration(s.PausedSeconds+s.MaxDurationSeconds) * time.Second)
				return r.finalizeSlotTx(ctx, tx, s, StatusCompleted, endedAt, s.PausedSeconds, s.MaxDurationSeconds)
			}
			if now.Sub(pauseStart) >= PauseTimeout {
				timeoutEnd := pauseStart.Add(PauseTimeout)
				if _, err := tx.Exec(ctx, `
					INSERT INTO study_pauses (slot_id, paused_at, resumed_at, reason)
					VALUES ($1, $2, $3, 'connection_lost')
				`, s.ID, pauseStart, timeoutEnd); err != nil {
					return err
				}
				return r.finalizeSlotTx(ctx, tx, s, StatusAutoClosed, pauseStart, s.PausedSeconds+int(PauseTimeout.Seconds()), elapsedAtPause)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO study_pauses (slot_id, paused_at, reason)
				VALUES ($1, $2, 'connection_lost')
			`, s.ID, pauseStart); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE slots SET status = 'paused', active_seconds = $2 WHERE id = $1
			`, s.ID, elapsedAtPause); err != nil {
				return err
			}
			s.Status = StatusPaused
			s.ActiveSeconds = elapsedAtPause
			return nil
		}

		elapsed := maxInt(0, int(now.Sub(s.StartedAt).Seconds())-s.PausedSeconds)
		if elapsed >= s.MaxDurationSeconds {
			endedAt := s.StartedAt.Add(time.Duration(s.PausedSeconds+s.MaxDurationSeconds) * time.Second)
			return r.finalizeSlotTx(ctx, tx, s, StatusCompleted, endedAt, s.PausedSeconds, s.MaxDurationSeconds)
		}
		return nil
	}

	if s.Status == StatusPaused {
		openPause, err := r.fetchOpenPauseTx(ctx, tx, s.ID)
		if err != nil {
			return err
		}
		if now.Sub(openPause.PausedAt) >= PauseTimeout {
			timeoutEnd := openPause.PausedAt.Add(PauseTimeout)
			if _, err := tx.Exec(ctx, `UPDATE study_pauses SET resumed_at = $2 WHERE id = $1`, openPause.ID, timeoutEnd); err != nil {
				return err
			}
			active := clampActive(int(openPause.PausedAt.Sub(s.StartedAt).Seconds())-s.PausedSeconds, s.MaxDurationSeconds)
			totalPaused := s.PausedSeconds + int(PauseTimeout.Seconds())
			return r.finalizeSlotTx(ctx, tx, s, StatusAutoClosed, openPause.PausedAt, totalPaused, active)
		}
	}

	return nil
}

func (r *PGRepository) finalizeSlotTx(ctx context.Context, tx pgx.Tx, s *Slot, status string, endedAt time.Time, pausedSec, activeSec int) error {
	if _, err := tx.Exec(ctx, `
		UPDATE slots
		SET status = $2, ended_at = $3, paused_seconds = $4, active_seconds = $5
		WHERE id = $1
	`, s.ID, status, endedAt, pausedSec, activeSec); err != nil {
		return err
	}
	s.Status = status
	s.EndedAt = &endedAt
	s.PausedSeconds = pausedSec
	s.ActiveSeconds = activeSec
	s.RemainingSeconds = 0
	return nil
}

func (r *PGRepository) fetchActiveTx(ctx context.Context, tx pgx.Tx, userID int64) (Slot, error) {
	var s Slot
	err := tx.QueryRow(ctx, `
		SELECT sl.id, sl.user_id, sl.challenge_id, sl.subject_id, sub.name,
		       sl.slot_type, sl.title, sl.max_duration_seconds, sl.status,
		       sl.started_at, sl.ended_at, sl.last_seen_at, sl.paused_seconds,
		       sl.active_seconds, sl.questions_attempted, sl.created_at
		FROM slots sl
		LEFT JOIN subjects sub ON sub.id = sl.subject_id
		WHERE sl.user_id = $1 AND sl.status IN ('running', 'paused')
		FOR UPDATE OF sl
	`, userID).Scan(
		&s.ID, &s.UserID, &s.ChallengeID, &s.SubjectID, &s.SubjectName,
		&s.SlotType, &s.Title, &s.MaxDurationSeconds, &s.Status,
		&s.StartedAt, &s.EndedAt, &s.LastSeenAt, &s.PausedSeconds,
		&s.ActiveSeconds, &s.QuestionsAttempted, &s.CreatedAt,
	)
	return s, err
}

func (r *PGRepository) fetchByIDForUpdateTx(ctx context.Context, tx pgx.Tx, slotID int64) (Slot, error) {
	var s Slot
	err := tx.QueryRow(ctx, `
		SELECT sl.id, sl.user_id, sl.challenge_id, sl.subject_id, sub.name,
		       sl.slot_type, sl.title, sl.max_duration_seconds, sl.status,
		       sl.started_at, sl.ended_at, sl.last_seen_at, sl.paused_seconds,
		       sl.active_seconds, sl.questions_attempted, sl.created_at
		FROM slots sl
		LEFT JOIN subjects sub ON sub.id = sl.subject_id
		WHERE sl.id = $1
		FOR UPDATE OF sl
	`, slotID).Scan(
		&s.ID, &s.UserID, &s.ChallengeID, &s.SubjectID, &s.SubjectName,
		&s.SlotType, &s.Title, &s.MaxDurationSeconds, &s.Status,
		&s.StartedAt, &s.EndedAt, &s.LastSeenAt, &s.PausedSeconds,
		&s.ActiveSeconds, &s.QuestionsAttempted, &s.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Slot{}, ErrSlotNotFound
	}
	return s, err
}

func (r *PGRepository) fetchOpenPauseTx(ctx context.Context, tx pgx.Tx, slotID int64) (StudyPause, error) {
	var p StudyPause
	err := tx.QueryRow(ctx, `
		SELECT id, slot_id, paused_at, resumed_at, reason
		FROM study_pauses
		WHERE slot_id = $1 AND resumed_at IS NULL
		ORDER BY id DESC
		LIMIT 1
	`, slotID).Scan(&p.ID, &p.SlotID, &p.PausedAt, &p.ResumedAt, &p.Reason)
	return p, err
}

func computeLiveFields(s *Slot, _ *StudyPause, now time.Time) {
	switch s.Status {
	case StatusRunning:
		active := clampActive(int(now.Sub(s.StartedAt).Seconds())-s.PausedSeconds, s.MaxDurationSeconds)
		s.ActiveSeconds = active
		s.RemainingSeconds = maxInt(0, s.MaxDurationSeconds-active)
	case StatusPaused:
		s.RemainingSeconds = maxInt(0, s.MaxDurationSeconds-s.ActiveSeconds)
	default:
		s.RemainingSeconds = 0
	}
}

func clampActive(val, maxVal int) int {
	if val < 0 {
		return 0
	}
	if val > maxVal {
		return maxVal
	}
	return val
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
