package store

import (
	"context"
	"database/sql"
	"time"
)

type FeedIncreaseCondition struct {
	Id                    int64     `json:"id"`
	TankId                int64     `json:"tankId"`
	ConditionName         string    `json:"conditionName"`
	StartHour             int       `json:"startHour"`
	RecommendationsPerDay int       `json:"recommendationsPerDay"`
	CreatedAt             time.Time `json:"createdAt"`
	UpdatedAt             time.Time `json:"updatedAt"`
}

type FeedIncreaseConditionsStore struct {
	db *sql.DB
}

// Create persists a fresh feed scheduling adjustments profile rule into your database.
func (s *FeedIncreaseConditionsStore) CreateFeedIncreaseCondition(ctx context.Context, cond *FeedIncreaseCondition) error {
	query := `
		INSERT INTO feed_increase_conditions (
			tank_id, condition_name, start_hour, 
			recommendations_per_day, created_at, updated_at
		) 
		VALUES ($1, $2, $3, $4, NOW(), NOW())
		RETURNING id, created_at, updated_at;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	err := s.db.QueryRowContext(ctx, query,
		cond.TankId,
		cond.ConditionName,
		cond.StartHour,
		cond.RecommendationsPerDay,
	).Scan(&cond.Id, &cond.CreatedAt, &cond.UpdatedAt)
	if err != nil {
		return err
	}

	return nil
}

// Delete purges a feed increase frequency optimization row if it matches the valid tank context.
func (s *FeedIncreaseConditionsStore) Delete(ctx context.Context, conditionId int64, tankId int64) error {
	query := `DELETE FROM feed_increase_conditions WHERE id = $1 AND tank_id = $2;`
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	result, err := s.db.ExecContext(ctx, query, conditionId, tankId)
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
