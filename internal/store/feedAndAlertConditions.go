package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type FeedAndAlertConditionsStore struct {
	db *sql.DB
}