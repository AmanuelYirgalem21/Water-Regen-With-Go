package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/lib/pq"
)

type UserStore struct {
	db *sql.DB
}

type User struct {
	Id           int64     `json:"id"`
	UserName     string    `json:"userName" omitempty:"true"`
	PhoneNumber  string    `json:"phoneNumber"`
	PasswordHash string    `json:"-"`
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
	var nullableUserName, nullablePasswordHash sql.NullString

	err := s.db.QueryRowContext(ctx, query, phoneNumber).Scan(
		&user.Id,
		&nullableUserName,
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
	if nullableUserName.Valid {
		user.UserName = nullableUserName.String
	} else {
		user.UserName = "" // Keeps it empty if pending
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

// CompletePendingUser updates a pending user's username and password hash, moving them to 'complete' status.
// It explicitly guards against hijacking by enforcing that the existing status must be 'pending'.
func (s *UserStore) CompletePendingUser(ctx context.Context, id int64, username, passwordHash string) (*User, error) {
	query := `
		UPDATE users
		SET username = $1, password_hash = $2, status = 'complete', updated_at = NOW()
		WHERE id = $3 AND status = 'pending'
		RETURNING id, username, phone_number, password_hash, status, user_type, created_at, updated_at;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var user User
	err := s.db.QueryRowContext(ctx, query, username, passwordHash, id).Scan(
		&user.Id,
		&user.UserName,
		&user.PhoneNumber,
		&user.PasswordHash,
		&user.Status,
		&user.UserType,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err != nil {
		// 1. Check for Postgres Unique Constraint Violations (e.g., username already exists)
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return nil, ErrConflict //  Transformed to your domain error
		}

		switch err {
		case sql.ErrNoRows:
			// If no row was found matching both the ID and 'pending' status, treat it as not found/unauthorized
			return nil, ErrNotFound
		default:
			return nil, err
		}
	}

	return &user, nil
}

// GetByUsername fetches an active profile using their registration username handle.
// It explicitly requires the profile status to be 'complete'.
func (s *UserStore) GetByUsername(ctx context.Context, username string) (*User, error) {
	query := `
		SELECT id, username, phone_number, password_hash, status, user_type, created_at, updated_at
		FROM users
		WHERE username = $1 AND status = 'complete';
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var user User
	err := s.db.QueryRowContext(ctx, query, username).Scan(
		&user.Id,
		&user.UserName,
		&user.PhoneNumber,
		&user.PasswordHash,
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

	return &user, nil
}

func (s *UserStore) GetById(ctx context.Context, id int64) (*User, error) {
	query := `
		SELECT id, username, phone_number, password_hash, status, user_type, created_at, updated_at
		FROM users
		WHERE id = $1;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var user User
	err := s.db.QueryRowContext(ctx, query, id).Scan(
		&user.Id,
		&user.UserName,
		&user.PhoneNumber,
		&user.PasswordHash,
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

	return &user, nil
}

func (s *UserStore) ResetPassword(ctx context.Context, id int64, newPasswordHash string) error {
	query := `
		UPDATE users
		SET password_hash = $1, updated_at = NOW()
		WHERE id = $2 AND status = 'complete';
	`
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	result, err := s.db.ExecContext(ctx, query, newPasswordHash, id)
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound // User doesn't exist or isn't status='complete'
	}

	return nil
}

// CreateOAuthBaseUser provisions a fresh user profile in the system with an initial 'pending' state.
func (s *UserStore) CreateOAuthBaseUser(ctx context.Context, user *User) error {
	query := `
		INSERT INTO users (status, user_type) 
		VALUES ('pending', 'normal_user') 
		RETURNING id, status, user_type, created_at, updated_at;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	return s.db.QueryRowContext(ctx, query).Scan(
		&user.Id,
		&user.Status,
		&user.UserType,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
}

// UpdateUserPhoneNumber patches an existing user's record with a verified phone number.
// It ensures that unique constraint violations (e.g., phone number already taken) are mapped to ErrConflict.
func (s *UserStore) UpdateUserPhoneNumber(ctx context.Context, id int64, phoneNumber string) error {
	query := `
		UPDATE users
		SET phone_number = $1, updated_at = NOW()
		WHERE id = $2;
	`
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	result, err := s.db.ExecContext(ctx, query, phoneNumber, id)
	if err != nil {
		// Catch unique constraint issues (e.g., phone_number unique constraint breach)
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return ErrConflict
		}
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}

	return nil
}

// DeleteUser completely purges an existing user profile record from the database using its primary identity key identifier.
func (s *UserStore) DeleteUser(ctx context.Context, id int64) error {
	query := `
		DELETE FROM users
		WHERE id = $1;
	`
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	result, err := s.db.ExecContext(ctx, query, id)
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}

	return nil
}

// GetAllCompletedNormalUsers fetches all active, completed 'normal_user' accounts.
// Since status is 'complete', username and password fields are guaranteed to be populated.
func (s *UserStore) GetAllCompletedNormalUsers(ctx context.Context, search string) ([]*User, error) {
	query := `
		SELECT id, username, phone_number, password_hash, status, user_type, created_at, updated_at
		FROM users
		WHERE user_type = 'normal_user' 
		  AND status = 'complete'
		  AND ($1 = '' OR username ILIKE '%' || $1 || '%' OR phone_number ILIKE '%' || $1 || '%')
		ORDER BY created_at DESC;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, query, strings.TrimSpace(search))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := []*User{}
	for rows.Next() {
		var user User

		// Directly scan into the struct fields. No NullString wrappers needed!
		err := rows.Scan(
			&user.Id,
			&user.UserName,
			&user.PhoneNumber,
			&user.PasswordHash,
			&user.Status,
			&user.UserType,
			&user.CreatedAt,
			&user.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}

		users = append(users, &user)
	}

	if err = rows.Err(); err != nil {
		return nil, err
	}

	return users, nil
}
