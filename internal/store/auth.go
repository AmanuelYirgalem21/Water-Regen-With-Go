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
	CodeType    string    `json:"codeType"`
	ExpiresAt   time.Time `json:"expiresAt"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}


func (s *AuthStore) CreateVerificationCode(ctx context.Context, code *VerificationCode) error {
    // FIX: Updated ON CONFLICT target to evaluate both columns (phone_number, code_type)
    query := `
        INSERT INTO verification_codes (phone_number, code, code_type, expires_at)
        VALUES ($1, $2, $3, $4)
        ON CONFLICT (phone_number, code_type) 
        DO UPDATE SET 
            code = EXCLUDED.code,
            expires_at = EXCLUDED.expires_at,
            updated_at = NOW()
        RETURNING id, created_at, updated_at;
    `

    ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
    defer cancel()

    err := s.db.QueryRowContext(
        ctx,
        query,
        code.PhoneNumber,
        code.Code,
        code.CodeType,
        code.ExpiresAt,
    ).Scan(&code.Id, &code.CreatedAt, &code.UpdatedAt)

    if err != nil {
        return err
    }

    return nil
}


func (s *AuthStore) GetVerificationCodeByPhoneAndType(ctx context.Context, phoneNumber string, codeType string) (*VerificationCode, error) {
	// Updated query to filter on both phone_number and code_type
	query := `
		SELECT id, phone_number, code, code_type, expires_at, created_at, updated_at 
		FROM verification_codes 
		WHERE phone_number = $1 AND code_type = $2;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var vc VerificationCode
	
	// Scan the updated row data (make sure your VerificationCode struct has a CodeType field!)
	err := s.db.QueryRowContext(ctx, query, phoneNumber, codeType).Scan(
		&vc.Id,
		&vc.PhoneNumber,
		&vc.Code,
		&vc.CodeType, // Ensure you capture the new enum column data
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

func (s *AuthStore) DeleteVerificationCodeByPhoneAndType(ctx context.Context, phoneNumber string, codeType string) error {
	query := `
		DELETE FROM verification_codes 
		WHERE phone_number = $1 AND code_type = $2;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	_, err := s.db.ExecContext(ctx, query, phoneNumber, codeType)
	return err
}