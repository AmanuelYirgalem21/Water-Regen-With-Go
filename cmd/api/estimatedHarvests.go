package main

import (
	"errors"
	"fmt"
	"net/http"
	"time"
	"strconv"

	"github.com/waterregen/backend/internal/store"
	"github.com/go-chi/chi/v5"
)

// CreateEstimatedHarvestRequest handles flexible client timeline reporting configurations
type CreateEstimatedHarvestRequest struct {
	// 1. Raw Date and Time string inputs passed from frontend pickers
	// Expects standard ISO strings or custom tracking arrays
	RangeStart             time.Time `json:"rangeStart" validate:"required,pastorpresent"`
	RangeEnd               time.Time `json:"rangeEnd" validate:"required,pastorpresent"`

	Fcr                    float64   `json:"fcr" validate:"required,gt=0"`
	AvgBodyWeightGrams     float64   `json:"avgBodyWeightGrams" validate:"required,gt=0"`
	FeedAddedKg            float64   `json:"feedAddedKg" validate:"required,gte=0"`
	LastWeekShrimpWeightKg float64   `json:"lastWeekShrimpWeightKg" validate:"required,gte=0"`
}

// GetHarvestDataRequest maps the structural parameters sent by the frontend pickers
type GetHarvestDataRequest struct {
	RangeStart time.Time `json:"rangeStart" validate:"required,pastorpresent"`
	RangeEnd   time.Time `json:"rangeEnd" validate:"required,pastorpresent"`
}

// createEstimatedHarvestHandler Computes biomass trends and archives calculations under an owned tank
//
//	@Summary		Calculate and store tank harvest estimation
//	@Description	Processes feeding indicators alongside body metrics weights to compute total estimated biomass yield, enforcing strict timeline sequences and multi-tenancy access controls.
//	@Tags			Harvests
//	@Accept			json
//	@Produce		json
//	@Param			tankId	path		int64													true	"The primary key assigned to the target tracking tank"
//	@Param			payload	body		CreateEstimatedHarvestRequest							true	"JSON payload matching user metrics declarations parameters"
//	@Success		201		{object}	EnvelopeSuccessResponse{data=store.EstimatedHarvest}	"Estimation compiled and safely logged successfully"
//	@Failure		400		{object}	EnvelopeErrorResponse									"Invalid payload parameters, chronological inversions, or structural constraint failure"
//	@Failure		404		{object}	EnvelopeErrorResponse									"Target tank asset profile not found or multi-tenancy isolation breach"
//	@Failure		500		{object}	EnvelopeErrorResponse									"Internal backend storage operational issues or network pipeline failures"
//	@Router			/v1/tanks/{tankId}/harvests [post]
func (app *application) createEstimatedHarvestHandler(w http.ResponseWriter, r *http.Request) {
	user := app.getUserFromContext(r)


	idParam := chi.URLParam(r, "id")
	tankId, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil || tankId < 1 {
		app.badRequestResponse(w, r, fmt.Errorf("invalid tank ID parameter format"))
		return
	}

	var payload CreateEstimatedHarvestRequest
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("malformed JSON structural footprint: %w", err))
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("validation constraint rules breach: %w", err))
		return
	}

	// 2. Strict Sequential Timeline Guard
	if payload.RangeEnd.Before(payload.RangeStart) {
		app.badRequestResponse(w, r, fmt.Errorf("chronological logic violation: timeline rangeEnd cannot occur before rangeStart"))
		return
	}

	// 3. Multi-Tenancy Ownership Verification Guard
	_, err = app.store.Tanks.GetByTankAndUserId(r.Context(), tankId, user.Id)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			wrappedErr := fmt.Errorf("tank asset with ID %d not found for the authenticated user context", tankId)
			app.notFoundResponse(w, r, wrappedErr)
		default:
			app.internalServerError(w, r, fmt.Errorf("failed verifying parent tank asset integrity: %w", err))
		}
		return
	}

	// 4. Execute Mathematical Formulations Computations
	// Formula: (Feed / FCR) + Last Week Weight
	computedHarvestKg := (payload.FeedAddedKg / payload.Fcr) + payload.LastWeekShrimpWeightKg

	// Convert avgBodyWeight from grams to kilograms to equalize units: (avgBodyWeightGrams / 1000)
	// Formula: HarvestKg / AvgBodyWeightKg -> simplified as (HarvestKg * 1000) / AvgBodyWeightGrams
	var computedCountPcs int64 = 0
	if payload.AvgBodyWeightGrams > 0 {
		computedCountPcs = int64((computedHarvestKg * 1000.0) / payload.AvgBodyWeightGrams)
	}

	// 5. Build Core Storage Model Data Matrix Map
	harvestLog := &store.EstimatedHarvest{
		TankId:                 tankId,
		RangeStart:             payload.RangeStart,
		RangeEnd:               payload.RangeEnd,
		Fcr:                    payload.Fcr,
		AvgBodyWeightGrams:     payload.AvgBodyWeightGrams,
		FeedAddedKg:            payload.FeedAddedKg,
		LastWeekShrimpWeightKg: payload.LastWeekShrimpWeightKg,
		EstimatedHarvestKg:     computedHarvestKg,
		EstimatedCountPcs:      computedCountPcs,
	}

	// 6. Persist results down into the relational database layer
	if err := app.store.EstimatedHarvests.InsertEstimatedHarvest(r.Context(), harvestLog); err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed archiving computed projection statistics matrix: %w", err))
		return
	}

	// 7. Dispatch HTTP 201 Status Created back out to the mobile client
	if err := app.jsonResponse(w, http.StatusCreated, "Harvest estimation processed and logged successfully", harvestLog); err != nil {
		app.internalServerError(w, r, err)
	}
}



// getHarvestDataHandler Aggregates environmental inputs and historical metrics to generate data insights
//
//	@Summary		Get computed metrics for harvest projection
//	@Description	Returns days since creation, latest average body weight, total aggregated feed within a range, and last week weight matrix calculations.
//	@Tags			Harvests
//	@Accept			json
//	@Produce		json
//	@Param			tankId	path		int64													true	"Target tank identifier primary key"
//	@Param			payload	body		GetHarvestDataRequest									true	"JSON time parameters parameters"
//	@Success		200		{object}	EnvelopeSuccessResponse{data=store.HarvestSummaryReport}	"Metrics aggregated successfully"
//	@Failure		400		{object}	EnvelopeErrorResponse									"Invalid payload parameters, chronological inversions, or future dates"
//	@Failure		404		{object}	EnvelopeErrorResponse									"Target tank asset profile not found or isolation tenancy breach"
//	@Failure		500		{object}	EnvelopeErrorResponse									"Internal backend computation pipeline exceptions"
//	@Router			/v1/estimated-harvests/tank/{tankId}/summary [post]
func (app *application) getHarvestDataHandler(w http.ResponseWriter, r *http.Request) {
	user := app.getUserFromContext(r)

	idParam := chi.URLParam(r, "id")
	tankId, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil || tankId < 1 {
		app.badRequestResponse(w, r, fmt.Errorf("invalid tank ID parameter format"))
		return
	}

	var payload GetHarvestDataRequest
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("malformed JSON structural blueprint format: %w", err))
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("validation rules breach: %w", err))
		return
	}

	// Structural Timeline Guard: Range start must come before range end
	if payload.RangeEnd.Before(payload.RangeStart) {
		app.badRequestResponse(w, r, fmt.Errorf("chronological logic breach: rangeEnd cannot be before rangeStart"))
		return
	}

	// Fetch data via the repository query method (enforces user isolation context internally)
	report, err := app.store.EstimatedHarvests.GetHarvestSummaryMetrics(r.Context(), tankId, user.Id, payload.RangeStart, payload.RangeEnd)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			wrappedErr := fmt.Errorf("tank asset with ID %d not found for the authenticated user context", tankId)
			app.notFoundResponse(w, r, wrappedErr)
		default:
			app.internalServerError(w, r, fmt.Errorf("failed accumulating historical harvest metrics: %w", err))
		}
		return
	}

	// Dispatch response back out using HTTP 200 OK
	if err := app.jsonResponse(w, http.StatusOK, "Harvest preparation metrics generated successfully", report); err != nil {
		app.internalServerError(w, r, err)
	}
}