# UPSC Tracker Backend

Go + Chi + PostgreSQL (`pgx`) API for UPSC Study Tracker.

## Local Setup

1. Copy `.env.example` to `.env` (or export `DATABASE_URL`):
   ```powershell
   Copy-Item .env.example .env
   ```
2. Start PostgreSQL:
   ```powershell
   docker compose up -d
   ```
3. Apply migrations:
   ```powershell
   $env:DATABASE_URL="postgres://upsc:upsc_local@localhost:5433/upsc_tracker?sslmode=disable"
   go run ./cmd/migrate
   ```
4. Generate a single-use invitation code (prints the raw code once; email it manually):
   ```powershell
   go run ./cmd/invite -email aspirant1@example.com
   ```
5. Start the API server:
   ```powershell
   go run ./cmd/api
   ```

## Account & Health Routes

- `GET /health` — health check
- `POST /api/v1/auth/register` — register with `email`, `username`, `password`, and `invitation_code`
- `POST /api/v1/auth/login` — login with `username` and `password` (sets `HttpOnly` `upsc_session` cookie)
- `POST /api/v1/auth/logout` — revoke session and clear cookie
- `GET /api/v1/users/me` — authenticated user's profile
- `PUT /api/v1/users/me/avatar` — upload own JPEG/PNG/WebP avatar (max 1 MB, field `avatar`)
- `GET /api/v1/users/me/avatar` — fetch own avatar
- `GET /api/v1/users/{id}/avatar` — fetch participant avatar
- `PUT /api/v1/users/{id}/avatar` — update avatar (only allowed for own `{id}`)
- `GET /api/v1/challenges/current` — current challenge details (requires authentication)

## Tests

```powershell
go test ./...
```
