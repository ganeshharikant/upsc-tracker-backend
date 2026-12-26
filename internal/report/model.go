package report

import (
	"errors"
	"time"
)

var (
	ErrParticipantNotFound = errors.New("participant not found in challenge")
	ErrValidation          = errors.New("invalid report parameters")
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

type Participant struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type SlotRecord struct {
	ID                 int64     `json:"id"`
	SlotType           string    `json:"slot_type"`
	SubjectName        *string   `json:"subject_name"`
	Title              *string   `json:"title"`
	Status             string    `json:"status"`
	StartedAt          time.Time `json:"started_at"`
	EndedAt            *time.Time `json:"ended_at"`
	ActiveSeconds      int       `json:"active_seconds"`
	QuestionsAttempted *int      `json:"questions_attempted"`
}

type DailyReport struct {
	Date         string        `json:"date"`
	UserID       int64         `json:"user_id"`
	Username     string        `json:"username"`
	StudySeconds int           `json:"study_seconds"`
	TestSeconds  int           `json:"test_seconds"`
	TotalSeconds int           `json:"total_seconds"`
	Slots        []SlotRecord  `json:"slots"`
	Participants []Participant `json:"participants"`
}

type SubjectBreakdown struct {
	SubjectName  string `json:"subject_name"`
	StudySeconds int    `json:"study_seconds"`
	SlotCount    int    `json:"slot_count"`
}

type PeriodReport struct {
	PeriodStart  string             `json:"period_start"`
	PeriodEnd    string             `json:"period_end"`
	StudySeconds int                `json:"study_seconds"`
	TestSeconds  int                `json:"test_seconds"`
	TotalSeconds int                `json:"total_seconds"`
	Subjects     []SubjectBreakdown `json:"subjects"`
}

type HeatmapDay struct {
	Date         string `json:"date"`
	StudySeconds int    `json:"study_seconds"`
	TestSeconds  int    `json:"test_seconds"`
	TotalSeconds int    `json:"total_seconds"`
}

type HeatmapReport struct {
	UserID       int64         `json:"user_id"`
	Username     string        `json:"username"`
	Days         []HeatmapDay  `json:"days"`
	Participants []Participant `json:"participants"`
}
