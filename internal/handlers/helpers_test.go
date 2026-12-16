package handlers

import (
	"encoding/json"
	"reflect"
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

func createTestPlan(t *testing.T, repo *repository.Repo, user *model.User, title string) *model.Plan {
	t.Helper()
	plan := &model.Plan{
		Title:  title,
		UserID: user.ID,
		Status: "active",
	}

	if err := repo.CreatePlan(t.Context(), plan, nil); err != nil {
		t.Fatalf("CreatePlan(%q): %v", title, err)
	}

	return plan
}

func createTestReading(t *testing.T, repo *repository.Repo, plan *model.Plan, content string, date time.Time) *model.Reading {
	t.Helper()
	readings := []model.Reading{{Content: content, Date: date, DateType: model.DateTypeDay, Status: model.StatusPending}}
	if err := repo.EditPlan(t.Context(), plan.ID, repository.PlanEdit{Title: plan.Title, Create: readings}); err != nil {
		t.Fatalf("EditPlan creating %q: %v", content, err)
	}
	return &readings[0]
}

// assertJSONEq reports an error unless got and want are equivalent JSON.
func assertJSONEq(t *testing.T, want, got string) {
	t.Helper()
	var w, g any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("want %q is not JSON: %v", want, err)
	}
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		t.Errorf("got %q is not JSON: %v", got, err)
		return
	}
	if !reflect.DeepEqual(g, w) {
		t.Errorf("JSON = %s, want %s", got, want)
	}
}
