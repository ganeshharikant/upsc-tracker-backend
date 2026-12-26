package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"math/big"
	"net/mail"
	"os"
	"strings"
	"time"

	"upsc-tracker-backend/internal/database"
)

const inviteAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func generateInviteCode() (string, error) {
	raw := make([]byte, 12)
	max := big.NewInt(int64(len(inviteAlphabet)))
	for i := range raw {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		raw[i] = inviteAlphabet[n.Int64()]
	}
	s := string(raw)
	return fmt.Sprintf("UPSC-%s-%s-%s", s[0:4], s[4:8], s[8:12]), nil
}

func hashCode(code string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(code))))
	return hex.EncodeToString(sum[:])
}

func main() {
	emailFlag := flag.String("email", "", "Invited participant email address")
	challengeID := flag.Int64("challenge-id", 1, "Target challenge ID")
	expiresHours := flag.Int("expires-hours", 0, "Optional expiry in hours (0 means no expiry)")
	flag.Parse()

	email := strings.ToLower(strings.TrimSpace(*emailFlag))
	if email == "" {
		log.Fatal("-email is required")
	}
	if _, err := mail.ParseAddress(email); err != nil {
		log.Fatalf("invalid email address: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := database.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	code, err := generateInviteCode()
	if err != nil {
		log.Fatalf("generate invite code: %v", err)
	}
	codeHash := hashCode(code)

	var expiresAt *time.Time
	if *expiresHours > 0 {
		t := time.Now().UTC().Add(time.Duration(*expiresHours) * time.Hour)
		expiresAt = &t
	}

	var inviteID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO invitations (challenge_id, invited_email, code_hash, expires_at)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, *challengeID, email, codeHash, expiresAt).Scan(&inviteID)
	if err != nil {
		log.Fatalf("insert invitation: %v", err)
	}

	fmt.Printf("Invitation #%d created for %s\n", inviteID, email)
	fmt.Printf("Single-use code (shown once, email manually): %s\n", code)
}
