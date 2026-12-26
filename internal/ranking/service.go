package ranking

import (
	"context"
	"fmt"
	"sort"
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

func currentWeekBoundsIST() (string, string) {
	today := time.Now().UTC().In(istLocation)
	offset := (int(today.Weekday()) + 6) % 7
	monday := time.Date(today.Year(), today.Month(), today.Day()-offset, 0, 0, 0, 0, istLocation)
	sunday := monday.AddDate(0, 0, 6)
	return monday.Format("2006-01-02"), sunday.Format("2006-01-02")
}

func rankEntries(entries []Entry, sortBy string) []Entry {
	if sortBy != "slots" {
		sortBy = "hours"
	}
	sort.Slice(entries, func(i, j int) bool {
		if sortBy == "slots" {
			if entries[i].StudySlotsCount != entries[j].StudySlotsCount {
				return entries[i].StudySlotsCount > entries[j].StudySlotsCount
			}
			if entries[i].StudySeconds != entries[j].StudySeconds {
				return entries[i].StudySeconds > entries[j].StudySeconds
			}
		} else {
			if entries[i].StudySeconds != entries[j].StudySeconds {
				return entries[i].StudySeconds > entries[j].StudySeconds
			}
			if entries[i].StudySlotsCount != entries[j].StudySlotsCount {
				return entries[i].StudySlotsCount > entries[j].StudySlotsCount
			}
		}
		return entries[i].Username < entries[j].Username
	})

	for i := range entries {
		if i == 0 {
			entries[i].Rank = 1
			continue
		}
		same := false
		if sortBy == "slots" {
			same = entries[i].StudySlotsCount == entries[i-1].StudySlotsCount
		} else {
			same = entries[i].StudySeconds == entries[i-1].StudySeconds
		}
		if same {
			entries[i].Rank = entries[i-1].Rank
		} else {
			entries[i].Rank = i + 1
		}
	}
	return entries
}

func (s *Service) Weekly(ctx context.Context, sortBy string) (WeeklyLeaderboard, error) {
	if sortBy != "slots" {
		sortBy = "hours"
	}
	weekStart, weekEnd := currentWeekBoundsIST()
	entries, err := s.repo.GetWeeklyEntries(ctx, s.challengeID, weekStart, weekEnd)
	if err != nil {
		return WeeklyLeaderboard{}, err
	}
	return WeeklyLeaderboard{
		WeekStart: weekStart,
		WeekEnd:   weekEnd,
		SortBy:    sortBy,
		Entries:   rankEntries(entries, sortBy),
	}, nil
}

func (s *Service) History(ctx context.Context, sortBy string) ([]WeekRecord, error) {
	if sortBy != "slots" {
		sortBy = "hours"
	}
	weekStarts, err := s.repo.ListWeekStarts(ctx, s.challengeID)
	if err != nil {
		return nil, err
	}

	records := make([]WeekRecord, 0, len(weekStarts))
	for idx, ws := range weekStarts {
		monday, err := time.ParseInLocation("2006-01-02", ws, istLocation)
		if err != nil {
			continue
		}
		sunday := monday.AddDate(0, 0, 6).Format("2006-01-02")
		entries, err := s.repo.GetWeeklyEntries(ctx, s.challengeID, ws, sunday)
		if err != nil {
			return nil, err
		}
		records = append(records, WeekRecord{
			WeekLabel: fmt.Sprintf("W%d", idx+1),
			WeekStart: ws,
			WeekEnd:   sunday,
			Entries:   rankEntries(entries, sortBy),
		})
	}

	// Return newest week first
	for i, j := 0, len(records)-1; i < j; i, j = i+1, j-1 {
		records[i], records[j] = records[j], records[i]
	}
	return records, nil
}
