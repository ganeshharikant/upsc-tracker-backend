package ranking

type Entry struct {
	Rank             int    `json:"rank"`
	UserID           int64  `json:"user_id"`
	Username         string `json:"username"`
	StudySeconds     int    `json:"study_seconds"`
	StudySlotsCount  int    `json:"study_slots_count"`
}

type WeeklyLeaderboard struct {
	WeekStart string  `json:"week_start"`
	WeekEnd   string  `json:"week_end"`
	SortBy    string  `json:"sort_by"`
	Entries   []Entry `json:"entries"`
}

type WeekRecord struct {
	WeekLabel string  `json:"week_label"`
	WeekStart string  `json:"week_start"`
	WeekEnd   string  `json:"week_end"`
	Entries   []Entry `json:"entries"`
}
