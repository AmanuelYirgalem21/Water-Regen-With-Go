package store

import (
	"context"
	"database/sql"
	"time"
)

type RecurringCondition struct {
	Id                  int64     `json:"id"`
	TankId              int64     `json:"tankId"`
	ConditionName       string    `json:"conditionName"`
	RecurrenceValue     int       `json:"recurrenceValue"`
	RecurrenceUnit      string    `json:"recurrenceUnit"`
	EndDate             time.Time `json:"endDate"`
	NotificationMessage string    `json:"notificationMessage"`
	CreatedAt           time.Time `json:"createdAt"`
	UpdatedAt           time.Time `json:"updatedAt"`
}

type RecurringConditionStore struct {
	db *sql.DB
}

// Create records a fresh automated temporal notification rule script row into storage systems.
func (s *RecurringConditionStore) CreateRecurringCondition(ctx context.Context, cond *RecurringCondition) error {
	query := `
		INSERT INTO recurring_conditions (
			tank_id, condition_name, recurrence_value, recurrence_unit, 
			end_date, notification_message, created_at, updated_at
		) 
		VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		RETURNING id, created_at, updated_at;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	err := s.db.QueryRowContext(ctx, query,
		cond.TankId,
		cond.ConditionName,
		cond.RecurrenceValue,
		cond.RecurrenceUnit,
		cond.EndDate,
		cond.NotificationMessage,
	).Scan(&cond.Id, &cond.CreatedAt, &cond.UpdatedAt)
	if err != nil {
		return err
	}

	return nil
}

// Delete purges a recurring schedule row from the ledger if it belongs to the verified tank owner.
func (s *RecurringConditionStore) Delete(ctx context.Context, conditionId int64, tankId int64) error {
	query := `DELETE FROM recurring_conditions WHERE id = $1 AND tank_id = $2;`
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
