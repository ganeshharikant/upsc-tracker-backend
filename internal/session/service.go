package session

import (
	"context"
	"strings"
	"time"
)

type Service struct {
	repo        Repository
	challengeID int64
}

func NewService(repo Repository, challengeID int64) *Service {
	if challengeID <= 0 {
		challengeID = 1
	}
	return &Service{repo: repo, challengeID: challengeID}
}

func (s *Service) Start(ctx context.Context, userID int64, input StartInput) (Slot, error) {
	input.SlotType = strings.ToLower(strings.TrimSpace(input.SlotType))
	if input.Title != nil {
		t := strings.TrimSpace(*input.Title)
		if t == "" {
			input.Title = nil
		} else {
			input.Title = &t
		}
	}

	switch input.SlotType {
	case TypeStudy:
		if input.SubjectID == nil || *input.SubjectID <= 0 {
			return Slot{}, &ValidationError{Message: "subject_id is required for a study slot"}
		}
		if input.MaxDurationSeconds < MinStudyDurationSeconds || input.MaxDurationSeconds > MaxStudyDurationSeconds {
			return Slot{}, &ValidationError{Message: "study slot max_duration_seconds must be between 60 and 7200"}
		}
	case TypeTest:
		if input.MaxDurationSeconds <= 0 {
			return Slot{}, &ValidationError{Message: "test slot max_duration_seconds must be greater than 0"}
		}
	default:
		return Slot{}, &ValidationError{Message: "slot_type must be 'study' or 'test'"}
	}

	return s.repo.Start(ctx, userID, s.challengeID, input, time.Now().UTC())
}

func (s *Service) GetActive(ctx context.Context, userID int64) (*Slot, error) {
	return s.repo.GetActive(ctx, userID, time.Now().UTC())
}

func (s *Service) GetByID(ctx context.Context, slotID, userID int64) (Slot, error) {
	return s.repo.GetByID(ctx, slotID, userID, time.Now().UTC())
}

func (s *Service) Pause(ctx context.Context, slotID, userID int64, reason string) (Slot, error) {
	if reason != PauseReasonConnectionLost {
		reason = PauseReasonManual
	}
	return s.repo.Pause(ctx, slotID, userID, reason, time.Now().UTC())
}

func (s *Service) Resume(ctx context.Context, slotID, userID int64) (Slot, error) {
	return s.repo.Resume(ctx, slotID, userID, time.Now().UTC())
}

func (s *Service) Heartbeat(ctx context.Context, slotID, userID int64) (Slot, error) {
	return s.repo.Heartbeat(ctx, slotID, userID, time.Now().UTC())
}

func (s *Service) Stop(ctx context.Context, slotID, userID int64, questionsAttempted *int) (Slot, error) {
	if questionsAttempted != nil && *questionsAttempted < 0 {
		return Slot{}, &ValidationError{Message: "questions_attempted cannot be negative"}
	}
	return s.repo.Stop(ctx, slotID, userID, questionsAttempted, time.Now().UTC())
}
