package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var (
	ErrNotFound          = errors.New("resource not found")
	ErrConflict          = errors.New("resource already exists")
	ErrDuplicateEmail    = errors.New("email already in use")
	ErrDuplicateUsername = errors.New("username already in use")
	QueryTimeoutDuration = time.Second * 5
)

type Storage struct {
	Auth interface {
		CreateVerificationCode(context.Context, *VerificationCode) error
		GetVerificationCodeByPhoneAndType(context.Context, string, string) (*VerificationCode, error)
		DeleteVerificationCodeByPhoneAndType(context.Context, string, string) error
	}
	Users interface {
		GetByPhone(context.Context, string) (*User, error)
		CreatePendingUser(context.Context, *User) error
		CompletePendingUser(context.Context, int64, string, string) (*User, error)
		GetByUsername(context.Context, string) (*User, error)
		GetById(context.Context, int64) (*User, error)
		ResetPassword(context.Context, int64, string) error
		CreateOAuthBaseUser(context.Context, *User) error
		UpdateUserPhoneNumber(context.Context, int64, string) error
		DeleteUser(context.Context, int64) error
		GetAllCompletedNormalUsers(context.Context, string) ([]*User, error)
	}
	RefreshTokens interface {
		CreateRefreshToken(context.Context, *RefreshToken) error
		RotateSession(context.Context, string, time.Duration) (*RefreshSession, error)
	}
	ResetTokens interface {
		CreatePasswordResetToken(context.Context, *ResetToken) error
		GetPasswordResetTokenByHash(context.Context, string) (*ResetToken, error)
		DeletePasswordResetTokenByUserId(context.Context, int64) error
	}
	OAuth interface {
		GetOAuthAccountByProviderDetails(context.Context, string, string) (*AuthenticatedOAuthAccount, error)
		CreateOAuthMapping(context.Context, *UserOAuthAccount) error
		RegisterNewOAuthUser(ctx context.Context, user *User, mapping *UserOAuthAccount) error
		GetOAuthAccountByLocalUserID(context.Context, string, int64) (*AuthenticatedOAuthAccount, error)
		LinkOAuthToExistingUser(context.Context, *UserOAuthAccount) error
		DeleteOAuthLink(context.Context, int64, string) error
	}
	Tanks interface {
		CreateWithInitialHusbandryData(context.Context, *TankAtCreation) error
		DeleteTank(context.Context, int64, int64) error
		GetUserTanksWithHistory(context.Context, int64) ([]*TankWithHusbandryHistory, error)
		GetByTankAndUserId(context.Context, int64, int64) (*TankWithHusbandryHistory, error)
		UpdateTank(context.Context, *Tank) error
		GetTankConditionsAggregation(context.Context, int64) (*TankConditionsAggregation, error)
	}
	Husbandry interface {
		CreateHusbandryRecord(context.Context, *HusbandryData) error
	}
	EstimatedHarvests interface {
		InsertEstimatedHarvest(context.Context, *EstimatedHarvest) error
		GetHarvestSummaryMetrics(context.Context, int64, int64, time.Time, time.Time) (*HarvestSummaryReport, error)
		GetTankAquacultureOverView(context.Context, int64, int64, time.Time, time.Time, bool, bool) (*TankAnalyticsReport, error)
	}
	FeedAndAlertConditions interface {
		CreateFeedOrAlertCondition(context.Context, *FeedAndAlertCondition) error
		Delete(context.Context, int64, int64) error
	}
	RecurringConditions interface {
		CreateRecurringCondition(ctx context.Context, cond *RecurringCondition) error
		Delete(ctx context.Context, conditionId int64, tankId int64) error
	}
	FeedIncreaseConditions interface {
		CreateFeedIncreaseCondition(ctx context.Context, cond *FeedIncreaseCondition) error
		Delete(ctx context.Context, conditionId int64, tankId int64) error
	}
}

func NewStorage(db *sql.DB) Storage {
	return Storage{
		Auth:                   &AuthStore{db},
		Users:                  &UserStore{db},
		RefreshTokens:          &RefreshTokenStore{db},
		ResetTokens:            &ResetTokenStore{db},
		OAuth:                  &UserOAuthAccountStore{db},
		Tanks:                  &TankStore{db},
		Husbandry:              &HusbandryStore{db},
		EstimatedHarvests:      &HarvestStore{db},
		FeedAndAlertConditions: &FeedAndAlertConditionsStore{db},
		RecurringConditions:    &RecurringConditionStore{db},     // Added
		FeedIncreaseConditions: &FeedIncreaseConditionsStore{db}, // Added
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
