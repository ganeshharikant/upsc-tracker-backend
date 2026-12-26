package main

import (
	"context"
	"log"
	"os"
	"time"

	"upsc-tracker-backend/internal/database"
	"upsc-tracker-backend/migrations"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := database.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	if err := database.MigrateUp(ctx, pool, migrations.FS); err != nil {
		log.Fatalf("migrate database: %v", err)
	}

	log.Println("Migrations applied successfully.")
}
