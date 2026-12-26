package main

import (
	"encoding/json"
	"net/http"
	"testing"
)

func registerAndLogin(t *testing.T, h http.Handler, email, username, code string) *http.Cookie {
	t.Helper()
	rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":           email,
		"username":        username,
		"password":        "password123",
		"invitation_code": code,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("register %s = %d (%s)", username, rec.Code, rec.Body.String())
	}

	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": username,
		"password": "password123",
	})
	if rec.Code != http.StatusOK || len(rec.Result().Cookies()) == 0 {
		t.Fatalf("login %s = %d", username, rec.Code)
	}
	return rec.Result().Cookies()[0]
}

func TestSubjectsIntegration(t *testing.T) {
	pool := setupTestDB(t)
	h := buildRouter(pool, false)

	insertInvite(t, pool, "s1@example.com", "SUBJ-1")
	insertInvite(t, pool, "s2@example.com", "SUBJ-2")

	c1 := registerAndLogin(t, h, "s1@example.com", "subjuser1", "SUBJ-1")
	c2 := registerAndLogin(t, h, "s2@example.com", "subjuser2", "SUBJ-2")

	// Unauthenticated rejected
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/subjects", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth list subjects = %d, want 401", rec.Code)
	}

	// Create subject
	rec := doJSON(t, h, http.MethodPost, "/api/v1/subjects", map[string]string{"name": "Indian Polity"}, c1)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create subject = %d (%s)", rec.Code, rec.Body.String())
	}
	var created struct {
		Subject struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"subject"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created subject: %v", err)
	}

	// Duplicate case-insensitive rejected for same user
	if rec := doJSON(t, h, http.MethodPost, "/api/v1/subjects", map[string]string{"name": "indian polity"}, c1); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate subject = %d, want 409", rec.Code)
	}

	// Allowed for second user (isolated per user)
	if rec := doJSON(t, h, http.MethodPost, "/api/v1/subjects", map[string]string{"name": "Indian Polity"}, c2); rec.Code != http.StatusCreated {
		t.Fatalf("create same subject for user 2 = %d, want 201", rec.Code)
	}

	// Cross-user view & rename rejected with 403
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/subjects/1", nil, c2); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-user get subject = %d, want 403", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodPatch, "/api/v1/subjects/1", map[string]string{"name": "Hacked"}, c2); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-user rename subject = %d, want 403", rec.Code)
	}

	// Own rename succeeds
	rec = doJSON(t, h, http.MethodPatch, "/api/v1/subjects/1", map[string]string{"name": "Polity & Governance"}, c1)
	if rec.Code != http.StatusOK {
		t.Fatalf("own rename subject = %d (%s)", rec.Code, rec.Body.String())
	}

	// List returns only user 1's subject
	rec = doJSON(t, h, http.MethodGet, "/api/v1/subjects", nil, c1)
	if rec.Code != http.StatusOK {
		t.Fatalf("list subjects = %d", rec.Code)
	}
	var listed struct {
		Subjects []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"subjects"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode list subjects: %v", err)
	}
	if len(listed.Subjects) != 1 || listed.Subjects[0].Name != "Polity & Governance" {
		t.Fatalf("unexpected subjects list: %+v", listed.Subjects)
	}
}
