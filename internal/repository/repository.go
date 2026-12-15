// Package repository is the persistence layer over SQLite and GORM. It is the
// only package that imports gorm.
package repository

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"readwillbe/internal/model"
)

// ErrNotFound is returned when a requested row does not exist.
var ErrNotFound = errors.New("not found")

// ErrConflict is returned when a write collides with a unique constraint.
var ErrConflict = errors.New("conflict")

// mapErr turns gorm's errors into the repository's sentinels.
func mapErr(err error) error {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return ErrNotFound
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return ErrConflict
	}
	return err
}

// Repo provides all database operations.
type Repo struct {
	db *gorm.DB
}

// models are the tables Open migrates.
func models() []any {
	return []any{&model.User{}, &model.Plan{}, &model.Reading{}, &model.PushSubscription{}, &model.Session{}}
}

// Open opens the SQLite database at path, creating it if needed, and
// migrates the schema. Use ":memory:" for tests.
func Open(path string) (*Repo, error) {
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil { //nolint:forbidigo // SQLite opens path on the real disk, so its directory must exist there
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}
	db, err := gorm.Open(gormlite.Open(path), &gorm.Config{
		Logger:         logger.Default.LogMode(logger.Silent),
		TranslateError: true,
	})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("access connection pool: %w", err)
	}
	// One connection: SQLite has a single writer, and a second connection to
	// ":memory:" would see a separate, empty database.
	sqlDB.SetMaxIdleConns(1)
	sqlDB.SetMaxOpenConns(1)
	if path != ":memory:" {
		sqlDB.SetConnMaxLifetime(time.Hour)
	}
	if err := enableSoftDelete(db, models()...); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	if err := migrate(db); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
	}
	return &Repo{db: db}, nil
}

// Close releases the database connections.
func (r *Repo) Close() error {
	sqlDB, err := r.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// migrate brings the schema up to date and runs any one-time data backfills.
func migrate(db *gorm.DB) error {
	migrator := db.Migrator()

	// Email used to share the push notification time. When its own column is
	// first added, seed it from that time so existing digests keep arriving.
	backfillEmailTime := migrator.HasTable(&model.User{}) &&
		!migrator.HasColumn(&model.User{}, "EmailNotificationTime")

	if err := db.AutoMigrate(models()...); err != nil {
		return fmt.Errorf("auto-migrating schema: %w", err)
	}

	if backfillEmailTime {
		if err := db.Exec("UPDATE users SET email_notification_time = notification_time").Error; err != nil {
			return fmt.Errorf("backfilling email notification time: %w", err)
		}
	}

	return nil
}

// enableSoftDelete gives every model with a DeletedAt field the soft delete
// that embedding gorm.Model used to provide: queries skip rows with
// deleted_at set, and Delete sets deleted_at instead of removing the row.
// The models keep a plain *time.Time so that package model needs no gorm.
func enableSoftDelete(db *gorm.DB, values ...any) error {
	for _, v := range values {
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(v); err != nil {
			return fmt.Errorf("parse schema of %T: %w", v, err)
		}
		field := stmt.Schema.LookUpField("DeletedAt")
		if field == nil {
			continue
		}
		s := stmt.Schema
		s.QueryClauses = append(s.QueryClauses, gorm.SoftDeleteQueryClause{Field: field})
		s.UpdateClauses = append(s.UpdateClauses, gorm.SoftDeleteUpdateClause{Field: field})
		s.DeleteClauses = append(s.DeleteClauses, gorm.SoftDeleteDeleteClause{Field: field})
	}
	return nil
}

// DB returns the underlying connection while callers move onto Repo methods.
func (r *Repo) DB() *gorm.DB {
	return r.db
}
