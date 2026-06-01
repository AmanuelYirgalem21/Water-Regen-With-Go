package store

import (
	"context"
	"database/sql"
	"time"
	"errors"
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


func (s *ResetTokenStore) GetPasswordResetTokenByHash(ctx context.Context, tokenHash string) (*ResetToken, error) {
	query := `
		SELECT id, token_hash, user_id, expires_at, created_at 
		FROM password_reset_tokens 
		WHERE token_hash = $1;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var token ResetToken
	err := s.db.QueryRowContext(ctx, query, tokenHash).Scan(
		&token.Id,
		&token.Token,
		&token.UserId,
		&token.ExpiresAt,
		&token.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	return &token, nil
}

func (s *ResetTokenStore) DeletePasswordResetTokenByUserId(ctx context.Context, userId int64) error {
	query := `
		DELETE FROM password_reset_tokens 
		WHERE user_id = $1;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	_, err := s.db.ExecContext(ctx, query, userId)
	return err
}