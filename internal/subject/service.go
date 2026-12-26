package subject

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

func normalizeName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if len(name) < 2 || len(name) > 80 {
		return "", &ValidationError{Message: "subject name must be between 2 and 80 characters"}
	}
	return name, nil
}

func (s *Service) Create(ctx context.Context, userID int64, rawName string) (Subject, error) {
	name, err := normalizeName(rawName)
	if err != nil {
		return Subject{}, err
	}
	return s.repo.Create(ctx, userID, name)
}

func (s *Service) List(ctx context.Context, userID int64) ([]Subject, error) {
	return s.repo.ListByUser(ctx, userID)
}

func (s *Service) GetOwned(ctx context.Context, id, userID int64) (Subject, error) {
	subj, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return Subject{}, err
	}
	if subj.UserID != userID {
		return Subject{}, ErrForbidden
	}
	return subj, nil
}

func (s *Service) Rename(ctx context.Context, id, userID int64, rawName string) (Subject, error) {
	name, err := normalizeName(rawName)
	if err != nil {
		return Subject{}, err
	}
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return Subject{}, err
	}
	if existing.UserID != userID {
		return Subject{}, ErrForbidden
	}
	return s.repo.UpdateName(ctx, id, userID, name)
}
