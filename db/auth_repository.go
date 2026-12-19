package db

import (
	"errors"

	"github.com/jmoiron/sqlx"
)

// ErrUsernameTaken is CreateUser's error for a username another user has.
var ErrUsernameTaken = errors.New("username is taken")

type UserAuth struct {
	PasswordHash string `db:"password_hash"`
	ID           string `db:"id"`
}

type AuthQuerier interface {
	GetUserForLogin(username string) (UserAuth, error)
	CreateUser(name string, username string, passwordHash string) (string, error)
}

type AuthRepository struct {
	db *sqlx.DB
}

func NewAuthRepository(db *sqlx.DB) *AuthRepository {
	return &AuthRepository{db}
}

// GetUserForLogin returns the user with the username, in any case.
func (r *AuthRepository) GetUserForLogin(username string) (UserAuth, error) {
	var user UserAuth
	err := r.db.Get(&user, "SELECT id, password_hash FROM public.user WHERE lower(username) = lower($1)", username)
	return user, err
}

// CreateUser adds a user and returns their ID, or ErrUsernameTaken when
// another user has the username, in any case.
func (r *AuthRepository) CreateUser(name string, username string, passwordHash string) (string, error) {
	var id string
	err := r.db.Get(&id, `INSERT INTO "user" (name, username, password_hash)
    VALUES ($1, $2, $3)
RETURNING
    id`, name, username, passwordHash)

	if isPQError(err, uniqueViolation) {
		return "", ErrUsernameTaken
	}

	return id, err
}
