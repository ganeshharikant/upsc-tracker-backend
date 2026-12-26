package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func TestTestsReportsAndRankingsIntegration(t *testing.T) {
	pool := setupTestDB(t)
	h := buildRouter(pool, false)

	insertInvite(t, pool, "r1@example.com", "RANK-1")
	insertInvite(t, pool, "r2@example.com", "RANK-2")
	insertInvite(t, pool, "r3@example.com", "RANK-3")

	c1 := registerAndLogin(t, h, "r1@example.com", "rankuser1", "RANK-1")
	c2 := registerAndLogin(t, h, "r2@example.com", "rankuser2", "RANK-2")
	_ = registerAndLogin(t, h, "r3@example.com", "rankuser3", "RANK-3")

	// Create subjects for user 1 and user 2
	rec := doJSON(t, h, http.MethodPost, "/api/v1/subjects", map[string]string{"name": "Polity"}, c1)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create subject u1 = %d", rec.Code)
	}
	var s1 struct {
		Subject struct {
			ID int64 `json:"id"`
		} `json:"subject"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &s1)

	rec = doJSON(t, h, http.MethodPost, "/api/v1/subjects", map[string]string{"name": "Economy"}, c2)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create subject u2 = %d", rec.Code)
	}
	var s2 struct {
		Subject struct {
			ID int64 `json:"id"`
		} `json:"subject"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &s2)

	// User 1 completes 1 study slot (set to 3600s) and 1 test slot (set to 1800s)
	rec = doJSON(t, h, http.MethodPost, "/api/v1/slots", map[string]any{
		"slot_type":            "study",
		"subject_id":           s1.Subject.ID,
		"max_duration_seconds": 3600,
	}, c1)
	if rec.Code != http.StatusCreated {
		t.Fatalf("start study u1 = %d", rec.Code)
	}
	var study1 struct {
		Slot struct {
			ID int64 `json:"id"`
		} `json:"slot"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &study1)
	_ = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/v1/slots/%d/stop", study1.Slot.ID), nil, c1)

	rec = doJSON(t, h, http.MethodPost, "/api/v1/slots", map[string]any{
		"slot_type":            "test",
		"title":                "GS Mock 1",
		"max_duration_seconds": 3600,
	}, c1)
	if rec.Code != http.StatusCreated {
		t.Fatalf("start test u1 = %d", rec.Code)
	}
	var test1 struct {
		Slot struct {
			ID int64 `json:"id"`
		} `json:"slot"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &test1)
	_ = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/v1/slots/%d/stop", test1.Slot.ID), map[string]int{"questions_attempted": 90}, c1)

	// User 2 completes 1 study slot (also set to 3600s to verify shared rank)
	rec = doJSON(t, h, http.MethodPost, "/api/v1/slots", map[string]any{
		"slot_type":            "study",
		"subject_id":           s2.Subject.ID,
		"max_duration_seconds": 3600,
	}, c2)
	var study2 struct {
		Slot struct {
			ID int64 `json:"id"`
		} `json:"slot"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &study2)
	_ = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/v1/slots/%d/stop", study2.Slot.ID), nil, c2)

	// Set deterministic active_seconds in DB
	if _, err := pool.Exec(context.Background(), `
		UPDATE slots SET active_seconds = CASE WHEN slot_type = 'study' THEN 3600 ELSE 1800 END
	`); err != nil {
		t.Fatalf("update active_seconds: %v", err)
	}

	// 1. One-time test analysis
	rec = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/v1/slots/%d/analysis", test1.Slot.ID), map[string]any{
		"total_questions":    100,
		"correct_count":      65,
		"incorrect_count":    25,
		"unattempted_count":  10,
		"marks_obtained":     113.33,
		"mistake_categories": []string{"Conceptual", "Silly Mistake"},
		"notes":              "Revise Parliament articles",
	}, c1)
	if rec.Code != http.StatusCreated {
		t.Fatalf("submit analysis = %d (%s)", rec.Code, rec.Body.String())
	}
	// Duplicate/edit rejected
	if rec := doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/v1/slots/%d/analysis", test1.Slot.ID), map[string]any{
		"notes": "Edit attempt",
	}, c1); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate analysis = %d, want 409", rec.Code)
	}
	// Cross-user rejected
	if rec := doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/v1/slots/%d/analysis", test1.Slot.ID), map[string]any{
		"notes": "Other user",
	}, c2); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-user analysis = %d, want 403", rec.Code)
	}
	// List tests shows submitted analysis
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/tests", nil, c1); rec.Code != http.StatusOK {
		t.Fatalf("list tests = %d", rec.Code)
	}

	// 2. Daily report (including viewing user 1's daily report as user 2)
	rec = doJSON(t, h, http.MethodGet, "/api/v1/reports/daily?user_id=1", nil, c2)
	if rec.Code != http.StatusOK {
		t.Fatalf("daily report = %d (%s)", rec.Code, rec.Body.String())
	}
	var dailyResp struct {
		Report struct {
			StudySeconds int `json:"study_seconds"`
			TestSeconds  int `json:"test_seconds"`
			TotalSeconds int `json:"total_seconds"`
		} `json:"report"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &dailyResp)
	if dailyResp.Report.StudySeconds != 3600 || dailyResp.Report.TestSeconds != 1800 || dailyResp.Report.TotalSeconds != 5400 {
		t.Fatalf("unexpected daily totals: %+v", dailyResp.Report)
	}

	// 3. Weekly, monthly, and heatmap
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/reports/weekly", nil, c1); rec.Code != http.StatusOK {
		t.Fatalf("weekly report = %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/reports/monthly", nil, c1); rec.Code != http.StatusOK {
		t.Fatalf("monthly report = %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/reports/heatmap?user_id=1", nil, c2); rec.Code != http.StatusOK {
		t.Fatalf("heatmap = %d", rec.Code)
	}

	// 4. Weekly leaderboard: rankuser1 & rankuser2 tied at 3600s -> both Rank 1, rankuser3 -> Rank 3
	rec = doJSON(t, h, http.MethodGet, "/api/v1/rankings/weekly?sort=hours", nil, c1)
	if rec.Code != http.StatusOK {
		t.Fatalf("weekly ranking = %d", rec.Code)
	}
	var lbResp struct {
		Leaderboard struct {
			Entries []struct {
				Rank         int    `json:"rank"`
				Username     string `json:"username"`
				StudySeconds int    `json:"study_seconds"`
			} `json:"entries"`
		} `json:"leaderboard"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &lbResp)
	if len(lbResp.Leaderboard.Entries) != 3 {
		t.Fatalf("expected 3 leaderboard entries, got %d", len(lbResp.Leaderboard.Entries))
	}
	if lbResp.Leaderboard.Entries[0].Rank != 1 || lbResp.Leaderboard.Entries[1].Rank != 1 || lbResp.Leaderboard.Entries[2].Rank != 3 {
		t.Fatalf("unexpected shared ranks: %+v", lbResp.Leaderboard.Entries)
	}

	// 5. Weekly history
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/rankings/history", nil, c1); rec.Code != http.StatusOK {
		t.Fatalf("ranking history = %d", rec.Code)
	}
}
