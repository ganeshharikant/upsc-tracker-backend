package test

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	ListTestsByUser(ctx context.Context, userID int64) ([]TestSlotItem, error)
	SubmitAnalysis(ctx context.Context, slotID, userID int64, input SubmitInput) (Analysis, error)
}

type PGRepository struct {
	pool *pgxpool.Pool
}

func NewPGRepository(pool *pgxpool.Pool) *PGRepository {
	return &PGRepository{pool: pool}
}

func (r *PGRepository) ListTestsByUser(ctx context.Context, userID int64) ([]TestSlotItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT sl.id, sl.title, sl.status, sl.started_at, sl.ended_at, sl.active_seconds, sl.questions_attempted,
		       ta.slot_id, ta.total_questions, ta.correct_count, ta.incorrect_count, ta.unattempted_count,
		       ta.marks_obtained::float8, ta.mistake_categories, ta.notes, ta.submitted_at
		FROM slots sl
		LEFT JOIN test_analyses ta ON ta.slot_id = sl.id
		WHERE sl.user_id = $1 AND sl.slot_type = 'test'
		ORDER BY sl.started_at DESC, sl.id DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]TestSlotItem, 0)
	for rows.Next() {
		var item TestSlotItem
		var analysisSlotID *int64
		var totalQ, correctC, incorrectC, unattemptedC *int
		var marks *float64
		var mistakesRaw []byte
		var notes *string
		var submittedAt *pgconn.PgError // placeholder removed below
		_ = submittedAt

		var subTime = new(Analysis).SubmittedAt
		var hasSubmitted bool
		var subTimePtr = &subTime

		err := rows.Scan(
			&item.SlotID, &item.Title, &item.Status, &item.StartedAt, &item.EndedAt, &item.ActiveSeconds, &item.QuestionsAttempted,
			&analysisSlotID, &totalQ, &correctC, &incorrectC, &unattemptedC, &marks, &mistakesRaw, &notes, &subTimePtr,
		)
		if err != nil {
			return nil, err
		}
		if analysisSlotID != nil {
			hasSubmitted = true
		}
		if hasSubmitted {
			var cats []string
			if len(mistakesRaw) > 0 {
				_ = json.Unmarshal(mistakesRaw, &cats)
			}
			if cats == nil {
				cats = []string{}
			}
			item.Analysis = &Analysis{
				SlotID:            *analysisSlotID,
				TotalQuestions:    totalQ,
				CorrectCount:      correctC,
				IncorrectCount:    incorrectC,
				UnattemptedCount:  unattemptedC,
				MarksObtained:     marks,
				MistakeCategories: cats,
				Notes:             notes,
				SubmittedAt:       subTime,
			}
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PGRepository) SubmitAnalysis(ctx context.Context, slotID, userID int64, input SubmitInput) (Analysis, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Analysis{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var ownerID int64
	var slotType, status string
	err = tx.QueryRow(ctx, `
		SELECT user_id, slot_type, status
		FROM slots
		WHERE id = $1
		FOR UPDATE
	`, slotID).Scan(&ownerID, &slotType, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return Analysis{}, ErrSlotNotFound
	}
	if err != nil {
		return Analysis{}, err
	}
	if ownerID != userID {
		return Analysis{}, ErrForbidden
	}
	if slotType != "test" || (status != "completed" && status != "auto_closed") {
		return Analysis{}, ErrNotFinishedTest
	}

	cats := input.MistakeCategories
	if cats == nil {
		cats = []string{}
	}
	catsJSON, err := json.Marshal(cats)
	if err != nil {
		return Analysis{}, err
	}

	var out Analysis
	var rawCats []byte
	err = tx.QueryRow(ctx, `
		INSERT INTO test_analyses (
			slot_id, total_questions, correct_count, incorrect_count,
			unattempted_count, marks_obtained, mistake_categories, notes
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING slot_id, total_questions, correct_count, incorrect_count,
		          unattempted_count, marks_obtained::float8, mistake_categories, notes, submitted_at
	`, slotID, input.TotalQuestions, input.CorrectCount, input.IncorrectCount,
		input.UnattemptedCount, input.MarksObtained, catsJSON, input.Notes).Scan(
		&out.SlotID, &out.TotalQuestions, &out.CorrectCount, &out.IncorrectCount,
		&out.UnattemptedCount, &out.MarksObtained, &rawCats, &out.Notes, &out.SubmittedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Analysis{}, ErrAnalysisSubmitted
		}
		return Analysis{}, err
	}
	_ = json.Unmarshal(rawCats, &out.MistakeCategories)
	if out.MistakeCategories == nil {
		out.MistakeCategories = []string{}
	}

	if err := tx.Commit(ctx); err != nil {
		return Analysis{}, err
	}
	return out, nil
}
