package main

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// getCompletedUsersHandler godoc
//
//	@Summary		Get completed normal users
//	@Description	Retrieves details for all active user profiles with a 'normal_user' type and 'complete' status. Results can be dynamically filtered by username or phone number.
//	@Tags			Admin
//	@Accept			json
//	@Produce		json
//	@Param			search	query		string										false	"Filter results by username or phone number"
//	@Success		200		{object}	EnvelopeSuccessResponse{data=[]store.User}	"Completed user directory retrieved successfully"
//	@Failure		401		{object}	EnvelopeErrorResponse						"Missing or invalid access token"
//	@Failure		403		{object}	EnvelopeErrorResponse						"Requires admin role privileges"
//	@Failure		500		{object}	EnvelopeErrorResponse						"Database retrieval issue"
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
