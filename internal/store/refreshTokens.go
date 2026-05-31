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