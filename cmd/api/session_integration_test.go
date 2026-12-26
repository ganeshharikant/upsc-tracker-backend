package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func TestSessionsIntegration(t *testing.T) {
	pool := setupTestDB(t)
	h := buildRouter(pool, false)

	insertInvite(t, pool, "timer1@example.com", "TIMER-1")
	cookie := registerAndLogin(t, h, "timer1@example.com", "timeruser1", "TIMER-1")

	// Create a subject
	rec := doJSON(t, h, http.MethodPost, "/api/v1/subjects", map[string]string{"name": "Modern History"}, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create subject = %d", rec.Code)
	}
	var subjResp struct {
		Subject struct {
			ID int64 `json:"id"`
		} `json:"subject"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &subjResp); err != nil {
		t.Fatalf("decode subject: %v", err)
	}

	// 1. Start study slot (> 2h rejected)
	rec = doJSON(t, h, http.MethodPost, "/api/v1/slots", map[string]any{
		"slot_type":            "study",
		"subject_id":           subjResp.Subject.ID,
		"max_duration_seconds": 7201,
	}, cookie)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("study >2h = %d, want 400", rec.Code)
	}

	// 2. Start valid study slot (3600s)
	rec = doJSON(t, h, http.MethodPost, "/api/v1/slots", map[string]any{
		"slot_type":            "study",
		"subject_id":           subjResp.Subject.ID,
		"max_duration_seconds": 3600,
	}, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("start study = %d (%s)", rec.Code, rec.Body.String())
	}
	var slotResp struct {
		Slot struct {
			ID     int64  `json:"id"`
			Status string `json:"status"`
		} `json:"slot"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &slotResp); err != nil {
		t.Fatalf("decode slot: %v", err)
	}

	// 3. Duplicate active slot rejected
	rec = doJSON(t, h, http.MethodPost, "/api/v1/slots", map[string]any{
		"slot_type":            "test",
		"title":                "Prelims Mock",
		"max_duration_seconds": 7200,
	}, cookie)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate active slot = %d, want 409", rec.Code)
	}

	// 4. Refresh recovery returns active slot
	rec = doJSON(t, h, http.MethodGet, "/api/v1/slots/active", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("get active = %d", rec.Code)
	}

	// 5. Pause & resume study slot
	rec = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/v1/slots/%d/pause", slotResp.Slot.ID), map[string]string{"reason": "manual"}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("pause = %d (%s)", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/v1/slots/%d/resume", slotResp.Slot.ID), nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("resume = %d (%s)", rec.Code, rec.Body.String())
	}

	// 6. Stop study slot early
	rec = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/v1/slots/%d/stop", slotResp.Slot.ID), nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("stop study = %d (%s)", rec.Code, rec.Body.String())
	}

	// 7. 20-minute pause timeout auto-closes slot
	rec = doJSON(t, h, http.MethodPost, "/api/v1/slots", map[string]any{
		"slot_type":            "study",
		"subject_id":           subjResp.Subject.ID,
		"max_duration_seconds": 3600,
	}, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("start second study = %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &slotResp); err != nil {
		t.Fatalf("decode slot 2: %v", err)
	}
	if rec := doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/v1/slots/%d/pause", slotResp.Slot.ID), nil, cookie); rec.Code != http.StatusOK {
		t.Fatalf("pause slot 2 = %d", rec.Code)
	}
	// Backdate pause by 25 minutes in DB
	if _, err := pool.Exec(context.Background(), `
		UPDATE study_pauses SET paused_at = NOW() - INTERVAL '25 minutes' WHERE slot_id = $1 AND resumed_at IS NULL
	`, slotResp.Slot.ID); err != nil {
		t.Fatalf("backdate pause: %v", err)
	}
	// GetActive reconciles and clears active slot
	rec = doJSON(t, h, http.MethodGet, "/api/v1/slots/active", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("get active after timeout = %d", rec.Code)
	}
	var activeCheck struct {
		Slot any `json:"slot"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &activeCheck)
	if activeCheck.Slot != nil {
		t.Fatalf("expected nil active slot after 20m pause timeout, got %+v", activeCheck.Slot)
	}

	// Verify slot 2 status is auto_closed
	rec = doJSON(t, h, http.MethodGet, fmt.Sprintf("/api/v1/slots/%d", slotResp.Slot.ID), nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("get slot 2 = %d", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &slotResp)
	if slotResp.Slot.Status != "auto_closed" {
		t.Fatalf("slot 2 status = %q, want auto_closed", slotResp.Slot.Status)
	}

	// 8. Test slot: pause rejected, stop saves questions_attempted
	rec = doJSON(t, h, http.MethodPost, "/api/v1/slots", map[string]any{
		"slot_type":            "test",
		"title":                "GS Full Length 1",
		"max_duration_seconds": 10800, // 3h allowed for tests
	}, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("start test slot = %d (%s)", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &slotResp)

	if rec := doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/v1/slots/%d/pause", slotResp.Slot.ID), nil, cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("pause test slot = %d, want 400", rec.Code)
	}

	rec = doJSON(t, h, http.MethodPost, fmt.Sprintf("/api/v1/slots/%d/stop", slotResp.Slot.ID), map[string]int{"questions_attempted": 86}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("stop test slot = %d (%s)", rec.Code, rec.Body.String())
	}
}
