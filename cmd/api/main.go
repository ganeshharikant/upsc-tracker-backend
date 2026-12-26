package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"upsc-tracker-backend/internal/auth"
	"upsc-tracker-backend/internal/challenge"
	"upsc-tracker-backend/internal/database"
	"upsc-tracker-backend/internal/ranking"
	"upsc-tracker-backend/internal/report"
	"upsc-tracker-backend/internal/router"
	"upsc-tracker-backend/internal/session"
	"upsc-tracker-backend/internal/subject"
	"upsc-tracker-backend/internal/test"
	"upsc-tracker-backend/internal/user"
	"upsc-tracker-backend/migrations"
)

func buildRouter(pool *pgxpool.Pool, cookieSecure bool) http.Handler {
	if pool == nil {
		return router.New(nil)
	}

	authRepo := auth.NewPGRepository(pool)
	authSvc := auth.NewService(authRepo, 1)
	authHandler := auth.NewHandler(authSvc, cookieSecure)

	userRepo := user.NewPGRepository(pool)
	userHandler := user.NewHandler(userRepo)

	challengeRepo := challenge.NewPGRepository(pool)
	challengeSvc := challenge.NewService(challengeRepo, 1)
	challengeHandler := challenge.NewHandler(challengeSvc)

	subjectRepo := subject.NewPGRepository(pool)
	subjectSvc := subject.NewService(subjectRepo)
	subjectHandler := subject.NewHandler(subjectSvc)

	sessionRepo := session.NewPGRepository(pool)
	sessionSvc := session.NewService(sessionRepo, 1)
	sessionHandler := session.NewHandler(sessionSvc)

	testRepo := test.NewPGRepository(pool)
	testSvc := test.NewService(testRepo)
	testHandler := test.NewHandler(testSvc)

	reportRepo := report.NewPGRepository(pool)
	reportSvc := report.NewService(reportRepo, 1)
	reportHandler := report.NewHandler(reportSvc)

	rankingRepo := ranking.NewPGRepository(pool)
	rankingSvc := ranking.NewService(rankingRepo, 1)
	rankingHandler := ranking.NewHandler(rankingSvc)

	return router.New(&router.Dependencies{
		AuthService:      authSvc,
		AuthHandler:      authHandler,
		UserHandler:      userHandler,
		ChallengeHandler: challengeHandler,
		SubjectHandler:   subjectHandler,
		SessionHandler:   sessionHandler,
		TestHandler:      testHandler,
		ReportHandler:    reportHandler,
		RankingHandler:   rankingHandler,
	})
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
	log.Fatal(http.ListenAndServe(":"+port, buildRouter(pool, cookieSecure)))
}
