package main

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

// getCompletedUsersHandler godoc
//
//	@Summary		Get completed normal users
//	@Description	Retrieves details for all active user profiles with a 'normal_user' type and 'complete' status. Results can be dynamically filtered by username or phone number.
//	@Tags			Admin
//	@Accept			json
//	@Produce		json
//	@Param			search	query		string	false	"Filter results by username or phone number"
//	@Success		200		{object}	EnvelopeSuccessResponse{data=[]store.User}
//	@Failure		401		{object}	EnvelopeErrorResponse	"Missing or invalid access token"
//	@Failure		403		{object}	EnvelopeErrorResponse	"Requires admin role privileges"
//	@Failure		500		{object}	EnvelopeErrorResponse	"Database retrieval issue"
//	@Router			/v1/admin/users [get]
func (app *application) getCompletedUsersHandler(w http.ResponseWriter, r *http.Request) {
	//Request: GET /v1/admin/users?search=helena or GET /v1/admin/users?search=5566
	// Request: GET /v1/admin/users

	searchQuery := r.URL.Query().Get("search")

	users, err := app.store.Users.GetAllCompletedNormalUsers(r.Context(), searchQuery)
	if err != nil {
		wrappedErr := fmt.Errorf("failed fetching active user listings for admin portal: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	if err := app.jsonResponse(w, http.StatusOK, "Completed users retrieved successfully", users); err != nil {
		app.internalServerError(w, r, err)
	}
}

// getAdminUserTanksHandler godoc
//
//	@Summary		Get all tanks belonging to a specific user
//	@Description	Allows an administrator to inspect all asset tank profiles and related historical husbandry log indexes for a single target user ID.
//	@Tags			Admin
//	@Accept			json
//	@Produce		json
//	@Param			userId	path		int	true	"The exact unique database ID of the target user account"
//	@Success		200		{object}	EnvelopeSuccessResponse{data=[]store.TankWithHusbandryHistory}
//
// //  @Failure        400    {object}    EnvelopeErrorResponse "Malformed or invalid path user ID"
//
//	@Failure		401		{object}	EnvelopeErrorResponse	"Missing or invalid access token"
//	@Failure		403		{object}	EnvelopeErrorResponse	"Requires admin role privileges"
//	@Failure		500		{object}	EnvelopeErrorResponse	"Database transaction error"
//	@Router			/v1/admin/users/{userId}/tanks [get]
func (app *application) getAdminUserTanksHandler(w http.ResponseWriter, r *http.Request) {
	// 1. Extract and validate the target User ID string out of the path parameter pattern block
	idParam := chi.URLParam(r, "userId")
	targetUserID, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil || targetUserID <= 0 {
		app.badRequestResponse(w, r, fmt.Errorf("invalid path parameter user identifier context provided"))
		return
	}

	// 2. Fetch the entire array ledger using the highly optimized single round-trip database scanner
	tanksWithLogs, err := app.store.Tanks.GetUserTanksWithHistory(r.Context(), targetUserID)
	if err != nil {
		wrappedErr := fmt.Errorf("failed fetching aggregated system asset profiles for admin audit trail: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	// 3. Return the payload. If user has no tanks, this gracefully returns an empty array []
	if err := app.jsonResponse(w, http.StatusOK, "User tank asset portfolio retrieved successfully", tanksWithLogs); err != nil {
		app.internalServerError(w, r, err)
	}
}

// getAdminTankConditionsHandler godoc
//
//	@Summary		Get all aggregated automation conditions for a tank
//	@Description	Retrieves an exhaustive diagnostic view of all threshold triggers, scheduled feed bumps, and recurring timeline notifications for an individual tank asset context.
//	@Tags			Admin
//	@Accept			json
//	@Produce		json
//	@Param			tankId	path		int																true	"The exact unique identity key of the target tank asset"
//	@Success		200		{object}	EnvelopeSuccessResponse{data=store.TankConditionsAggregation}	"Tank automation rules map compiled successfully"
//	@Failure		400		{object}	EnvelopeErrorResponse											"Invalid or out of bounds tank parameter format"
//	@Failure		401		{object}	EnvelopeErrorResponse											"Unauthorized request lifecycle context"
//	@Failure		403		{object}	EnvelopeErrorResponse											"Admin rule protection fallback"
//	@Failure		500		{object}	EnvelopeErrorResponse											"Database batch stream failure"
//	@Router			/v1/admin/tanks/{tankId}/conditions [get]
func (app *application) getAdminTankConditionsHandler(w http.ResponseWriter, r *http.Request) {
	tankIDParam := chi.URLParam(r, "tankId")
	tankID, err := strconv.ParseInt(tankIDParam, 10, 64)
	if err != nil || tankID <= 0 {
		app.badRequestResponse(w, r, fmt.Errorf("invalid path parameter tank identifier context provided"))
		return
	}

	conditionsAggregation, err := app.store.Tanks.GetTankConditionsAggregation(r.Context(), tankID)
	if err != nil {
		wrappedErr := fmt.Errorf("failed compiling aggregated automation script maps for diagnostic profile: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	if err := app.jsonResponse(w, http.StatusOK, "Tank automation rules map compiled successfully", conditionsAggregation); err != nil {
		app.internalServerError(w, r, err)
	}
}
