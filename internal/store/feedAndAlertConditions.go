package store

import (
	"context"
	"database/sql"
	"time"
)

type FeedAndAlertConditionsStore struct {
	db *sql.DB
}


type FeedAndAlertCondition struct {
	Id                 int64          `json:"id"`
	TankId             int64          `json:"tankId"`
	ConditionName      string         `json:"conditionName"`
	ConditionType      string         `json:"conditionType"`
	SensorType         string         `json:"sensorType"`
	ComparisonOperator string         `json:"comparisonOperator"`
	ThresholdValue     float64        `json:"thresholdValue"`
	Recommendations    sql.NullString `json:"-"` // Hidden from native payload generation maps
	CreatedAt          time.Time      `json:"createdAt"`
	UpdatedAt          time.Time      `json:"updatedAt"`
}



// Create records the threshold tracking evaluation metrics rows within structural storage systems.
func (s *FeedAndAlertConditionsStore) CreateFeedOrAlertCondition(ctx context.Context, cond *FeedAndAlertCondition) error {
	query := `
		INSERT INTO feed_and_alert_conditions (
			tank_id, condition_name, condition_type, sensor_type, 
			comparison_operator, threshold_value, recommendations, created_at, updated_at
		) 
		VALUES ($1, $2, $3, $4, $5, $6, $7, NOW(), NOW())
		RETURNING id, created_at, updated_at;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	err := s.db.QueryRowContext(ctx, query,
		cond.TankId,
		cond.ConditionName,
		cond.ConditionType,
		cond.SensorType,
		cond.ComparisonOperator,
		cond.ThresholdValue,
		cond.Recommendations,
	).Scan(&cond.Id, &cond.CreatedAt, &cond.UpdatedAt)
	if err != nil {
		return err
	}

	return nil
}


// Delete purges a conditional monitoring configuration row from the ledger if it belongs to the verified tank owner.
func (s *FeedAndAlertConditionsStore) DeleteFeedOrAlertCondition(ctx context.Context, conditionId int64, tankId int64) error {
	query := `
		DELETE FROM feed_and_alert_conditions
		WHERE id = $1 AND tank_id = $2;
	`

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