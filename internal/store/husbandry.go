package store

import (
	"database/sql"
	"time"
)

type HusbandryStore struct {
	db *sql.DB
}

// HusbandryFeed represents a child record of a feeding activity entry
type HusbandryFeed struct {
	Id              		int64     `json:"id"`
	HusbandryDataId 		int64     `json:"husbandryDataId"`
	FeedType        		*string    `json:"feedType"`
	FeedAmountKg    		*float64   `json:"feedAmountKg"`
	CreatedAt       		time.Time `json:"createdAt"`
}

// HusbandrySupplement represents a child record of a supplement application entry
type HusbandrySupplement struct {
	Id              		int64     `json:"id"`
	HusbandryDataId 		int64     `json:"husbandryDataId"`
	SupplementName  		*string    `json:"supplementName"`
	SupplementDosageGrams 	*float64 `json:"supplementDosageGrams"`
	CreatedAt       		time.Time `json:"createdAt"`
}

// HusbandryData represents the parent checkpoint record containing environmental parameters
type HusbandryData struct {
	Id                        int64     `json:"id"`
	TankId                    int64     `json:"tankId"`
	ObservationTimestamp      time.Time `json:"observationTimestamp"` // Time of measurement (past/present)
	
	// Optional Water Quality Parameter Metrics (kept as pointers for clean NULL handling)
	WaterTemperatureCelsius   *float64  `json:"waterTemperatureCelsius"`
	DissolvedOxygenMgPerL     *float64  `json:"dissolvedOxygenMgPerL"`
	PhValue                   *float64  `json:"phValue"`
	Nh4AmmoniaMgPerL          *float64  `json:"nh4AmmoniaMgPerL"`
	No2NitriteMgPerL          *float64  `json:"no2NitriteMgPerL"`
	AlkalinityMgPerL          *float64  `json:"alkalinityMgPerL"`
	
	// Operational Parameters
	IsCleaned                 bool      `json:"isCleaned"`
	
	// Relational Collection Slices to hold the "0 to Many" child items
	Feeds                     []HusbandryFeed       `json:"feeds"`
	Supplements               []HusbandrySupplement `json:"supplements"`
	
	CreatedAt                 time.Time `json:"createdAt"`
	UpdatedAt                 time.Time `json:"updatedAt"`
}