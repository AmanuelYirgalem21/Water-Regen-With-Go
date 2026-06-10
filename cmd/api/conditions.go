package main

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/waterregen/backend/internal/store"
)

// 1. DATA TRANSPORT SCHEMA DEFINITIONS

type CreateConditionRequestParams struct {
	ConditionType string `validate:"required,oneof=feed alert"`
}

type CreateConditionRequestPayload struct {
	TankId             int64   `json:"tankId" validate:"required,gt=0"`
	ConditionName      string  `json:"conditionName" validate:"required,min=3,max=100"`
	SensorType         string  `json:"sensorType" validate:"required,oneof='DO' 'PH' 'NH4' 'NO2' 'ALK' 'WATER TEMPERATURE'"`
	ComparisonOperator string  `json:"comparisonOperator" validate:"required,oneof='>=' '<=' '>' '<'"`
	ThresholdValue     float64 `json:"thresholdValue" validate:"required"`
	Recommendations    string  `json:"recommendations"`
}

type CreateConditionResponseData struct {
	Id                 int64   `json:"id"`
	TankId             int64   `json:"tankId"`
	ConditionName      string  `json:"conditionName"`
	ConditionType      string  `json:"conditionType"`
	SensorType         string  `json:"sensorType"`
	ComparisonOperator string  `json:"comparisonOperator"`
	ThresholdValue     float64 `json:"thresholdValue"`
	Recommendations    *string `json:"recommendations,omitempty"` // Hidden if null via pointer mapping mechanics
}

type DeleteConditionRequestParams struct {
	ConditionId int64 `validate:"required,gt=0"`
}

type DeleteConditionRequestPayload struct {
	TankId int64 `json:"tankId" validate:"required,gt=0"`
}


type CreateRecurringConditionRequestPayload struct {
	TankId              int64     `json:"tankId" validate:"required,gt=0"`
	ConditionName       string    `json:"conditionName" validate:"required,min=3,max=100"`
	RecurrenceValue     int       `json:"recurrenceValue" validate:"required,gt=0"`
	RecurrenceUnit      string    `json:"recurrenceUnit" validate:"required,oneof=days weeks months years"`
	EndDate             time.Time `json:"endDate" validate:"required"`
	NotificationMessage string    `json:"notificationMessage" validate:"required,min=3"`
}

type CreateRecurringConditionResponseData struct {
	Id                  int64     `json:"id"`
	TankId              int64     `json:"tankId"`
	ConditionName       string    `json:"conditionName"`
	RecurrenceValue     int       `json:"recurrenceValue"`
	RecurrenceUnit      string    `json:"recurrenceUnit"`
	EndDate             time.Time `json:"endDate"`
	NotificationMessage string    `json:"notificationMessage"`
	CreatedAt           time.Time `json:"createdAt"`
}


// createConditionHandler godoc
//
//	@Summary		Register a Tank Parameter Tracking Condition Profile
//	@Description	Saves a custom feed or alert evaluating execution script logic node to the system. Requires mandatory operational instructions strings when target route parameter is 'feed'.
//	@Tags			Conditions
//	@Accept			json
//	@Produce		json
//	@Param			feedoralert	path		string														true	"The condition workflow evaluation scope context" Enums(feed, alert)
//	@Param			payload		body		CreateConditionRequestPayload								true	"Threshold rule parameter definition payload parameters mapping criteria"
//	@Success		201			{object}	EnvelopeSuccessResponse{data=CreateConditionResponseData}	"Condition created successfully."
//	@Failure		400			{object}	EnvelopeErrorResponse											"Inbound condition matrix configuration payload or path parameter malformed"
//	@Failure		403			{object}	EnvelopeErrorResponse											"User lacks required workspace tenancy clearance or tank ownership records matching token"
//	@Failure		500			{object}	EnvelopeErrorResponse											"Unexpected internal database driver exceptions or ledger mutations faults"
//	@Security		BearerAuth
//	@Router			/v1/conditions/{feedoralert} [post]
func (app *application) createFeedOrAlertHandler(w http.ResponseWriter, r *http.Request) {
	var params CreateConditionRequestParams

	rawConditionType := chi.URLParam(r, "feedoralert")
	params.ConditionType = strings.ToLower(strings.TrimSpace(rawConditionType))

	if err := Validate.Struct(params); err != nil {
		wrappedErr := fmt.Errorf("invalid route parameters context: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	var payload CreateConditionRequestPayload
	if err := readJSON(w, r, &payload); err != nil {
		wrappedErr := fmt.Errorf("failed parsing/reading inbound condition creation request JSON payload: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		wrappedErr := fmt.Errorf("inbound condition config payload failed validation constraints criteria: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	user := app.getUserFromContext(r)

	// 1. BUSINESS RULE MATRIX GUARD EVALUATION
	var recommendationsField sql.NullString
	switch params.ConditionType {
	case "feed":
		trimmedRecommendations := strings.TrimSpace(payload.Recommendations)
		if trimmedRecommendations == "" {
			wrappedErr := errors.New("recommendations instructions field is explicitly required when registering a 'feed' condition configuration type")
			app.badRequestResponse(w, r, wrappedErr)
			return
		}
		recommendationsField = sql.NullString{String: trimmedRecommendations, Valid: true}
	case "alert":
		// Force absolute data isolation parity mirroring migration check boundaries
		recommendationsField = sql.NullString{Valid: false}
	}

	// 2. TENANCY RIGHTS & SPACE CLEARANCE MATRIX VERIFICATION
	tank, err := app.store.Tanks.GetByTankAndUserId(r.Context(), payload.TankId, user.Id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			wrappedErr := fmt.Errorf("target workspace context verify failure: tank %d not associated with user %d: %w", payload.TankId, user.Id, err)
			app.unauthorizedErrorResponse(w, r, wrappedErr, "You do not possess valid operational clearance management rights over this specific tank resource")
			return
		}
		wrappedErr := fmt.Errorf("database transaction pipeline lookup validation failure inspecting tank ownership metrics: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	// 3. MAP INBOUND TRANSPORT ENTITIES TO LEDGER STRUCTURAL ENTITIES
	conditionModel := &store.FeedAndAlertCondition{
		TankId:             tank.Id,
		ConditionName:      strings.TrimSpace(payload.ConditionName),
		ConditionType:      params.ConditionType, // Populated from path parameter context
		SensorType:         payload.SensorType,
		ComparisonOperator: payload.ComparisonOperator,
		ThresholdValue:     payload.ThresholdValue,
		Recommendations:    recommendationsField,
	}

	// 4. PERSIST CRITERIA DATA STRUCTURE DIRECTLY
	if err := app.store.FeedAndAlertConditions.CreateFeedOrAlertCondition(r.Context(), conditionModel); err != nil {
		wrappedErr := fmt.Errorf("database repository context failure persisting new feed/alert monitoring script row block: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	app.logger.Infow("successfully generated new automated aquaculture notification matrix tracking element", "condition_id", conditionModel.Id, "type", conditionModel.ConditionType, "tank_id", conditionModel.TankId)

	// 5. TRANSLATE DATA MODEL INTO CLEAN POINTER-BASED SERIALIZATION OUTPUT
	var responseRecommendations *string
	if conditionModel.Recommendations.Valid {
		recommendationsValue := conditionModel.Recommendations.String
		responseRecommendations = &recommendationsValue
	}

	responsePayload := CreateConditionResponseData{
		Id:                 conditionModel.Id,
		TankId:             conditionModel.TankId,
		ConditionName:      conditionModel.ConditionName,
		ConditionType:      conditionModel.ConditionType,
		SensorType:         conditionModel.SensorType,
		ComparisonOperator: conditionModel.ComparisonOperator,
		ThresholdValue:     conditionModel.ThresholdValue,
		Recommendations:    responseRecommendations,
	}

	if err := app.jsonResponse(w, http.StatusCreated, "Condition created successfully", responsePayload); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling successful condition configuration payload data stream serialization: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}
}


// deleteConditionHandler godoc
//
//	@Summary		Delete a Tank Parameter Condition Profile
//	@Description	Permanently deletes a registered threshold or alert execution monitoring criteria row. Verifies caller's active workspace tenancy permissions against the target tank before execution.
//	@Tags			Conditions
//	@Accept			json
//	@Produce		json
//	@Param			conditionId	path		int64							true	"The internal numeric primary identity key of the target condition row"
//	@Param			payload		body		DeleteConditionRequestPayload	true	"The validating reference parameter of the associated tracking tank workspace"
//	@Success		200			{object}	EnvelopeSuccessResponse			"Condition unlinked successfully"
//	@Failure		400			{object}	EnvelopeErrorResponse			"Inbound parameters context or schema payload malformed"
//	@Failure		403			{object}	EnvelopeErrorResponse			"User lacks required workspace tenancy clearance or tank ownership records matching token"
//	@Failure		404			{object}	EnvelopeErrorResponse			"Target condition resource not found or mismatch context bounds"
//	@Failure		500			{object}	EnvelopeErrorResponse			"Unexpected internal database driver exceptions or ledger mutations faults"
//	@Security		BearerAuth
//	@Router			/v1/conditions/{conditionId} [delete]
func (app *application) deleteConditionHandler(w http.ResponseWriter, r *http.Request) {
	var params DeleteConditionRequestParams

	rawConditionId := chi.URLParam(r, "conditionId")
	// Convert URL parameter string into an explicit integer
	if _, err := fmt.Sscanf(rawConditionId, "%d", &params.ConditionId); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("invalid path parameters signature parsing format: %w", err))
		return
	}

	if err := Validate.Struct(params); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("invalid condition path parameters scope context: %w", err))
		return
	}

	var payload DeleteConditionRequestPayload
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("failed parsing/reading inbound condition deletion request payload stream: %w", err))
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("inbound condition delete criteria payload failed validation boundaries: %w", err))
		return
	}

	user := app.getUserFromContext(r)

	// 1. TENANCY RIGHTS & SPACE CLEARANCE MATRIX VERIFICATION
	// Verifies that the targeted tank context actively exists and falls under the caller's identity bounds
	_, err := app.store.Tanks.GetByTankAndUserId(r.Context(), payload.TankId, user.Id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			wrappedErr := fmt.Errorf("target delete workspace context verify failure: tank %d not associated with user %d: %w", payload.TankId, user.Id, err)
			app.unauthorizedErrorResponse(w, r, wrappedErr, "You do not possess valid operational clearance management rights over this specific tank resource")
			return
		}
		app.internalServerError(w, r, fmt.Errorf("database transaction pipeline lookup validation failure inspecting tank ownership metrics: %w", err))
		return
	}

	// 2. EXECUTE SECURE DATA REMOVAL
	if err := app.store.FeedAndAlertConditions.DeleteFeedOrAlertCondition(r.Context(), params.ConditionId, payload.TankId); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			app.notFoundResponse(w, r, fmt.Errorf("targeted condition matrix row record not found inside storage ledger scope context for condition %d under tank %d", params.ConditionId, payload.TankId))
			return
		}
		app.internalServerError(w, r, fmt.Errorf("database repository context failure purging target metrics processing row: %w", err))
		return
	}

	app.logger.Infow("successfully purged programmatic tank threshold evaluation condition profile", "condition_id", params.ConditionId, "tank_id", payload.TankId)

	if err := app.jsonResponse(w, http.StatusOK, "Condition deleted successfully", nil); err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed marshalling successful condition deletion metadata execution data streams: %w", err))
	}
}



// createRecurringConditionHandler godoc
//
//	@Summary		Register an Automated Recurring Notification Condition Task
//	@Description	Saves a calendar-based interval notification condition to a target aquaculture tank. Validates that the end date boundary resides strictly within future parameters.
//	@Tags			Conditions
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		CreateRecurringConditionRequestPayload								true	"Recurring schedule constraint metadata configuration"
//	@Success		201		{object}	EnvelopeSuccessResponse{data=CreateRecurringConditionResponseData}	"Condition created successfully"
//	@Failure		400		{object}	EnvelopeErrorResponse												"Inbound payload configuration malformed or calendar end bounds invalid"
//	@Failure		403		{object}	EnvelopeErrorResponse												"User lacks required workspace tenancy permissions over target tank resource"
//	@Failure		500		{object}	EnvelopeErrorResponse												"Unexpected internal database driver exceptions faults"
//	@Security		BearerAuth
//	@Router			/v1/conditions/recurring [post]
func (app *application) createRecurringConditionHandler(w http.ResponseWriter, r *http.Request) {
	var payload CreateRecurringConditionRequestPayload
	if err := readJSON(w, r, &payload); err != nil {
		wrappedErr := fmt.Errorf("failed parsing/reading inbound recurring condition creation request JSON payload: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		wrappedErr := fmt.Errorf("inbound recurring condition payload failed validation criteria: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	// 1. BUSINESS RULE BOUNDS GUARD: Enforce future timeline constraint boundaries
	if !payload.EndDate.After(time.Now()) {
		wrappedErr := errors.New("the scheduling expiration end date configuration must reside strictly in the future relative to present execution time lines")
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	user := app.getUserFromContext(r)

	// 2. TENANCY RIGHTS & SPACE CLEARANCE MATRIX VERIFICATION
	tank, err := app.store.Tanks.GetByTankAndUserId(r.Context(), payload.TankId, user.Id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			wrappedErr := fmt.Errorf("target recurring schedule workspace context verify failure: tank %d not associated with user %d: %w", payload.TankId, user.Id, err)
			app.unauthorizedErrorResponse(w, r, wrappedErr, "You do not possess valid operational clearance management rights over this specific tank resource")
			return
		}
		wrappedErr := fmt.Errorf("database transaction pipeline lookup validation failure inspecting tank ownership metrics: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	// 3. MAP INBOUND TRANSPORT ENTITIES TO LEDGER STRUCTURAL ENTITIES
	recurringModel := &store.RecurringCondition{
		TankId:              tank.Id,
		ConditionName:       strings.TrimSpace(payload.ConditionName),
		RecurrenceValue:     payload.RecurrenceValue,
		RecurrenceUnit:      strings.ToLower(strings.TrimSpace(payload.RecurrenceUnit)),
		EndDate:             payload.EndDate,
		NotificationMessage: strings.TrimSpace(payload.NotificationMessage),
	}

	// 4. PERSIST DATA STRUCTURE TO REPOSITORY
	if err := app.store.RecurringConditions.Create(r.Context(), recurringModel); err != nil {
		wrappedErr := fmt.Errorf("database repository context failure persisting new recurring schedule tracking row block: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	app.logger.Infow("successfully generated new automated recurring condition notification schedule schema block", "recurring_condition_id", recurringModel.Id, "tank_id", recurringModel.TankId, "interval", recurringModel.RecurrenceUnit)

	// 5. STRUCTURE THE CLEAN JSON RESPONSE
	responsePayload := CreateRecurringConditionResponseData{
		Id:                  recurringModel.Id,
		TankId:              recurringModel.TankId,
		ConditionName:       recurringModel.ConditionName,
		RecurrenceValue:     recurringModel.RecurrenceValue,
		RecurrenceUnit:      recurringModel.RecurrenceUnit,
		EndDate:             recurringModel.EndDate,
		NotificationMessage: recurringModel.NotificationMessage,
		CreatedAt:           recurringModel.CreatedAt,
	}

	if err := app.jsonResponse(w, http.StatusCreated, "Condition created successfully", responsePayload); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling successful recurring condition payload data stream serialization: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}
}