package repository

import (
	"errors"
	"testing"
	"time"

	"github.com/jwhumphries/readwillbe/internal/auth"
	"github.com/jwhumphries/readwillbe/internal/model"
)

func TestSessionLifecycle(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()

	token, err := repo.CreateSession(ctx, 7, time.Hour)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	var stored model.Session
	if err := repo.db.First(&stored).Error; err != nil {
		t.Fatalf("First: %v", err)
	}
	if want := auth.HashToken(token); stored.TokenHash != want {
		t.Errorf("only the token hash is stored: TokenHash = %q, want %q", stored.TokenHash, want)
	}
	if stored.TokenHash == token {
		t.Errorf("TokenHash = %q, want it to differ from the token", stored.TokenHash)
	}

	got, err := repo.SessionByToken(ctx, token)
	if err != nil {
		t.Fatalf("SessionByToken: %v", err)
	}
	if got.UserID != 7 {
		t.Errorf("UserID = %d, want 7", got.UserID)
	}

	_, err = repo.SessionByToken(ctx, "not-a-token")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("SessionByToken(unknown) error = %v, want ErrNotFound", err)
	}

	if err := repo.DeleteSession(ctx, token); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	_, err = repo.SessionByToken(ctx, token)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("SessionByToken after delete error = %v, want ErrNotFound", err)
	}
}

func TestExpiredSessionIsRejectedAndPurged(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()

	expired, err := repo.CreateSession(ctx, 1, -time.Minute)
	if err != nil {
		t.Fatalf("CreateSession(expired): %v", err)
	}
	live, err := repo.CreateSession(ctx, 1, time.Hour)
	if err != nil {
		t.Fatalf("CreateSession(live): %v", err)
	}

	_, err = repo.SessionByToken(ctx, expired)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("SessionByToken(expired) error = %v, want ErrNotFound", err)
	}

	if err := repo.PurgeExpiredSessions(ctx); err != nil {
		t.Fatalf("PurgeExpiredSessions: %v", err)
	}
	var count int64
	if err := repo.db.Model(&model.Session{}).Count(&count).Error; err != nil {
		t.Fatalf("Count: %v", err)
	}
	if count != 1 {
		t.Errorf("sessions after purge = %d, want 1", count)
	}

	if _, err := repo.SessionByToken(ctx, live); err != nil {
		t.Errorf("SessionByToken(live): %v", err)
	}
}

func TestExtendSessionMovesExpiryButNotForExpiredSessions(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	token, err := repo.CreateSession(ctx, 7, time.Hour)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	sess, err := repo.SessionByToken(ctx, token)
	if err != nil {
		t.Fatalf("SessionByToken: %v", err)
	}

	later := time.Now().Add(48 * time.Hour)
	if err := repo.ExtendSession(ctx, sess.ID, later); err != nil {
		t.Fatalf("ExtendSession: %v", err)
	}
	got, err := repo.SessionByToken(ctx, token)
	if err != nil {
		t.Fatalf("SessionByToken: %v", err)
	}
	if d := got.ExpiresAt.Sub(later).Abs(); d > time.Second {
		t.Errorf("ExpiresAt = %v, want within 1s of %v", got.ExpiresAt, later)
	}

	if err := repo.ExtendSession(ctx, sess.ID, time.Now().Add(-time.Minute)); err != nil {
		t.Fatalf("ExtendSession(past): %v", err)
	}
	if err := repo.ExtendSession(ctx, sess.ID, later); err != nil {
		t.Fatalf("ExtendSession(later): %v", err)
	}
	_, err = repo.SessionByToken(ctx, token)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("an expired session is not revived: error = %v, want ErrNotFound", err)
	}
}
