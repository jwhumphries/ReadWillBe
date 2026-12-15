package repository

import (
	"errors"
	"testing"
	"time"

	"github.com/jwhumphries/readwillbe/internal/model"
)

func TestUserLookups(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	plan := createPlan(t, repo, user, "Psalms")

	byID, err := repo.UserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("UserByID: %v", err)
	}
	if byID.Email != user.Email {
		t.Errorf("Email = %q, want %q", byID.Email, user.Email)
	}
	if len(byID.Plans) != 1 {
		t.Fatalf("UserByID loads the user's plans: got %d, want 1", len(byID.Plans))
	}
	if byID.Plans[0].Title != plan.Title {
		t.Errorf("plan title = %q, want %q", byID.Plans[0].Title, plan.Title)
	}

	byEmail, err := repo.UserByEmail(ctx, "reader@example.com")
	if err != nil {
		t.Fatalf("UserByEmail: %v", err)
	}
	if byEmail.ID != user.ID {
		t.Errorf("ID = %d, want %d", byEmail.ID, user.ID)
	}

	if _, err := repo.UserByID(ctx, 9999); !errors.Is(err, ErrNotFound) {
		t.Errorf("UserByID(9999) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.UserByEmail(ctx, "nobody@example.com"); !errors.Is(err, ErrNotFound) {
		t.Errorf("UserByEmail(nobody) error = %v, want ErrNotFound", err)
	}
}

func TestEmailTaken(t *testing.T) {
	repo := testRepo(t)
	createUser(t, repo, "reader@example.com")

	taken, err := repo.EmailTaken(t.Context(), "reader@example.com")
	if err != nil {
		t.Fatalf("EmailTaken: %v", err)
	}
	if !taken {
		t.Error("EmailTaken(reader) = false, want true")
	}

	taken, err = repo.EmailTaken(t.Context(), "nobody@example.com")
	if err != nil {
		t.Fatalf("EmailTaken: %v", err)
	}
	if taken {
		t.Error("EmailTaken(nobody) = true, want false")
	}
}

func TestCreateUserWithTakenEmailIsConflict(t *testing.T) {
	repo := testRepo(t)
	createUser(t, repo, "reader@example.com")

	err := repo.CreateUser(t.Context(), &model.User{Email: "reader@example.com"})
	if !errors.Is(err, ErrConflict) {
		t.Errorf("CreateUser error = %v, want ErrConflict", err)
	}
}

func TestUpdateNotificationSettingsWritesOnlyTheGivenGroups(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	if err := repo.UpdateNotificationSettings(ctx, user.ID,
		&PushSettings{Enabled: true, Time: "07:30"},
		&EmailSettings{Enabled: true, Address: "digest@example.com", Time: "18:00"}); err != nil {
		t.Fatalf("UpdateNotificationSettings(both): %v", err)
	}

	if err := repo.UpdateNotificationSettings(ctx, user.ID, &PushSettings{Time: "08:00"}, nil); err != nil {
		t.Fatalf("UpdateNotificationSettings(push): %v", err)
	}

	got, err := repo.UserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("UserByID: %v", err)
	}
	if got.NotificationsEnabled {
		t.Error("NotificationsEnabled = true, want false")
	}
	if got.NotificationTime != "08:00" {
		t.Errorf("NotificationTime = %q, want %q", got.NotificationTime, "08:00")
	}
	if !got.EmailNotificationsEnabled {
		t.Error("the email group is left alone: EmailNotificationsEnabled = false, want true")
	}
	if got.NotificationEmail != "digest@example.com" {
		t.Errorf("NotificationEmail = %q, want %q", got.NotificationEmail, "digest@example.com")
	}
	if got.EmailNotificationTime != "18:00" {
		t.Errorf("EmailNotificationTime = %q, want %q", got.EmailNotificationTime, "18:00")
	}
	if got.Name != "Test User" {
		t.Errorf("Name = %q, want %q", got.Name, "Test User")
	}
	if got.Password != "hash" {
		t.Errorf("Password = %q, want %q", got.Password, "hash")
	}
}

func TestResetPasswordSignsTheUserOutEverywhere(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	other := createUser(t, repo, "other@example.com")
	token, err := repo.CreateSession(ctx, user.ID, time.Hour)
	if err != nil {
		t.Fatalf("CreateSession(user): %v", err)
	}
	otherToken, err := repo.CreateSession(ctx, other.ID, time.Hour)
	if err != nil {
		t.Fatalf("CreateSession(other): %v", err)
	}

	if err := repo.ResetPassword(ctx, user.ID, "new-hash"); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}

	got, err := repo.UserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("UserByID: %v", err)
	}
	if got.Password != "new-hash" {
		t.Errorf("Password = %q, want %q", got.Password, "new-hash")
	}
	if _, err := repo.SessionByToken(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Errorf("SessionByToken(user) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.SessionByToken(ctx, otherToken); err != nil {
		t.Errorf("other users stay signed in: SessionByToken(other): %v", err)
	}
}
