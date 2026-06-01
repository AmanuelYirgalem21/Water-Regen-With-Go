package store

import (
	"context"
	"database/sql"
	"time"
)

type ResetTokenStore struct {
	db *sql.DB
}


type ResetToken struct {
	Id          int64     `json:"id"`
	UserId      int64     `json:"userId"`
	Token       string    `json:"token"`
	ExpiresAt   time.Time `json:"expiresAt"`
	CreatedAt   time.Time `json:"createdAt"`
}


func (s *ResetTokenStore) CreatePasswordResetToken(ctx context.Context, token *ResetToken) error {
	query := `
		INSERT INTO password_reset_tokens (token_hash, user_id, expires_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id) 
		DO UPDATE SET token_hash = EXCLUDED.token_hash, expires_at = EXCLUDED.expires_at, created_at = NOW();
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	_, err := s.db.ExecContext(ctx, query, token.Token, token.UserId, token.ExpiresAt)
	return err
}