package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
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
}

type AuthenticatedOAuthAccount struct {
	UserOAuthAccount        // Embeds all base OAuth fields cleanly
	UserStatus       string `json:"userStatus"`
	UserType         string `json:"userType"`
}

// GetOAuthAccountByProviderDetails searches for a matching social registration record.
// It explicitly performs an INNER JOIN on the users table to fetch the 'status' in a single query.
func (s *UserOAuthAccountStore) GetOAuthAccountByProviderDetails(ctx context.Context, provider string, providerUserId string) (*AuthenticatedOAuthAccount, error) {
	query := `
		SELECT uoa.id, uoa.user_id, uoa.provider, uoa.provider_user_id, uoa.linked_during_signup, uoa.created_at, u.status, u.user_type
		FROM user_oauth_accounts uoa
		INNER JOIN users u ON uoa.user_id = u.id
		WHERE uoa.provider = $1 AND uoa.provider_user_id = $2;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var account AuthenticatedOAuthAccount
	err := s.db.QueryRowContext(ctx, query, provider, providerUserId).Scan(
		&account.Id,
		&account.UserId,
		&account.Provider,
		&account.ProviderUserId,
		&account.LinkedDuringSignup,
		&account.CreatedAt,
		&account.UserStatus, // Scanned directly from the users table join
		&account.UserType,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	return &account, nil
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

func (s *UserOAuthAccountStore) RegisterNewOAuthUser(ctx context.Context, user *User, mapping *UserOAuthAccount) error {
	// Utilize your existing helper function to automatically handle Begin, Rollback, and Commit
	return withTx(s.db, ctx, func(tx *sql.Tx) error {

		// 1. Create the base user profile inside the users table using the transaction context
		userQuery := `
            INSERT INTO users (status, created_at) 
            VALUES ($1, now()) RETURNING id;`

		err := tx.QueryRowContext(ctx, userQuery, user.Status).Scan(&user.Id)
		if err != nil {
			return err // withTx catches this and rolls back automatically!
		}

		// 2. Link the generated User ID to our social mapping structure
		mapping.UserId = user.Id

		// 3. Insert the tracking mapping coordinates inside the user_oauth_accounts table
		mappingQuery := `
            INSERT INTO user_oauth_accounts (user_id, provider, provider_user_id, linked_during_signup, created_at)
            VALUES ($1, $2, $3, $4, now());`

		_, err = tx.ExecContext(ctx, mappingQuery, mapping.UserId, mapping.Provider, mapping.ProviderUserId, mapping.LinkedDuringSignup)
		if err != nil {
			return err // withTx catches this and rolls back automatically!
		}

		return nil // Everything passed! withTx will now commit safely
	})
}

// GetOAuthAccountByLocalUserID locates a social link map using our internal database User ID.
func (s *UserOAuthAccountStore) GetOAuthAccountByLocalUserID(ctx context.Context, provider string, userID int64) (*AuthenticatedOAuthAccount, error) {
    query := `
        SELECT uoa.id, uoa.user_id, uoa.provider, uoa.provider_user_id, uoa.linked_during_signup, uoa.created_at, u.status, u.user_type
        FROM user_oauth_accounts uoa
        INNER JOIN users u ON uoa.user_id = u.id
        WHERE uoa.provider = $1 AND uoa.user_id = $2;
    `

    ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
    defer cancel()

    var account AuthenticatedOAuthAccount
    err := s.db.QueryRowContext(ctx, query, provider, userID).Scan(
        &account.Id,
        &account.UserId,
        &account.Provider,
        &account.ProviderUserId,
        &account.LinkedDuringSignup,
        &account.CreatedAt,
        &account.UserStatus,
        &account.UserType,
    )
    if err != nil {
        if errors.Is(err, sql.ErrNoRows) {
            return nil, ErrNotFound
        }
        return nil, err
    }

    return &account, nil
}

// LinkOAuthToExistingUser inserts a social mapping row for an already active user record.
func (s *UserOAuthAccountStore) LinkOAuthToExistingUser(ctx context.Context, account *UserOAuthAccount) error {
    query := `
        INSERT INTO user_oauth_accounts (user_id, provider, provider_user_id, linked_during_signup, created_at) 
        VALUES ($1, $2, $3, $4, now())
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

// DeleteOAuthLink completely severs a third-party social link record from your system.
func (s *UserOAuthAccountStore) DeleteOAuthLink(ctx context.Context, userID int64, provider string) error {
    query := `
        DELETE FROM user_oauth_accounts 
        WHERE user_id = $1 AND provider = $2;
    `

    ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
    defer cancel()

    result, err := s.db.ExecContext(ctx, query, userID, provider)
    if err != nil {
        return err
    }

    rowsAffected, err := result.RowsAffected()
    if err != nil {
        return err
    }

    if rowsAffected == 0 {
        return ErrNotFound
    }

    return nil
}