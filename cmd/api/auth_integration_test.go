package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"upsc-tracker-backend/internal/auth"
	"upsc-tracker-backend/internal/database"
	"upsc-tracker-backend/migrations"
)

func setupTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	baseURL := os.Getenv("DATABASE_URL")
	if baseURL == "" {
		baseURL = "postgres://upsc:upsc_local@localhost:5433/upsc_tracker?sslmode=disable"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	adminPool, err := pgxpool.New(ctx, baseURL)
	if err != nil {
		t.Skipf("skipping integration test (postgres unavailable): %v", err)
	}
	if err := adminPool.Ping(ctx); err != nil {
		adminPool.Close()
		t.Skipf("skipping integration test (postgres ping failed): %v", err)
	}

	schema := fmt.Sprintf("test_auth_%d", time.Now().UnixNano())
	if _, err := adminPool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		adminPool.Close()
		t.Fatalf("create test schema: %v", err)
	}

	cfg, err := pgxpool.ParseConfig(baseURL)
	if err != nil {
		adminPool.Close()
		t.Fatalf("parse db config: %v", err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		adminPool.Close()
		t.Fatalf("connect test schema: %v", err)
	}

	if err := database.MigrateUp(ctx, pool, migrations.FS); err != nil {
		pool.Close()
		adminPool.Close()
		t.Fatalf("migrate test schema: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
		cCtx, cCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cCancel()
		_, _ = adminPool.Exec(cCtx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
		adminPool.Close()
	})

	return pool
}

func insertInvite(t *testing.T, pool *pgxpool.Pool, email, code string) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO invitations (challenge_id, invited_email, code_hash)
		VALUES (1, $1, $2)
	`, email, auth.HashCode(code))
	if err != nil {
		t.Fatalf("insert invite: %v", err)
	}
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode json: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func doAvatarUpload(t *testing.T, h http.Handler, method, path string, payload []byte, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("avatar", "avatar.png")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := fw.Write(payload); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(method, path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAuthAndProfileIntegration(t *testing.T) {
	pool := setupTestDB(t)
	h := buildRouter(pool, false)

	// 1. Private access denied without session
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/users/me", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /users/me = %d, want 401", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/challenges/current", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /challenges/current = %d, want 401", rec.Code)
	}

	// 2. Invite validation: wrong email does not consume invite
	insertInvite(t, pool, "a1@example.com", "CODE-A1")
	rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":           "wrong@example.com",
		"username":        "aspirant1",
		"password":        "password123",
		"invitation_code": "CODE-A1",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("wrong email register = %d, want 400", rec.Code)
	}

	// 3. Valid registration succeeds
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":           "a1@example.com",
		"username":        "aspirant1",
		"password":        "password123",
		"invitation_code": "CODE-A1",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("valid register = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}

	// 4. Reuse invitation fails
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":           "a1@example.com",
		"username":        "aspirant1b",
		"password":        "password123",
		"invitation_code": "CODE-A1",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("reuse invite = %d, want 409", rec.Code)
	}

	// 5. Duplicate username does not consume second invite
	insertInvite(t, pool, "a2@example.com", "CODE-A2")
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":           "a2@example.com",
		"username":        "aspirant1",
		"password":        "password123",
		"invitation_code": "CODE-A2",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate username = %d, want 409", rec.Code)
	}
	// Register a2 with unique username using CODE-A2 (proving it wasn't consumed)
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":           "a2@example.com",
		"username":        "aspirant2",
		"password":        "password123",
		"invitation_code": "CODE-A2",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("register a2 after failed dup username = %d, want 201", rec.Code)
	}

	// 6. Incorrect password rejected
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "aspirant1",
		"password": "wrongpassword",
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password login = %d, want 401", rec.Code)
	}

	// 7. Correct login grants session cookie and private access
	rec = doJSON(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "aspirant1",
		"password": "password123",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d, want 200", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie on login")
	}
	sessionCookie := cookies[0]

	if rec := doJSON(t, h, http.MethodGet, "/api/v1/users/me", nil, sessionCookie); rec.Code != http.StatusOK {
		t.Fatalf("authenticated /users/me = %d, want 200", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/challenges/current", nil, sessionCookie); rec.Code != http.StatusOK {
		t.Fatalf("authenticated /challenges/current = %d, want 200", rec.Code)
	}

	// 8. Avatar upload checks: reject another user's update, unsupported type, oversized (>1MB), and accept valid PNG
	pngHeader := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	if rec := doAvatarUpload(t, h, http.MethodPut, "/api/v1/users/2/avatar", pngHeader, sessionCookie); rec.Code != http.StatusForbidden {
		t.Fatalf("update other user avatar = %d, want 403", rec.Code)
	}
	if rec := doAvatarUpload(t, h, http.MethodPut, "/api/v1/users/me/avatar", []byte("not an image"), sessionCookie); rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("unsupported avatar = %d, want 415", rec.Code)
	}
	oversized := make([]byte, (1<<20)+10)
	copy(oversized, pngHeader)
	if rec := doAvatarUpload(t, h, http.MethodPut, "/api/v1/users/me/avatar", oversized, sessionCookie); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized avatar = %d, want 413", rec.Code)
	}
	if rec := doAvatarUpload(t, h, http.MethodPut, "/api/v1/users/me/avatar", pngHeader, sessionCookie); rec.Code != http.StatusOK {
		t.Fatalf("valid avatar upload = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/users/me/avatar", nil, sessionCookie); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("get avatar = %d (%s)", rec.Code, rec.Header().Get("Content-Type"))
	}

	// 9. Logout invalidates session
	if rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/logout", nil, sessionCookie); rec.Code != http.StatusNoContent {
		t.Fatalf("logout = %d, want 204", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodGet, "/api/v1/users/me", nil, sessionCookie); rec.Code != http.StatusUnauthorized {
		t.Fatalf("/users/me after logout = %d, want 401", rec.Code)
	}

	// 10. Concurrent registration at the 5-user limit (2 already registered, 3 slots left, 5 concurrent attempts)
	for i := 3; i <= 7; i++ {
		insertInvite(t, pool, fmt.Sprintf("a%d@example.com", i), fmt.Sprintf("CODE-A%d", i))
	}

	var wg sync.WaitGroup
	results := make([]int, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			num := idx + 3
			r := doJSON(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
				"email":           fmt.Sprintf("a%d@example.com", num),
				"username":        fmt.Sprintf("aspirant%d", num),
				"password":        "password123",
				"invitation_code": fmt.Sprintf("CODE-A%d", num),
			})
			results[idx] = r.Code
		}(i)
	}
	wg.Wait()

	created, full := 0, 0
	for _, code := range results {
		switch code {
		case http.StatusCreated:
			created++
		case http.StatusForbidden:
			full++
		default:
			t.Fatalf("unexpected concurrent register status: %d", code)
		}
	}
	if created != 3 || full != 2 {
		t.Fatalf("concurrent limit result: created=%d full=%d, want created=3 full=2", created, full)
	}
}
