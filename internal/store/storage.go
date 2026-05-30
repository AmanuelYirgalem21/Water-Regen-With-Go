package store

import (
	"database/sql"
	"errors"
	"time"
	"context"
)

var (
	ErrNotFound          = errors.New("resource not found")
	ErrConflict          = errors.New("resource already exists")
	ErrDuplicateEmail    = errors.New("email already in use")
	ErrDuplicateUsername = errors.New("username already in use")
	QueryTimeoutDuration = time.Second * 5
)

type Storage struct {
	
}

func NewStorage(db *sql.DB) Storage {
	return Storage{

	}
}


func withTx(db *sql.DB, ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
}