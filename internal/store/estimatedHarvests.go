package store

import (
	"context"
	"database/sql"
	"time"
)

type HarvestStore struct {
	db *sql.DB
}

// EstimatedHarvest maps directly to the estimated_harvests database table matrix
type EstimatedHarvest struct {
	Id                       int64     `json:"id"`
	TankId                   int64     `json:"tankId"`
	
	// Parsed system boundaries derived from client parameters
	RangeStart               time.Time `json:"rangeStart"`
	RangeEnd                 time.Time `json:"rangeEnd"`
	
	Fcr                      float64   `json:"fcr"`                      // Single decimal digit optimization
	AvgBodyWeightGrams       float64   `json:"avgBodyWeightGrams"`       // Entered by user
	FeedAddedKg              float64   `json:"feedAddedKg"`              // Entered by user
	LastWeekShrimpWeightKg   float64   `json:"lastWeekShrimpWeightKg"`   // Entered by user
	
	EstimatedCountPcs        int64     `json:"estimatedCountPcs"`        // Computation result output
	EstimatedHarvestKg       float64   `json:"estimatedHarvestKg"`       // Computation result output
	
	CreatedAt                time.Time `json:"createdAt"`
	UpdatedAt                time.Time `json:"updatedAt"`
}

// Insert persists a freshly calculated estimated harvest projection matrix into PostgreSQL
func (s *HarvestStore) InsertEstimatedHarvest(ctx context.Context, h *EstimatedHarvest) error {
	query := `
		INSERT INTO estimated_harvests (
			tank_id, range_start, range_end, fcr, 
			avg_body_weight_grams, feed_added_kg, last_week_shrimp_weight_kg,
			estimated_count_pcs, estimated_harvest_kg
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at, updated_at;
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	err := s.db.QueryRowContext(ctx, query,
		h.TankId,
		h.RangeStart,
		h.RangeEnd,
		h.Fcr,
		h.AvgBodyWeightGrams,
		h.FeedAddedKg,
		h.LastWeekShrimpWeightKg,
		h.EstimatedCountPcs,
		h.EstimatedHarvestKg,
	).Scan(&h.Id, &h.CreatedAt, &h.UpdatedAt)
	
	if err != nil {
		return err
	}

	return nil
}