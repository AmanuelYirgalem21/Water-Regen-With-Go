package store

import (
	"context"
	"database/sql"
	"time"
)

type HusbandryStore struct {
	db *sql.DB
}

// HusbandryFeed represents a child record of a feeding activity entry
type HusbandryFeed struct {
	Id              int64     `json:"id"`
	HusbandryDataId int64     `json:"husbandryDataId"`
	FeedType        *string   `json:"feedType"` // Pointer allows clean SQL NULL handling if needed
	FeedAmountKg    *float64  `json:"feedAmountKg"`
	CreatedAt       time.Time `json:"createdAt"`
}

// HusbandrySupplement represents a child record of a supplement application entry
type HusbandrySupplement struct {
	Id                    int64     `json:"id"`
	HusbandryDataId       int64     `json:"husbandryDataId"`
	SupplementName        *string   `json:"supplementName"`
	SupplementDosageGrams *float64  `json:"supplementDosageGrams"`
	CreatedAt             time.Time `json:"createdAt"`
}

// HusbandryData represents the parent checkpoint record containing environmental parameters
type HusbandryData struct {
	Id                   int64     `json:"id"`
	TankId               int64     `json:"tankId"`
	ObservationTimestamp time.Time `json:"observationTimestamp"`

	// Optional Water Quality Parameter Metrics (kept as pointers for clean NULL handling)
	WaterTemperatureCelsius *float64 `json:"waterTemperatureCelsius"`
	DissolvedOxygenMgPerL   *float64 `json:"dissolvedOxygenMgPerL"`
	PhValue                 *float64 `json:"phValue"`
	Nh4AmmoniaMgPerL        *float64 `json:"nh4AmmoniaMgPerL"`
	No2NitriteMgPerL        *float64 `json:"no2NitriteMgPerL"`
	AlkalinityMgPerL        *float64 `json:"alkalinityMgPerL"`

	// Operational Parameters
	IsCleaned bool `json:"isCleaned"`

	// Relational Collection Slices optimized using pointer array elements
	Feeds       []*HusbandryFeed       `json:"feeds"`
	Supplements []*HusbandrySupplement `json:"supplements"`

	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// CreateHusbandryRecord inserts a parent husbandry record and all conditionally attached array child items atomically
func (s *HusbandryStore) CreateHusbandryRecord(ctx context.Context, h *HusbandryData) error {
	// Utilizes your existing layout transaction manager helper function
	return withTx(s.db, ctx, func(tx *sql.Tx) error {
		
		// 1. Insert the parent water quality metrics telemetry anchor row
		parentQuery := `
			INSERT INTO husbandry_data (
				tank_id, observation_timestamp, water_temperature_celsius, 
				dissolved_oxygen_mg_per_l, ph_value, nh4_ammonia_mg_per_l, 
				no2_nitrite_mg_per_l, alkalinity_mg_per_l, is_cleaned
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			RETURNING id, created_at, updated_at;
		`

		err := tx.QueryRowContext(ctx, parentQuery,
			h.TankId,
			h.ObservationTimestamp,
			h.WaterTemperatureCelsius,
			h.DissolvedOxygenMgPerL,
			h.PhValue,
			h.Nh4AmmoniaMgPerL,
			h.No2NitriteMgPerL,
			h.AlkalinityMgPerL,
			h.IsCleaned,
		).Scan(&h.Id, &h.CreatedAt, &h.UpdatedAt)

		if err != nil {
			return err
		}

		// 2. Insert feeding logs if array items exist
		if len(h.Feeds) > 0 {
			feedQuery := `
				INSERT INTO husbandry_feeds (husbandry_data_id, feed_type, feed_amount_kg)
				VALUES ($1, $2, $3)
				RETURNING id, created_at;
			`
			for _, f := range h.Feeds {
				err = tx.QueryRowContext(ctx, feedQuery, h.Id, f.FeedType, f.FeedAmountKg).Scan(&f.Id, &f.CreatedAt)
				if err != nil {
					return err
				}
				f.HusbandryDataId = h.Id
			}
		}

		// 3. Insert supplement application rows if array items exist
		if len(h.Supplements) > 0 {
			suppQuery := `
				INSERT INTO husbandry_supplements (husbandry_data_id, supplement_name, supplement_dosage_grams)
				VALUES ($1, $2, $3)
				RETURNING id, created_at;
			`
			for _, sup := range h.Supplements {
				err = tx.QueryRowContext(ctx, suppQuery, h.Id, sup.SupplementName, sup.SupplementDosageGrams).Scan(&sup.Id, &sup.CreatedAt)
				if err != nil {
					return err
				}
				sup.HusbandryDataId = h.Id
			}
		}

		// Transaction commits automatically if closure returns nil
		return nil
	})
}