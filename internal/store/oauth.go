package store

import (
	"context"
	"database/sql"
	"time"
	"errors"
)

type UserOAuthAccountStore struct {
	db *sql.DB
}

type UserOAuthAccount struct {
	Id                 int64     `json:"id"`
	UserId             int64     `json:"userId"`
	Provider           string    `json:"provider"`
	ProviderUserId     string    `json:"providerUserId"`
	LinkedDuringSignup bool      `json:"linkedDuringSignup"`
	CreatedAt          time.Time `json:"createdAt"`
	
	// Virtual field populated via JOIN scans during login lookups
	UserStatus         string    `json:"userStatus,omitempty"` 
}

// GetOAuthAccountByProviderDetails searches for a matching social registration record.
// It explicitly performs an INNER JOIN on the users table to fetch the 'status' in a single query.
func (s *UserOAuthAccountStore) GetOAuthAccountByProviderDetails(ctx context.Context, provider string, providerUserId string) (*UserOAuthAccount, error) {
	query := `
		SELECT uoa.id, uoa.user_id, uoa.provider, uoa.provider_user_id, uoa.linked_during_signup, uoa.created_at, u.status
		FROM user_oauth_accounts uoa
		INNER JOIN users u ON uoa.user_id = u.id
		WHERE uoa.provider = $1 AND uoa.provider_user_id = $2;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var account UserOAuthAccount
	err := s.db.QueryRowContext(ctx, query, provider, providerUserId).Scan(
		&account.Id,
		&account.UserId,
		&account.Provider,
		&account.ProviderUserId,
		&account.LinkedDuringSignup,
		&account.CreatedAt,
		&account.UserStatus, // Scanned directly from the users table join
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	return &account, nil
}

// CreateOAuthBaseUser provisions a fresh user profile in the system with an initial 'pending' state.
func (s *UserOAuthAccountStore) CreateOAuthBaseUser(ctx context.Context, user *User) error {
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

// CreateOAuthMapping permanently records the link tracking matrix parameters for the social login.
func (s *UserOAuthAccountStore) CreateOAuthMapping(ctx context.Context, account *UserOAuthAccount) error {
	query := `
		INSERT INTO user_oauth_accounts (user_id, provider, provider_user_id, linked_during_signup) 
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	return s.db.QueryRowContext(ctx, query, 
		account.UserId, 
		account.Provider, 
		account.ProviderUserId, 
		account.LinkedDuringSignup,
	).Scan(&account.Id, &account.CreatedAt)
}