//go:build dev

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/afero"

	"github.com/jwhumphries/readwillbe/internal/auth"
	"github.com/jwhumphries/readwillbe/internal/model"
	"github.com/jwhumphries/readwillbe/internal/repository"
	csvservice "github.com/jwhumphries/readwillbe/internal/service/csv"
)

func seedDatabase(ctx context.Context, logger *slog.Logger, repo *repository.Repo, fs afero.Fs) error {
	logger.Info("seeding database")

	// 1. Ensure Test User Exists
	testUser, err := repo.UserByEmail(ctx, "testy@testicular.test")
	switch {
	case err == nil:
		logger.Info("test user already exists")
	case !errors.Is(err, repository.ErrNotFound):
		return fmt.Errorf("checking for test user: %w", err)
	default:
		logger.Info("creating test user")
		hash, err := auth.NewDefaultHasher().Hash("password123")
		if err != nil {
			return fmt.Errorf("generating password hash: %w", err)
		}

		testUser = model.User{
			Name:      "Testy",
			Email:     "testy@testicular.test",
			Password:  hash,
			CreatedAt: time.Now(),
		}

		if err := repo.CreateUser(ctx, &testUser); err != nil {
			return fmt.Errorf("creating test user: %w", err)
		}
		logger.Info("created test user", "email", testUser.Email, "password", "password123")
	}

	// 2. Seed Plans from test/ directory
	hasTestDir, err := afero.DirExists(fs, "test")
	if err != nil {
		return fmt.Errorf("checking test directory: %w", err)
	}
	if !hasTestDir {
		logger.Info("test directory not found, skipping plan seeding")
		return nil
	}
	files, err := afero.ReadDir(fs, "test")
	if err != nil {
		return fmt.Errorf("reading test directory: %w", err)
	}

	plans, err := repo.PlansForUser(ctx, testUser.ID)
	if err != nil {
		return fmt.Errorf("listing test user plans: %w", err)
	}
	existingPlans := make(map[string]bool, len(plans))
	for _, plan := range plans {
		existingPlans[plan.Title] = true
	}

	for _, file := range files {
		if file.IsDir() {
			continue
		}

		filename := file.Name()
		if !strings.HasPrefix(filename, "seed_") || !strings.HasSuffix(filename, ".csv") {
			continue
		}

		// Derive plan title: remove "seed_" prefix and ".csv" suffix
		planTitle := strings.TrimSuffix(strings.TrimPrefix(filename, "seed_"), ".csv")

		if existingPlans[planTitle] {
			logger.Info("plan already exists, skipping", "plan", planTitle)
			continue
		}

		logger.Info("seeding plan", "plan", planTitle, "file", filename)

		f, err := fs.Open(filepath.Join("test", filename))
		if err != nil {
			return fmt.Errorf("opening file %s: %w", filename, err)
		}

		readings, err := csvservice.ParseCSV(f)
		_ = f.Close() // Close immediately after reading

		if err != nil {
			return fmt.Errorf("parsing CSV %s: %w", filename, err)
		}

		plan := model.Plan{
			Title:  planTitle,
			UserID: testUser.ID,
		}

		if err := repo.CreatePlan(ctx, &plan, readings); err != nil {
			return fmt.Errorf("creating plan %s: %w", planTitle, err)
		}

		logger.Info("created plan", "plan", planTitle, "readings", len(readings))
	}

	return nil
}
