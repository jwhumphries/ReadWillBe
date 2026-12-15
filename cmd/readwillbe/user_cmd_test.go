package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/jwhumphries/readwillbe/internal/handlers"
	mw "github.com/jwhumphries/readwillbe/internal/middleware"
	"github.com/jwhumphries/readwillbe/internal/repository"
)

func TestSetPassword(t *testing.T) {
	repo := setupTestRepo(t)
	hasher := newTestHasher()
	user := createTestUser(t, repo, "me@example.com", "old-password-123")
	token, err := repo.CreateSession(t.Context(), user.ID, mw.SessionDuration)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	if err := setPassword(t.Context(), repo, hasher, "me@example.com", strings.NewReader("new-password-456\n")); err != nil {
		t.Fatalf("setPassword: %v", err)
	}

	updated, err := repo.UserByID(t.Context(), user.ID)
	if err != nil {
		t.Fatalf("UserByID: %v", err)
	}
	if !hasher.Verify("new-password-456", updated.Password) {
		t.Error("the new password does not verify")
	}
	if hasher.Verify("old-password-123", updated.Password) {
		t.Error("the old password still verifies")
	}

	if _, err := repo.SessionByToken(t.Context(), token); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("setting a password signs the user out everywhere: error = %v, want ErrNotFound", err)
	}
}

func TestSetPasswordWithoutTrailingNewline(t *testing.T) {
	repo := setupTestRepo(t)
	hasher := newTestHasher()
	user := createTestUser(t, repo, "me@example.com", "old-password-123")

	if err := setPassword(t.Context(), repo, hasher, "me@example.com", strings.NewReader("new-password-456\r\n")); err != nil {
		t.Fatalf("setPassword: %v", err)
	}

	updated, err := repo.UserByID(t.Context(), user.ID)
	if err != nil {
		t.Fatalf("UserByID: %v", err)
	}
	if !hasher.Verify("new-password-456", updated.Password) {
		t.Error("the new password does not verify")
	}
}

func TestSetPasswordRejects(t *testing.T) {
	repo := setupTestRepo(t)
	createTestUser(t, repo, "me@example.com", "old-password-123")

	tests := map[string]struct {
		email, input, want string
	}{
		"unknown user": {"nobody@example.com", "new-password-456\n", "no user"},
		"too short":    {"me@example.com", "short\n", "between"},
		"empty stdin":  {"me@example.com", "", "between"},
		"too long":     {"me@example.com", strings.Repeat("a", handlers.MaxPasswordLength+1), "between"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := setPassword(t.Context(), repo, newTestHasher(), tc.email, strings.NewReader(tc.input))
			if err == nil {
				t.Fatal("setPassword returned nil, want an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to contain %q", err.Error(), tc.want)
			}
		})
	}
}
