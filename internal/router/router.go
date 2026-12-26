package router

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"upsc-tracker-backend/internal/auth"
	"upsc-tracker-backend/internal/challenge"
	"upsc-tracker-backend/internal/ranking"
	"upsc-tracker-backend/internal/report"
	"upsc-tracker-backend/internal/session"
	"upsc-tracker-backend/internal/subject"
	"upsc-tracker-backend/internal/test"
	"upsc-tracker-backend/internal/user"
)

type Dependencies struct {
	AuthService      *auth.Service
	AuthHandler      *auth.Handler
	UserHandler      *user.Handler
	ChallengeHandler *challenge.Handler
	SubjectHandler   *subject.Handler
	SessionHandler   *session.Handler
	TestHandler      *test.Handler
	ReportHandler    *report.Handler
	RankingHandler   *ranking.Handler
}

func New(deps *Dependencies) http.Handler {
	r := chi.NewRouter()

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	if deps == nil {
		return r
	}

	r.Route("/api/v1", func(api chi.Router) {
		api.Post("/auth/register", deps.AuthHandler.Register)
		api.Post("/auth/login", deps.AuthHandler.Login)
		api.Post("/auth/logout", deps.AuthHandler.Logout)

		api.Group(func(priv chi.Router) {
			priv.Use(auth.RequireAuth(deps.AuthService))

			priv.Get("/users/me", deps.UserHandler.GetMe)
			priv.Put("/users/me/avatar", deps.UserHandler.UploadMyAvatar)
			priv.Get("/users/me/avatar", deps.UserHandler.GetMyAvatar)
			priv.Put("/users/{id}/avatar", deps.UserHandler.UploadUserAvatar)
			priv.Get("/users/{id}/avatar", deps.UserHandler.GetUserAvatar)

			priv.Get("/challenges/current", deps.ChallengeHandler.GetCurrent)

			priv.Get("/subjects", deps.SubjectHandler.List)
			priv.Post("/subjects", deps.SubjectHandler.Create)
			priv.Get("/subjects/{id}", deps.SubjectHandler.Get)
			priv.Patch("/subjects/{id}", deps.SubjectHandler.Rename)

			priv.Post("/slots", deps.SessionHandler.Start)
			priv.Get("/slots/active", deps.SessionHandler.GetActive)
			priv.Get("/slots/{id}", deps.SessionHandler.GetByID)
			priv.Post("/slots/{id}/pause", deps.SessionHandler.Pause)
			priv.Post("/slots/{id}/resume", deps.SessionHandler.Resume)
			priv.Post("/slots/{id}/heartbeat", deps.SessionHandler.Heartbeat)
			priv.Post("/slots/{id}/stop", deps.SessionHandler.Stop)

			priv.Get("/tests", deps.TestHandler.List)
			priv.Post("/slots/{id}/analysis", deps.TestHandler.SubmitAnalysis)

			priv.Get("/reports/daily", deps.ReportHandler.Daily)
			priv.Get("/reports/weekly", deps.ReportHandler.Weekly)
			priv.Get("/reports/monthly", deps.ReportHandler.Monthly)
			priv.Get("/reports/heatmap", deps.ReportHandler.Heatmap)

			priv.Get("/rankings/weekly", deps.RankingHandler.Weekly)
			priv.Get("/rankings/history", deps.RankingHandler.History)
		})
	})

	return r
}
