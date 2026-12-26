package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"upsc-tracker-backend/internal/auth"
	"upsc-tracker-backend/internal/database"
	"upsc-tracker-backend/internal/httpx"
	"upsc-tracker-backend/internal/user"
	"upsc-tracker-backend/migrations"
)

func router() http.Handler {
	return newRouter(nil, false)
}

func newRouter(pool *pgxpool.Pool, cookieSecure bool) http.Handler {
	r := chi.NewRouter()
	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	if pool == nil {
		return r
	}

	authRepo := auth.NewPGRepository(pool)
	authSvc := auth.NewService(authRepo, 1)
	authHandler := auth.NewHandler(authSvc, cookieSecure)

	userRepo := user.NewPGRepository(pool)
	userHandler := user.NewHandler(userRepo)

	r.Route("/api/v1", func(api chi.Router) {
		api.Post("/auth/register", authHandler.Register)
		api.Post("/auth/login", authHandler.Login)
		api.Post("/auth/logout", authHandler.Logout)

		api.Group(func(priv chi.Router) {
			priv.Use(auth.RequireAuth(authSvc))
			priv.Get("/users/me", userHandler.GetMe)
			priv.Put("/users/me/avatar", userHandler.UploadMyAvatar)
			priv.Get("/users/me/avatar", userHandler.GetMyAvatar)
			priv.Put("/users/{id}/avatar", userHandler.UploadUserAvatar)
			priv.Get("/users/{id}/avatar", userHandler.GetUserAvatar)
			priv.Get("/challenges/current", func(w http.ResponseWriter, req *http.Request) {
				var id int64
				var name string
				var durationDays, participantLimit int
				var timezone string
				var startDate *time.Time
				err := pool.QueryRow(req.Context(), `
					SELECT id, name, start_date, duration_days, participant_limit, timezone
					FROM challenges
					WHERE id = 1
				`).Scan(&id, &name, &startDate, &durationDays, &participantLimit, &timezone)
				if err != nil {
					httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "could not load challenge")
					return
				}
				httpx.WriteJSON(w, http.StatusOK, map[string]any{
					"challenge": map[string]any{
						"id":                id,
						"name":              name,
						"start_date":        startDate,
						"duration_days":     durationDays,
						"participant_limit": participantLimit,
						"timezone":          timezone,
					},
				})
			})
		})
	})

	return r
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := database.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	if err := database.MigrateUp(ctx, pool, migrations.FS); err != nil {
		log.Fatalf("apply migrations: %v", err)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	cookieSecure := os.Getenv("COOKIE_SECURE") == "true"

	log.Printf("API listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, newRouter(pool, cookieSecure)))
}
