package session

import (
	"errors"
	"time"
)

const (
	TypeStudy = "study"
	TypeTest  = "test"

	StatusRunning    = "running"
	StatusPaused     = "paused"
	StatusCompleted  = "completed"
	StatusAutoClosed = "auto_closed"

	PauseReasonManual         = "manual"
	PauseReasonConnectionLost = "connection_lost"

	MinStudyDurationSeconds = 60
	MaxStudyDurationSeconds = 7200
	HeartbeatGrace          = 90 * time.Second
	PauseTimeout            = 20 * time.Minute
)

var (
	ErrActiveSlotExists   = errors.New("an active slot is already running or paused")
	ErrSlotNotFound       = errors.New("slot not found")
	ErrForbidden          = errors.New("you do not own this slot")
	ErrInvalidTransition  = errors.New("invalid slot state transition")
	ErrTestPauseForbidden = errors.New("test slots cannot be paused or resumed")
	ErrSubjectNotFound    = errors.New("subject not found")
	ErrValidation         = errors.New("invalid slot parameters")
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

type Slot struct {
	ID                 int64      `json:"id"`
	UserID             int64      `json:"user_id"`
	ChallengeID        int64      `json:"challenge_id"`
	SubjectID          *int64     `json:"subject_id"`
	SubjectName        *string    `json:"subject_name,omitempty"`
	SlotType           string     `json:"slot_type"`
	Title              *string    `json:"title"`
	MaxDurationSeconds int        `json:"max_duration_seconds"`
	Status             string     `json:"status"`
	StartedAt          time.Time  `json:"started_at"`
	EndedAt            *time.Time `json:"ended_at"`
	LastSeenAt         time.Time  `json:"last_seen_at"`
	PausedSeconds      int        `json:"paused_seconds"`
	ActiveSeconds      int        `json:"active_seconds"`
	RemainingSeconds   int        `json:"remaining_seconds"`
	QuestionsAttempted *int       `json:"questions_attempted"`
	CreatedAt          time.Time  `json:"created_at"`
}

type StudyPause struct {
	ID        int64      `json:"id"`
	SlotID    int64      `json:"slot_id"`
	PausedAt  time.Time  `json:"paused_at"`
	ResumedAt *time.Time `json:"resumed_at"`
	Reason    string     `json:"reason"`
}

type StartInput struct {
	SlotType           string
	SubjectID          *int64
	Title              *string
	MaxDurationSeconds int
}
