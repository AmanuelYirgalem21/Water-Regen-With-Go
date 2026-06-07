package main

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/waterregen/backend/internal/store"

)

// 1. DATA TRANSPORT SCHEMA DEFINITIONS

type RequestPhoneChangePayload struct {
	NewPhoneNumber string `json:"newPhoneNumber" validate:"required,ethiopianPhone"`
}

type VerifyPhoneChangePayload struct {
	NewPhoneNumber string `json:"newPhoneNumber" validate:"required,ethiopianPhone"`
	Code           string `json:"code" validate:"required,len=6,numeric"`
}

// 2. HANDLER IMPLEMENTATIONS

// requestPhoneChangeHandler godoc
//
//	@Summary		Initiate Phone Number Modification (Step 1)
//	@Description	Validates the availability of a requested phone change target string, ensures it isn't claimed by another identity matrix vector, enforces rate limits, and sends a 6-digit SMS verification code to the new phone number.
//	@Tags			Users
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		RequestPhoneChangePayload						true	"Inbound data holding the requested target phone number string"
//	@Success		200		{object}	EnvelopeSuccessResponse{data=SendCodeResponse}	"Verification code dispatched safely to the new phone number"
//	@Failure		400		{object}	EnvelopeErrorResponse							"Invalid phone pattern, trying to change to the current number, or target number already taken"
//	@Failure		429		{object}	EnvelopeErrorResponse							"Rate limit threshold reached (60-second operational cooldown window is active)"
//	@Failure		500		{object}	EnvelopeErrorResponse							"Unexpected internal network, storage layer, or external transmission pipeline exception"
//	@Security		BearerAuth
//	@Router			/v1/users/change-phone/request [post]
func (app *application) requestPhoneChangeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Extract the authenticated user pointer from the current context layer
	user := app.getUserFromContext(r)

	var payload RequestPhoneChangePayload
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("failed parsing phone change request payload: %w", err))
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("payload structural schema validation failed: %w", err))
		return
	}

	// GUARD A: Check if the user is trying to change their number to what they already have
	if user.PhoneNumber == payload.NewPhoneNumber {
		app.badRequestResponse(w, r, errors.New("the provided phone number is already assigned to your account profile"))
		return
	}

	// GUARD B: Ensure the new phone number is unique and isn't already taken by another user
	existingUser, err := app.store.Users.GetByPhone(ctx, payload.NewPhoneNumber)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		app.internalServerError(w, r, fmt.Errorf("failed verifying phone number isolation constraints: %w", err))
		return
	}
	if existingUser != nil {
		app.badRequestResponse(w, r, errors.New("this phone number is already registered to another active account profile"))
		return
	}

	// GUARD C: Cool-down rate-limiting check targeting the 'change_phone' enum token scope
	existingCode, err := app.store.Auth.GetVerificationCodeByPhoneAndType(ctx, payload.NewPhoneNumber, "change_phone")
	if err == nil {
		timePassed := time.Since(existingCode.UpdatedAt)
		coolDownDuration := 60 * time.Second

		if timePassed < coolDownDuration {
			remainingSeconds := int((coolDownDuration - timePassed).Seconds())
			app.rateLimitExceededResponse(w, r, fmt.Sprintf("%d", remainingSeconds))
			return
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		app.internalServerError(w, r, fmt.Errorf("failed evaluating transaction rate limit metrics: %w", err))
		return
	}

	// Generate a fresh 6-digit verification pin code
	plainCode, err := generateVerificationCode(6)
	if err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed generating random code signature sequence: %w", err))
		return
	}

	hashCode := HashToken(plainCode)

	// Save the verification code using the new 'change_phone' enum context parameter
	verificationCode := &store.VerificationCode{
		PhoneNumber: payload.NewPhoneNumber,
		Code:        hashCode,
		CodeType:    "change_phone",
		ExpiresAt:   time.Now().Add(app.config.sms.exp),
	}

	if err := app.store.Auth.CreateVerificationCode(ctx, verificationCode); err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed persisting phone modification verification state to database: %w", err))
		return
	}

	// Dispatch the physical verification code via SMS to the target new number
	smsMessageText := fmt.Sprintf("Your Water-Regen phone number verification code is: %s", plainCode)
	if err := app.sms.Send(ctx, verificationCode.PhoneNumber, smsMessageText); err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed routing phone change SMS outbound stream over provider network: %w", err))
		return
	}

	app.logger.Infow("phone change verification step 1 initiated successfully", "user_id", user.Id, "target_phone", payload.NewPhoneNumber)

	responseData := SendCodeResponse{
		ExpiresAt: verificationCode.ExpiresAt,
	}

	if err := app.jsonResponse(w, http.StatusOK, "Verification code dispatched safely to the new phone number", responseData); err != nil {
		app.internalServerError(w, r, err)
	}
}

// verifyPhoneChangeHandler godoc
//
//	@Summary		Verify and Commit Phone Number Modification (Step 2)
//	@Description	Validates the 6-digit PIN against the 'change_phone' contextual hash registry. If valid, patches the database user record with the verified phone string and executes anti-replay verification state cleanup.
//	@Tags			Users
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		VerifyPhoneChangePayload	true	"Inbound payload containing verification credentials and the targeted phone string"
//	@Success		200		{object}	EnvelopeSuccessResponse		"Your account phone number has been updated successfully"
//	@Failure		400		{object}	EnvelopeErrorResponse		"Malformed input or the token was claimed during processing window"
//	@Failure		401		{object}	EnvelopeErrorResponse		"The verification code provided is invalid or has expired"
//	@Failure		500		{object}	EnvelopeErrorResponse		"Unexpected data serialization anomalies or storage modification faults"
//	@Security		BearerAuth
//	@Router			/v1/users/change-phone/verify [post]
func (app *application) verifyPhoneChangeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := app.getUserFromContext(r)

	var payload VerifyPhoneChangePayload
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("failed parsing verification input payload: %w", err))
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("payload validation constraints failed: %w", err))
		return
	}

	// 1. LOOKUP AND VERIFY CODE FROM THE LEDGER
	existingCode, err := app.store.Auth.GetVerificationCodeByPhoneAndType(ctx, payload.NewPhoneNumber, "change_phone")
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			app.unauthorizedErrorResponse(w, r, err, "The verification code provided is invalid or has expired")
			return
		}
		app.internalServerError(w, r, fmt.Errorf("database pipeline lookup failure checking modification token maps: %w", err))
		return
	}

	// 2. CHECK EXPIRATION TIMESTAMP
	if time.Now().After(existingCode.ExpiresAt) {
		_ = app.store.Auth.DeleteVerificationCodeByPhoneAndType(ctx, payload.NewPhoneNumber, "change_phone")
		app.unauthorizedErrorResponse(w, r, errors.New("token expired"), "The verification code provided is invalid or has expired")
		return
	}

	// 3. CRYPTOGRAPHIC HASH MATCH EVALUATION
	inputHashStr := HashToken(payload.Code)
	if existingCode.Code != inputHashStr {
		app.unauthorizedErrorResponse(w, r, errors.New("hash token mismatch"), "The verification code provided is invalid or has expired")
		return
	}

	// 4. THE CODE IS VALID: PERMANENTLY PATCH USER ROW DIRECTLY
	err = app.store.Users.UpdateUserPhoneNumber(ctx, user.Id, payload.NewPhoneNumber)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			app.badRequestResponse(w, r, errors.New("the target phone number was claimed by another registration instance during execution"))
			return
		}
		app.internalServerError(w, r, fmt.Errorf("failed committing phone number state changes onto user row: %w", err))
		return
	}

	// 5. ANTI-REPLAY CLEANUP: WIPE THE PIN CODE IMMEDIATELY ON SUCCESS
	if err := app.store.Auth.DeleteVerificationCodeByPhoneAndType(ctx, payload.NewPhoneNumber, "change_phone"); err != nil {
		app.logger.Warnw("failed deleting one-time change_phone pin cleanup vector", "error", err)
	}

	app.logger.Infow("user phone number successfully modified", "user_id", user.Id, "updated_phone", payload.NewPhoneNumber)

	if err := app.jsonResponse(w, http.StatusOK, "Your account phone number has been updated successfully", nil); err != nil {
		app.internalServerError(w, r, err)
	}
}