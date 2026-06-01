package store

import (
	"context"
	"database/sql"
	"time"
)

type RefreshTokenStore struct {
	db *sql.DB
}


type RefreshToken struct {
	Id        int64     `json:"id"`
	UserId    int64     `json:"userId"`
	TokenHash string    `json:"tokenHash"`
	ExpiresAt time.Time `json:"expiresAt"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}


type RefreshSession struct {
	UserId   int64
	UserType string
}


// CreateRefreshToken inserts a new secure hashed refresh token session into the storage layer.
// It maps database-generated metrics back into the provided struct reference model.
func (s *RefreshTokenStore) CreateRefreshToken(ctx context.Context, token *RefreshToken) error {
	query := `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)
		RETURNING id, created_at, updated_at;
	`

	// Enforce context tracking deadline to clean up hanging database engine resources
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	// Execute transaction and map automatic database metrics back into the model pointer
	err := s.db.QueryRowContext(
		ctx,
		query,
		token.UserId,    // Maps to user_id column
		token.TokenHash, // Maps to token_hash column
		token.ExpiresAt, // Maps to expires_at column
	).Scan(
		&token.Id,
		&token.CreatedAt,
		&token.UpdatedAt,
	)

	if err != nil {
		return err
	}

	return nil
}



// RotateSession verifies an active refresh token hash, ensures it hasn't expired,
// and extends its expiration date by the configured duration.
func (s *RefreshTokenStore) RotateSession(ctx context.Context, tokenHash string, extendBy time.Duration) (*RefreshSession, error) {
	// FIX: Use make_interval to explicitly cast a flat integer of seconds into a native PostgreSQL interval
	query := `
		UPDATE refresh_tokens rt
		SET expires_at = rt.expires_at + make_interval(secs => $1), updated_at = NOW()
		FROM users u
		WHERE rt.user_id = u.id 
		  AND rt.token_hash = $2 
		  AND rt.expires_at > NOW()
		RETURNING rt.user_id, u.user_type;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	// Extract the total seconds as a clean, simple integer (e.g., 24h becomes 86400)
	secondsParam := int64(extendBy.Seconds())

	var session RefreshSession
	err := s.db.QueryRowContext(
		ctx, 
		query, 
		secondsParam, // $1 (plain integer, no driver type magic involved)
		tokenHash,    // $2
	).Scan(
		&session.UserId,
		&session.UserType,
	)

	if err != nil {
		switch err {
		case sql.ErrNoRows:
			return nil, ErrNotFound
		default:
			return nil, err
		}
	}

	return &session, nil
}