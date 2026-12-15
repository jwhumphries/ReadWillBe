package repository

import (
	"errors"
	"fmt"

	"gorm.io/gorm"

	"readwillbe/internal/model"
)

// GetUserByID returns the user with the given primary key, preloading their plans.
func GetUserByID(db *gorm.DB, id uint) (model.User, error) {
	var user model.User
	if err := db.Preload("Plans").First(&user, "id = ?", id).Error; err != nil {
		return user, fmt.Errorf("finding user: %w", err)
	}
	return user, nil
}

// UserExists reports whether a user with the given email is present in db.
func UserExists(email string, db *gorm.DB) bool {
	var user model.User
	err := db.First(&user, "email = ?", email).Error

	return !errors.Is(err, gorm.ErrRecordNotFound)
}

// GetUserByEmail returns the user with the given email address.
func GetUserByEmail(db *gorm.DB, email string) (model.User, error) {
	var user model.User
	err := db.First(&user, "email = ?", email).Error

	return user, err
}

// CreateUser inserts user into db.
func CreateUser(db *gorm.DB, user *model.User) error {
	return db.Create(user).Error
}
