package store

import (
	"context"
	"database/sql"
	"time"
)

type AuthStore struct {
	db *sql.DB
}

type VerificationCode struct {
	Id          int64     `json:"id"`
	PhoneNumber string    `json:"phoneNumber"`
	Code        string    `json:"-"`
	ExpiresAt   time.Time `json:"expiresAt"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type RefreshToken struct {
	Id        int64     `json:"id"`
	UserId    int64     `json:"userId"`
	TokenHash string    `json:"tokenHash"`
	ExpiresAt time.Time `json:"expiresAt"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (s *AuthStore) CreateVerificationCode(ctx context.Context, code *VerificationCode) error {
	// The UPSERT query:
	// If the phone_number conflicts, it leaves created_at alone,
	// updates the dynamic fields, and refreshes updated_at to NOW().
	query := `
		INSERT INTO verification_codes (phone_number, code, expires_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (phone_number) 
		DO UPDATE SET 
			code = EXCLUDED.code,
			expires_at = EXCLUDED.expires_at,
			updated_at = NOW()
		RETURNING id, created_at, updated_at;
	`

	// Context with timeout to prevent hung database connections
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	// Execute and scan the database values back into the struct
	err := s.db.QueryRowContext(
		ctx,
		query,
		code.PhoneNumber,
		code.Code,
		code.ExpiresAt,
	).Scan(&code.Id, &code.CreatedAt, &code.UpdatedAt)

	if err != nil {
		return err
	}

	return nil
}

// GetVerificationCodeByPhone fetches an existing code tracking record if available.
// If no record exists, it returns sql.ErrNoRows cleanly.
func (s *AuthStore) GetVerificationCodeByPhone(ctx context.Context, phoneNumber string) (*VerificationCode, error) {
	query := `
		SELECT id, phone_number, code, expires_at, created_at, updated_at 
		FROM verification_codes 
		WHERE phone_number = $1;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var vc VerificationCode
	err := s.db.QueryRowContext(ctx, query, phoneNumber).Scan(
		&vc.Id,
		&vc.PhoneNumber,
		&vc.Code,
		&vc.ExpiresAt,
		&vc.CreatedAt,
		&vc.UpdatedAt,
	)
	if err != nil {
		switch err {
		case sql.ErrNoRows:
			return nil, ErrNotFound
		default:
			return nil, err
		}
	}

	return &vc, nil
}

// DeleteVerificationCodeByPhone completely wipes out the token entry to protect against replay vectors.
func (s *AuthStore) DeleteVerificationCodeByPhone(ctx context.Context, phoneNumber string) error {
	query := `DELETE FROM verification_codes WHERE phone_number = $1;`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	_, err := s.db.ExecContext(ctx, query, phoneNumber)
	return err
}
