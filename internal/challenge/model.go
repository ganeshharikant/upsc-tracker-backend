package challenge

import "time"

type Summary struct {
	ID               int64      `json:"id"`
	Name             string     `json:"name"`
	StartDate        *time.Time `json:"start_date"`
	DurationDays     int        `json:"duration_days"`
	ParticipantLimit int        `json:"participant_limit"`
	Timezone         string     `json:"timezone"`
}
