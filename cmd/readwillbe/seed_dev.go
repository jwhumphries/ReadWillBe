//go:build dev

package main

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/afero"

	"readwillbe/internal/auth"
	"readwillbe/internal/model"
	"readwillbe/internal/repository"
	csvservice "readwillbe/internal/service/csv"
)

func seedDatabase(ctx context.Context, logger *slog.Logger, repo *repository.Repo, fs afero.Fs) error {
	db := repo.DB().WithContext(ctx)
	logger.Info("seeding database")

	// 1. Ensure Test User Exists
	var testUser model.User
	var users []model.User
	err := db.Where("email = ?", "testy@testicular.test").Limit(1).Find(&users).Error
	if err != nil {
		return fmt.Errorf("checking for test user: %w", err)
	}

	if len(users) > 0 {
		testUser = users[0]
		logger.Info("test user already exists")
	} else {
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

		if err := db.Create(&testUser).Error; err != nil {
			return fmt.Errorf("creating test user: %w", err)
		}
		logger.Info("created test user", "email", testUser.Email, "password", "password123")
	}

	// 2. Seed Plans from test/ directory
	files, err := afero.ReadDir(fs, "test")
	if err != nil {
		if _, statErr := fs.Stat("test"); statErr != nil {
			logger.Info("test directory not found, skipping plan seeding")
			return nil
		}
		return fmt.Errorf("reading test directory: %w", err)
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

		// Check if plan already exists
		var existingPlanCount int64
		if err := db.Model(&model.Plan{}).Where("user_id = ? AND title = ?", testUser.ID, planTitle).Count(&existingPlanCount).Error; err != nil {
			return fmt.Errorf("checking existence of plan %s: %w", planTitle, err)
		}

		if existingPlanCount > 0 {
			logger.Info("plan already exists, skipping", "plan", planTitle)
			continue
		}

		logger.Info("seeding plan", "plan", planTitle, "file", filename)

		f, err := fs.Open(filepath.Join("test", filename))
		if err != nil {
			return fmt.Errorf("opening file %s: %w", filename, err)
		}

		readings, err := csvservice.ParseCSV(f)
		f.Close() // Close immediately after reading

		if err != nil {
			return fmt.Errorf("parsing CSV %s: %w", filename, err)
		}

		plan := model.Plan{
			Title:    planTitle,
			UserID:   testUser.ID,
			Readings: readings,
		}

		if err := db.Create(&plan).Error; err != nil {
			return fmt.Errorf("creating plan %s: %w", planTitle, err)
		}

		logger.Info("created plan", "plan", planTitle, "readings", len(readings))
	}

	return nil
}
