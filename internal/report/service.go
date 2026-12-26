package report

import (
	"context"
	"time"
)

var istLocation = time.FixedZone("IST", 5*3600+30*60)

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

func nowIST() time.Time {
	return time.Now().UTC().In(istLocation)
}

func (s *Service) Daily(ctx context.Context, requesterID int64, targetUserID *int64, dateStr string) (DailyReport, error) {
	uid := requesterID
	if targetUserID != nil && *targetUserID > 0 {
		uid = *targetUserID
	}
	if dateStr == "" {
		dateStr = nowIST().Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", dateStr); err != nil {
		return DailyReport{}, &ValidationError{Message: "date must be YYYY-MM-DD"}
	}

	target, err := s.repo.GetParticipant(ctx, s.challengeID, uid)
	if err != nil {
		return DailyReport{}, err
	}
	participants, err := s.repo.ListParticipants(ctx, s.challengeID)
	if err != nil {
		return DailyReport{}, err
	}

	rep, err := s.repo.GetDaily(ctx, s.challengeID, uid, dateStr)
	if err != nil {
		return DailyReport{}, err
	}
	rep.Username = target.Username
	rep.Participants = participants
	return rep, nil
}

func (s *Service) Weekly(ctx context.Context, userID int64, weekStartStr string) (PeriodReport, error) {
	var monday time.Time
	if weekStartStr == "" {
		today := nowIST()
		offset := (int(today.Weekday()) + 6) % 7 // Monday = 0
		monday = time.Date(today.Year(), today.Month(), today.Day()-offset, 0, 0, 0, 0, istLocation)
	} else {
		parsed, err := time.ParseInLocation("2006-01-02", weekStartStr, istLocation)
		if err != nil {
			return PeriodReport{}, &ValidationError{Message: "week_start must be YYYY-MM-DD"}
		}
		monday = parsed
	}
	sunday := monday.AddDate(0, 0, 6)
	return s.repo.GetPeriod(ctx, s.challengeID, userID, monday.Format("2006-01-02"), sunday.Format("2006-01-02"))
}

func (s *Service) Monthly(ctx context.Context, userID int64, monthStr string) (PeriodReport, error) {
	var first time.Time
	if monthStr == "" {
		today := nowIST()
		first = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, istLocation)
	} else {
		parsed, err := time.ParseInLocation("2006-01", monthStr, istLocation)
		if err != nil {
			return PeriodReport{}, &ValidationError{Message: "month must be YYYY-MM"}
		}
		first = parsed
	}
	last := first.AddDate(0, 1, -1)
	return s.repo.GetPeriod(ctx, s.challengeID, userID, first.Format("2006-01-02"), last.Format("2006-01-02"))
}

func (s *Service) Heatmap(ctx context.Context, requesterID int64, targetUserID *int64) (HeatmapReport, error) {
	uid := requesterID
	if targetUserID != nil && *targetUserID > 0 {
		uid = *targetUserID
	}

	target, err := s.repo.GetParticipant(ctx, s.challengeID, uid)
	if err != nil {
		return HeatmapReport{}, err
	}
	participants, err := s.repo.ListParticipants(ctx, s.challengeID)
	if err != nil {
		return HeatmapReport{}, err
	}
	days, err := s.repo.GetHeatmap(ctx, s.challengeID, uid)
	if err != nil {
		return HeatmapReport{}, err
	}
	return HeatmapReport{
		UserID:       target.ID,
		Username:     target.Username,
		Days:         days,
		Participants: participants,
	}, nil
}
