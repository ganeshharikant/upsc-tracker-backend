package test

import (
	"errors"
	"time"
)

var (
	ErrSlotNotFound      = errors.New("test slot not found")
	ErrForbidden         = errors.New("you do not own this test slot")
	ErrNotFinishedTest   = errors.New("analysis can only be submitted for a finished test slot")
	ErrAnalysisSubmitted = errors.New("test analysis has already been submitted and cannot be edited")
	ErrValidation        = errors.New("invalid test analysis")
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

type Analysis struct {
	SlotID            int64     `json:"slot_id"`
	TotalQuestions    *int      `json:"total_questions"`
	CorrectCount      *int      `json:"correct_count"`
	IncorrectCount    *int      `json:"incorrect_count"`
	UnattemptedCount  *int      `json:"unattempted_count"`
	MarksObtained     *float64  `json:"marks_obtained"`
	MistakeCategories []string  `json:"mistake_categories"`
	Notes             *string   `json:"notes"`
	SubmittedAt       time.Time `json:"submitted_at"`
}

type TestSlotItem struct {
	SlotID             int64     `json:"slot_id"`
	Title              *string   `json:"title"`
	Status             string    `json:"status"`
	StartedAt          time.Time `json:"started_at"`
	EndedAt            *time.Time `json:"ended_at"`
	ActiveSeconds      int       `json:"active_seconds"`
	QuestionsAttempted *int      `json:"questions_attempted"`
	Analysis           *Analysis `json:"analysis"`
}

type SubmitInput struct {
	TotalQuestions    *int
	CorrectCount      *int
	IncorrectCount    *int
	UnattemptedCount  *int
	MarksObtained     *float64
	MistakeCategories []string
	Notes             *string
}
