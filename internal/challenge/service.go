package challenge

import "context"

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

func (s *Service) GetCurrent(ctx context.Context) (Summary, error) {
	return s.repo.GetByID(ctx, s.challengeID)
}
