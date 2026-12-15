//go:build dev

package main

import (
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkg/errors"
	"github.com/spf13/afero"
	"gorm.io/gorm"

	"readwillbe/internal/auth"
	"readwillbe/internal/model"
	csvservice "readwillbe/internal/service/csv"
)

func seedDatabase(logger *slog.Logger, db *gorm.DB, fs afero.Fs) error {
	logger.Info("seeding database")

	// 1. Ensure Test User Exists
	var testUser model.User
	var users []model.User
	err := db.Where("email = ?", "testy@testicular.test").Limit(1).Find(&users).Error
	if err != nil {
		return errors.Wrap(err, "checking for test user")
	}

	if len(users) > 0 {
		testUser = users[0]
		logger.Info("test user already exists")
	} else {
		logger.Info("creating test user")
		hash, err := auth.NewDefaultHasher().Hash("password123")
		if err != nil {
			return errors.Wrap(err, "generating password hash")
		}

		testUser = model.User{
			Name:      "Testy",
			Email:     "testy@testicular.test",
			Password:  hash,
			CreatedAt: time.Now(),
		}

		if err := db.Create(&testUser).Error; err != nil {
			return errors.Wrap(err, "creating test user")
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
		return errors.Wrap(err, "reading test directory")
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
			return errors.Wrapf(err, "checking existence of plan %s", planTitle)
		}

		if existingPlanCount > 0 {
			logger.Info("plan already exists, skipping", "plan", planTitle)
			continue
		}

		logger.Info("seeding plan", "plan", planTitle, "file", filename)

		f, err := fs.Open(filepath.Join("test", filename))
		if err != nil {
			return errors.Wrapf(err, "opening file %s", filename)
		}

		readings, err := csvservice.ParseCSV(f)
		f.Close() // Close immediately after reading

		if err != nil {
			return errors.Wrapf(err, "parsing CSV %s", filename)
		}

		plan := model.Plan{
			Title:    planTitle,
			UserID:   testUser.ID,
			Readings: readings,
		}

		if err := db.Create(&plan).Error; err != nil {
			return errors.Wrapf(err, "creating plan %s", planTitle)
		}

		logger.Info("created plan", "plan", planTitle, "readings", len(readings))
	}

	return nil
}
