package store

import (
	"context"
	"database/sql"
	"time"
)

type UserStore struct {
	db *sql.DB
}

type User struct {
	Id           int64     `json:"id"`
	Username     string    `json:"username" omitempty:"true"`
	PhoneNumber  string    `json:"phoneNumber"`
	PasswordHash string    `json:"passwordHash"`
	Status       string    `json:"status"`
	UserType     string    `json:"userType"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

func (s *UserStore) GetByPhone(ctx context.Context, phoneNumber string) (*User, error) {
	query := `
		SELECT id, username, phone_number, password_hash, status, user_type, created_at, updated_at
		FROM users
		WHERE phone_number = $1;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var user User
	// Use sql.NullString to safely collect nullable database strings without crashing Go
	var nullableUsername, nullablePasswordHash sql.NullString

	err := s.db.QueryRowContext(ctx, query, phoneNumber).Scan(
		&user.Id,
		&nullableUsername,
		&user.PhoneNumber,
		&nullablePasswordHash,
		&user.Status,
		&user.UserType,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err != nil {
		switch err {
		case sql.ErrNoRows:
			return nil, ErrNotFound
		default:
			return nil, err
		}
	}

	// Safely unpack the values into your plain string struct properties
	if nullableUsername.Valid {
		user.Username = nullableUsername.String
	} else {
		user.Username = "" // Keeps it empty if pending
	}

	if nullablePasswordHash.Valid {
		user.PasswordHash = nullablePasswordHash.String
	} else {
		user.PasswordHash = "" // Keeps it empty if pending
	}

	return &user, nil
}

// CreatePendingUser inserts a new user record with a status of 'pending'.
// It skips username and password_hash since those are collected in the final step.
func (s *UserStore) CreatePendingUser(ctx context.Context, user *User) error {
	// We only insert phone_number, status, and user_type.
	// username and password_hash stay NULL in the database for now.
	query := `
		INSERT INTO users (phone_number, status, user_type)
		VALUES ($1, $2, $3)
		RETURNING id, created_at, updated_at;
	`

	// Enforce context tracking deadline to clean up hanging resources
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	// Execute transaction and map automatic database metrics back into the model pointer
	err := s.db.QueryRowContext(
		ctx,
		query,
		user.PhoneNumber,
		user.Status,   // will pass "pending"
		user.UserType, // will pass "normal_user"
	).Scan(
		&user.Id,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err != nil {
		return err
	}

	return nil
}
