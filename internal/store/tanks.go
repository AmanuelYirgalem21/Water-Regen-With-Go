package store

import (
	"database/sql"
	"time"
	"context"

)

type TankStore struct {
	db *sql.DB
}


// ShrimpStrain defines a type-safe wrapper for your PostgreSQL enum type
type ShrimpStrain string

const (
	StrainSIS1 ShrimpStrain = "sis-1"
	StrainSIS2 ShrimpStrain = "sis-2"
	StrainSIS3 ShrimpStrain = "sis-3"
	StrainSIS4 ShrimpStrain = "sis-4"
)

type Tank struct {
	Id                         int64        `json:"id"`
	TankName                   string       `json:"tankName"`
	Strain                     ShrimpStrain `json:"strain"`
	AvgBodyWeightAtStocking    float64      `json:"avgBodyWeightAtStocking"`
	NumberStocked              int32        `json:"numberStocked"`
	
	// Use pointers or sql.NullFloat64 for optional fields to handle empty/null form inputs cleanly
	WaterTemperature           *float64     `json:"waterTemperature"`
	Salinity                   *float64     `json:"salinity"`
	DissolvedOxygen            *float64     `json:"dissolvedOxygen"` // DO (mg/L)
	PH                         *float64     `json:"ph"`
	NH4Ammonia                 *float64     `json:"nh4Ammonia"`      // NH4 (mg/L)
	NO2Nitrite                 *float64     `json:"no2Nitrite"`      // NO2 (mg/L)
	Alkalinity                 *float64     `json:"alkalinity"`      // ALK (mg/L)
	
	CreatedAt                  time.Time    `json:"createdAt"`
	UpdatedAt                  time.Time    `json:"updatedAt"`
}


func (s *TankStore) Insert(ctx context.Context, tank *Tank) error {
    query := `
        INSERT INTO tanks (
            tank_name, strain, avg_body_weight_at_stocking, number_stocked, 
            water_temperature, salinity, dissolved_oxygen, ph, nh4_ammonia, no2_nitrite, alkalinity
        ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
        RETURNING id, created_at, updated_at;
    `

    // Reusable mapping utility to balance Go pointers versus actual Database NULL footprints
    toNullFloat := func(f *float64) sql.NullFloat64 {
        if f == nil {
            return sql.NullFloat64{Valid: false}
        }
        return sql.NullFloat64{Float64: *f, Valid: true}
    }

    err := s.db.QueryRowContext(ctx, query,
        tank.TankName,
        tank.Strain,
        tank.AvgBodyWeightAtStocking,
        tank.NumberStocked,
        toNullFloat(tank.WaterTemperature),
        toNullFloat(tank.Salinity),
        toNullFloat(tank.DissolvedOxygen),
        toNullFloat(tank.PH),
        toNullFloat(tank.NH4Ammonia),
        toNullFloat(tank.NO2Nitrite),
        toNullFloat(tank.Alkalinity),
    ).Scan(&tank.Id, &tank.CreatedAt, &tank.UpdatedAt)

    return err
}