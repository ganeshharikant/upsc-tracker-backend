package test

import (
	"context"
	"strings"
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) ListTests(ctx context.Context, userID int64) ([]TestSlotItem, error) {
	return s.repo.ListTestsByUser(ctx, userID)
}

func (s *Service) SubmitAnalysis(ctx context.Context, slotID, userID int64, input SubmitInput) (Analysis, error) {
	for _, v := range []*int{input.TotalQuestions, input.CorrectCount, input.IncorrectCount, input.UnattemptedCount} {
		if v != nil && *v < 0 {
			return Analysis{}, &ValidationError{Message: "question counts cannot be negative"}
		}
	}
	if input.Notes != nil {
		trimmed := strings.TrimSpace(*input.Notes)
		if trimmed == "" {
			input.Notes = nil
		} else {
			input.Notes = &trimmed
		}
	}
	cleaned := make([]string, 0, len(input.MistakeCategories))
	for _, cat := range input.MistakeCategories {
		c := strings.TrimSpace(cat)
		if c != "" {
			cleaned = append(cleaned, c)
		}
	}
	input.MistakeCategories = cleaned

	return s.repo.SubmitAnalysis(ctx, slotID, userID, input)
}
