package main

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/waterregen/backend/internal/store"
)

// InboundFeedItem enforces complete pairs at the individual array item scope
type InboundFeedItem struct {
	FeedType     *string  `json:"feedType" validate:"required"`
	FeedAmountKg *float64 `json:"feedAmountKg" validate:"required,gt=0"`
}

// InboundSupplementItem enforces complete pairs at the individual array item scope
type InboundSupplementItem struct {
	SupplementName        *string  `json:"supplementName" validate:"required"`
	SupplementDosageGrams *float64 `json:"supplementDosageGrams" validate:"required,gt=0"`
}

// AddHusbandryLogRequest maps out structural incoming JSON validation criteria rules
type AddHusbandryLogRequest struct {
	ObservationTimestamp    time.Time `json:"observationTimestamp" validate:"required,pastorpresent"`
	WaterTemperatureCelsius *float64  `json:"waterTemperatureCelsius,omitempty" validate:"omitempty"`
	DissolvedOxygenMgPerL   *float64  `json:"dissolvedOxygenMgPerL,omitempty" validate:"omitempty,gte=0"`
	PhValue                 *float64  `json:"phValue,omitempty" validate:"omitempty"`
	Nh4AmmoniaMgPerL        *float64  `json:"nh4AmmoniaMgPerL,omitempty" validate:"omitempty,gte=0"`
	No2NitriteMgPerL        *float64  `json:"no2NitriteMgPerL,omitempty" validate:"omitempty,gte=0"`
	AlkalinityMgPerL        *float64  `json:"alkalinityMgPerL,omitempty" validate:"omitempty,gte=0"`
	IsCleaned               *bool     `json:"isCleaned,omitempty" validate:"omitempty"`

	// The "dive" tag targets and executes the inner validation rules on every object in the collection slice
	Feeds       []InboundFeedItem       `json:"feeds" validate:"omitempty,dive"`
	Supplements []InboundSupplementItem `json:"supplements" validate:"omitempty,dive"`
}

// addHusbandryRecordHandler Records fresh telemetry metrics and logs child metrics under an owned tank
//
//	@Summary		Add husbandry data log entry
//	@Description	Registers a snapshot checkpoint of water quality metrics, conditionally inserting coupled feed or supplement metrics arrays only if parent tank ownership verification passes.
//	@Tags			Husbandry
//	@Accept			json
//	@Produce		json
//	@Param			tankId	path		int64												true	"The primary key targeting the tracking tank asset"
//	@Param			payload	body		AddHusbandryLogRequest								true	"JSON body holding structural logs and conditional metrics arrays"
//	@Success		201		{object}	EnvelopeSuccessResponse{data=store.HusbandryData}	"Husbandry log blocks successfully synchronized"
//	@Failure		400		{object}	EnvelopeErrorResponse								"Malformed JSON syntax layouts or missing dependent inner properties"
//	@Failure		404		{object}	EnvelopeErrorResponse								"Target tank asset not found or access privilege context violation"
//	@Failure		500		{object}	EnvelopeErrorResponse								"Internal backend repository processing error pipelines"
//	@Router			/v1/husbandry/{tankId} [post]
func (app *application) addHusbandryRecordHandler(w http.ResponseWriter, r *http.Request) {
	user := app.getUserFromContext(r)

	// Read URL parameter using your structural context extraction utility method
	tankIdParam := chi.URLParam(r, "tankId")
	tankId, err := strconv.ParseInt(tankIdParam, 10, 64)
	if err != nil || tankId < 1 {
		app.badRequestResponse(w, r, fmt.Errorf("invalid tank ID parameter format"))
		return
	}

	var payload AddHusbandryLogRequest
	if err := readJSON(w, r, &payload); err != nil {
		// Catches syntax layouts errors like duplicate fields, bad formatting, or broken brackets
		app.badRequestResponse(w, r, fmt.Errorf("malformed JSON structural mapping layout: %w", err))
		return
	}

	if err := Validate.Struct(payload); err != nil {
		// Catches rule errors (e.g. adding a feed item but omitting the dosage parameter)
		app.badRequestResponse(w, r, fmt.Errorf("validation constraints failure: %w", err))
		return
	}

	// 1. Enforce tenancy verification by looking up the tank using the authenticated user ID
	_, err = app.store.Tanks.GetByTankAndUserId(r.Context(), tankId, user.Id)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			wrapErr := fmt.Errorf("tank with ID %d not found for user ID %d: %w", tankId, user.Id, err)
			app.notFoundResponse(w, r, wrapErr)
		default:
			app.internalServerError(w, r, fmt.Errorf("failed verifying parent asset integrity: %w", err))
		}
		return
	}

	// 2. Map payload items into core storage structures safely
	logData := &store.HusbandryData{
		TankId:                  tankId,
		ObservationTimestamp:    payload.ObservationTimestamp,
		WaterTemperatureCelsius: payload.WaterTemperatureCelsius,
		DissolvedOxygenMgPerL:   payload.DissolvedOxygenMgPerL,
		PhValue:                 payload.PhValue,
		Nh4AmmoniaMgPerL:        payload.Nh4AmmoniaMgPerL,
		No2NitriteMgPerL:        payload.No2NitriteMgPerL,
		AlkalinityMgPerL:        payload.AlkalinityMgPerL,
		Feeds:                   []*store.HusbandryFeed{},
		Supplements:             []*store.HusbandrySupplement{},
	}

	if payload.IsCleaned != nil {
		logData.IsCleaned = *payload.IsCleaned
	}

	// 3. Hydrate the child feeds reference collection array
	for i := range payload.Feeds {
		logData.Feeds = append(logData.Feeds, &store.HusbandryFeed{
			FeedType:     payload.Feeds[i].FeedType,
			FeedAmountKg: payload.Feeds[i].FeedAmountKg,
		})
	}

	// 4. Hydrate the child supplements reference collection array
	for i := range payload.Supplements {
		logData.Supplements = append(logData.Supplements, &store.HusbandrySupplement{
			SupplementName:        payload.Supplements[i].SupplementName,
			SupplementDosageGrams: payload.Supplements[i].SupplementDosageGrams,
		})
	}

	// 5. Commit everything down inside the relational mapping transaction block
	if err := app.store.Husbandry.CreateHusbandryRecord(r.Context(), logData); err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed creating complete entry log transactions: %w", err))
		return
	}

	// 6. Return response back using HTTP 201 Status Created
	if err := app.jsonResponse(w, http.StatusCreated, "Husbandry record added successfully", logData); err != nil {
		app.internalServerError(w, r, err)
	}
}
