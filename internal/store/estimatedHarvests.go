package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type HarvestStore struct {
	db *sql.DB
}

// EstimatedHarvest maps directly to the estimated_harvests database table matrix
type EstimatedHarvest struct {
	Id     int64 `json:"id"`
	TankId int64 `json:"tankId"`

	// Parsed system boundaries derived from client parameters
	RangeStart time.Time `json:"rangeStart"`
	RangeEnd   time.Time `json:"rangeEnd"`

	Fcr                    float64 `json:"fcr"`                    // Single decimal digit optimization
	AvgBodyWeightGrams     float64 `json:"avgBodyWeightGrams"`     // Entered by user
	FeedAddedKg            float64 `json:"feedAddedKg"`            // Entered by user
	LastWeekShrimpWeightKg float64 `json:"lastWeekShrimpWeightKg"` // Entered by user

	EstimatedCountPcs  int64   `json:"estimatedCountPcs"`  // Computation result output
	EstimatedHarvestKg float64 `json:"estimatedHarvestKg"` // Computation result output

	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// HarvestSummaryReport represents the aggregated matrix returned to the handler
type HarvestSummaryReport struct {
	DaysSinceCreation      int64   `json:"daysSinceCreation"`
	AverageBodyWeightGrams float64 `json:"averageBodyWeightGrams"`
	TotalFeedAddedKg       float64 `json:"totalFeedAddedKg"`
	LastWeekShrimpWeightKg float64 `json:"lastWeekShrimpWeightKg"`
}

// TelemetryMetrics represents water quality averages
type TelemetryMetrics struct {
	Ph               float64 `json:"ph"`
	DissolvedOxygen  float64 `json:"dissolvedOxygen"`
	Alkalinity       float64 `json:"alkalinity"`
	Nh4Ammonia       float64 `json:"nh4Ammonia"`
	No2Nitrite       float64 `json:"no2Nitrite"`
	WaterTemperature float64 `json:"waterTemperature"`
}

// TelemetryFeeding represents optional nutritional aggregations
type TelemetryFeeding struct {
	TotalFeedAmountKg          float64 `json:"totalFeedAmountKg"`
	TotalSupplementDosageGrams float64 `json:"totalSupplementDosageGrams"`
}

// TelemetryTimelineBucket represents a single point on the timeline chart
type TelemetryTimelineBucket struct {
	Period  string            `json:"period"`
	Metrics TelemetryMetrics  `json:"metrics"`
	Feeding *TelemetryFeeding `json:"feeding"`
}

// TankAnalyticsReport represents the root payload structural delivery envelope
type TankAnalyticsReport struct {
	DaysSinceCreation         int64                     `json:"daysSinceCreation"`
	CurrentAvgBodyWeightGrams float64                   `json:"currentAvgBodyWeightGrams"`
	Timeline                  []TelemetryTimelineBucket `json:"timeline"`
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

func (s *HarvestStore) GetHarvestSummaryMetrics(ctx context.Context, tankId int64, userId int64, start time.Time, end time.Time) (*HarvestSummaryReport, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var report HarvestSummaryReport

	// 1. Calculate days since tank creation, matching authenticated user context tenancy boundary
	timeQuery := `
		SELECT EXTRACT(DAY FROM (NOW() - created_at))::bigint 
		FROM tanks 
		WHERE id = $1 AND user_id = $2;
	`
	err := s.db.QueryRowContext(ctx, timeQuery, tankId, userId).Scan(&report.DaysSinceCreation)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound // Protect multi-tenancy access boundaries
		}
		return nil, err
	}

	// 2. Fetch average body weight: Latest from estimated_harvests table, falling back to tanks table if none exists
	weightQuery := `
		SELECT COALESCE(
			(SELECT avg_body_weight_grams FROM estimated_harvests WHERE tank_id = $1 ORDER BY created_at DESC LIMIT 1),
			(SELECT avg_body_weight_at_stocking FROM tanks WHERE id = $1)
		);
	`
	err = s.db.QueryRowContext(ctx, weightQuery, tankId).Scan(&report.AverageBodyWeightGrams)
	if err != nil {
		return nil, err
	}

	// 3. Aggregate Total Feed: Sum feed amount during the given date range from husbandry records
	// Links tanks -> husbandry_data -> husbandry_feeds filtering by observation_timestamp
	feedQuery := `
		SELECT COALESCE(SUM(f.feed_amount_kg), 0.0)
		FROM husbandry_feeds f
		INNER JOIN husbandry_data h ON f.husbandry_data_id = h.id
		WHERE h.tank_id = $1 
		  AND h.observation_timestamp >= $2 
		  AND h.observation_timestamp <= $3;
	`
	err = s.db.QueryRowContext(ctx, feedQuery, tankId, start, end).Scan(&report.TotalFeedAddedKg)
	if err != nil {
		return nil, err
	}

	// 4. Fetch Last Week Weight: Latest from estimated_harvests, falling back to (avg_body_weight_at_stocking * number_stocked / 1000) if none exists
	lastWeekWeightQuery := `
		SELECT COALESCE(
			(SELECT last_week_shrimp_weight_kg FROM estimated_harvests WHERE tank_id = $1 ORDER BY created_at DESC LIMIT 1),
			(SELECT (avg_body_weight_at_stocking * number_stocked) / 1000.0 FROM tanks WHERE id = $1)
		);
	`
	err = s.db.QueryRowContext(ctx, lastWeekWeightQuery, tankId).Scan(&report.LastWeekShrimpWeightKg)
	if err != nil {
		return nil, err
	}

	return &report, nil
}

// GetTankAquacultureOverView extracts chronological metrics logs matching granular view constraints without row duplication loops
func (s *HarvestStore) GetTankAquacultureOverView(ctx context.Context, tankId int64, userId int64, start time.Time, end time.Time, hourlyView bool, feedingInfo bool) (*TankAnalyticsReport, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var report TankAnalyticsReport

	// 1. Core Constant: Days since creation with multi-tenancy verification guard
	timeQuery := `
		SELECT EXTRACT(DAY FROM (NOW() - created_at))::bigint 
		FROM tanks 
		WHERE id = $1 AND user_id = $2;
	`
	err := s.db.QueryRowContext(ctx, timeQuery, tankId, userId).Scan(&report.DaysSinceCreation)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	// 2. Core Constant: Current Average Body Weight Fallback Engine
	weightQuery := `
		SELECT COALESCE(
			(SELECT avg_body_weight_grams FROM estimated_harvests WHERE tank_id = $1 ORDER BY created_at DESC LIMIT 1),
			(SELECT avg_body_weight_at_stocking FROM tanks WHERE id = $1)
		);
	`
	err = s.db.QueryRowContext(ctx, weightQuery, tankId).Scan(&report.CurrentAvgBodyWeightGrams)
	if err != nil {
		return nil, err
	}

	// 3. Structural Analytics Timeline Construction
	var query string
	if hourlyView {
		// Hourly View: Uses dedicated isolated subqueries to sum feeds/supplements per husbandry parent row before grouping
		query = `
			SELECT 
				TO_CHAR(h.hour_series, 'Hour HH24') AS period,
				COALESCE(AVG(d.ph), 0.0) AS ph,
				COALESCE(AVG(d.dissolved_oxygen), 0.0) AS dissolved_oxygen,
				COALESCE(AVG(d.alkalinity), 0.0) AS alkalinity,
				COALESCE(AVG(d.nh4_ammonia), 0.0) AS nh4_ammonia,
				COALESCE(AVG(d.no2_nitrite), 0.0) AS no2_nitrite,
				COALESCE(AVG(d.water_temperature), 0.0) AS water_temperature,
				COALESCE(SUM(d.total_feed_row), 0.0) AS total_feed,
				COALESCE(SUM(d.total_supp_row), 0.0) AS total_supplements
			FROM GENERATE_SERIES($2::timestamp, $3::timestamp, '1 hour'::interval) h(hour_series)
			LEFT JOIN (
				SELECT 
					id,
					tank_id,
					observation_timestamp,
					ph,
					dissolved_oxygen,
					alkalinity,
					nh4_ammonia,
					no2_nitrite,
					water_temperature,
					(SELECT COALESCE(SUM(feed_amount_kg), 0.0) FROM husbandry_feeds WHERE husbandry_data_id = husbandry_data.id) AS total_feed_row,
					(SELECT COALESCE(SUM(dosage_grams), 0.0) FROM husbandry_supplements WHERE husbandry_data_id = husbandry_data.id) AS total_supp_row
				FROM husbandry_data
				WHERE tank_id = $1
			) d ON DATE_TRUNC('hour', d.observation_timestamp) = h.hour_series
			GROUP BY h.hour_series
			ORDER BY h.hour_series ASC;
		`
	} else {
		// Daily View: Pre-aggregates nutritional datasets by husbandry parent ID to keep average calculations uncorrupted
		query = `
			SELECT 
				TO_CHAR(DATE_TRUNC('day', d.observation_timestamp), 'YYYY-MM-DD') AS period,
				COALESCE(AVG(d.ph), 0.0) AS ph,
				COALESCE(AVG(d.dissolved_oxygen), 0.0) AS dissolved_oxygen,
				COALESCE(AVG(d.alkalinity), 0.0) AS alkalinity,
				COALESCE(AVG(d.nh4_ammonia), 0.0) AS nh4_ammonia,
				COALESCE(AVG(d.no2_nitrite), 0.0) AS no2_nitrite,
				COALESCE(AVG(d.water_temperature), 0.0) AS water_temperature,
				COALESCE(SUM(f.day_feed), 0.0) AS total_feed,
				COALESCE(SUM(s.day_supp), 0.0) AS total_supplements
			FROM husbandry_data d
			LEFT JOIN (
				SELECT husbandry_data_id, SUM(feed_amount_kg) AS day_feed 
				FROM husbandry_feeds 
				GROUP BY husbandry_data_id
			) f ON f.husbandry_data_id = d.id
			LEFT JOIN (
				SELECT husbandry_data_id, SUM(dosage_grams) AS day_supp 
				FROM husbandry_supplements 
				GROUP BY husbandry_data_id
			) s ON s.husbandry_data_id = d.id
			WHERE d.tank_id = $1 AND d.observation_timestamp >= $2 AND d.observation_timestamp <= $3
			GROUP BY DATE_TRUNC('day', d.observation_timestamp)
			ORDER BY DATE_TRUNC('day', d.observation_timestamp) ASC;
		`
	}

	rows, err := s.db.QueryContext(ctx, query, tankId, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	report.Timeline = []TelemetryTimelineBucket{}

	for rows.Next() {
		var bucket TelemetryTimelineBucket
		var feedAmt, suppDosage float64

		err := rows.Scan(
			&bucket.Period,
			&bucket.Metrics.Ph,
			&bucket.Metrics.DissolvedOxygen,
			&bucket.Metrics.Alkalinity,
			&bucket.Metrics.Nh4Ammonia,
			&bucket.Metrics.No2Nitrite,
			&bucket.Metrics.WaterTemperature,
			&feedAmt,
			&suppDosage,
		)
		if err != nil {
			return nil, err
		}

		// Conditional validation switch matching parameter flags
		if feedingInfo {
			bucket.Feeding = &TelemetryFeeding{
				TotalFeedAmountKg:          feedAmt,
				TotalSupplementDosageGrams: suppDosage,
			}
		}

		report.Timeline = append(report.Timeline, bucket)
	}

	if err = rows.Err(); err != nil {
		return nil, err
	}

	return &report, nil
}
