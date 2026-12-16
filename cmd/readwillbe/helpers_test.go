package main

import (
	"log/slog"
	"testing"
	"time"

	"github.com/jwhumphries/readwillbe/internal/auth"
	"github.com/jwhumphries/readwillbe/internal/model"
	"github.com/jwhumphries/readwillbe/internal/repository"

	"github.com/alexedwards/argon2id"
)

// newTestHasher returns a hasher with the cheapest argon2id parameters, so
// creating test users does not dominate test time.
func newTestHasher() *auth.Hasher {
	return auth.NewHasher(&argon2id.Params{Memory: 64, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32})
}

func setupTestRepo(t *testing.T) *repository.Repo {
	t.Helper()
	repo, err := repository.Open(":memory:", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	return repo
}

func createTestUser(t *testing.T, repo *repository.Repo, email string, password string) *model.User {
	t.Helper()
	hash, err := newTestHasher().Hash(password)
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}

	user := &model.User{
		Name:      "Test User",
		Email:     email,
		Password:  hash,
		CreatedAt: time.Now(),
	}

	if err := repo.CreateUser(t.Context(), user); err != nil {
		t.Fatalf("CreateUser(%q): %v", email, err)
	}

	return user
}
