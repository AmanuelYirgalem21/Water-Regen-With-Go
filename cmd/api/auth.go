package main

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/waterregen/backend/internal/store"
)

type SendCodeRequestPayload struct {
	PhoneNumber string `json:"phoneNumber" validate:"required,ethiopianPhone"`
}

type VerifyCodeRequestPayload struct {
	PhoneNumber string `json:"phoneNumber" validate:"required,ethiopianPhone"`
	Code        string `json:"code" validate:"required,len=6,numeric"`
}

type VerifyCodeResponseData struct {
	Id         int64  `json:"id"`
	UserStatus string `json:"userStatus"` // 'pending' or 'complete'
}

// sendCodeHandler godoc
//	@Summary		Send SMS verification code
//	@Description	Generates a cryptographically secure 6-digit verification code, saves its SHA-256 hash locally, and transmits it to the user's phone via AfroMessage.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		SendCodeRequestPayload											true	"User's Ethiopian mobile phone number payload"
//	@Success		200		{object}	main.Envelope{message=string,data=struct{expiresAt=time.Time}}	"Verification code transmitted cleanly"
//	@Failure		400		{object}	main.Envelope{error=string}										"Malformed request payload or validation errors"
//	@Failure		429		{object}	main.Envelope{error=string}										"Rate limit exceeded, requested code too quickly"
//	@Failure		500		{object}	main.Envelope{error=string}										"Internal database storage fault or external messaging gateway dropouts"
//	@Router			/v1/auth/send-code [post]

func (app *application) sendCodeHandler(w http.ResponseWriter, r *http.Request) {
	var payload SendCodeRequestPayload

	if err := readJSON(w, r, &payload); err != nil {
		wrappedErr := fmt.Errorf("failed parsing/reading inbound request JSON payload: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		wrappedErr := fmt.Errorf("inbound payload failed structural schema validation constraints: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	//  1. COOL-DOWN RATE LIMIT GUARD
	existingCode, err := app.store.Auth.GetVerificationCodeByPhone(r.Context(), payload.PhoneNumber)
	if err == nil {
		// A record exists! Evaluate the cool-down window since the last mutation sequence
		timePassed := time.Since(existingCode.UpdatedAt)
		coolDownDuration := 60 * time.Second

		if timePassed < coolDownDuration {
			remainingSeconds := int((coolDownDuration - timePassed).Seconds())
			retryAfterStr := fmt.Sprintf("%d", remainingSeconds)

			// Fix: Use the standard 429 Rate Limit response with standard Retry-After headers
			app.rateLimitExceededResponse(w, r, retryAfterStr)
			return
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		// Fix: Checking against your custom domain model error instead of sql.ErrNoRows
		wrappedErr := fmt.Errorf("failed looking up existing verification record tracking states: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	plainCode, err := generateVerificationCode(6)
	if err != nil {
		wrappedErr := fmt.Errorf("failed generating random verification digit sequence: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	hashCode := HashToken(plainCode)

	verificationCode := &store.VerificationCode{
		PhoneNumber: payload.PhoneNumber,
		Code:        hashCode,
		ExpiresAt:   time.Now().Add(app.config.sms.exp),
	}

	if err := app.store.Auth.CreateVerificationCode(r.Context(), verificationCode); err != nil {
		wrappedErr := fmt.Errorf("failed persisting verification payload to backend data store: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	// 2. Dispatch real physical message blocks over external vendor lines
	smsMessageText := fmt.Sprintf("Your Water-Regen verification code is: %s", plainCode)

	// Execute Send routine passing original baseline context pipeline vectors safely
	if err := app.sms.Send(r.Context(), verificationCode.PhoneNumber, smsMessageText); err != nil {
		// Wrap the short description around the original error using %w
		wrappedErr := fmt.Errorf("failed transmitting outward verification payload stream: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	app.logger.Infow("verification transaction completed cleanly over transmission lines", "target", verificationCode.PhoneNumber)

	responseData := struct {
		ExpiresAt time.Time `json:"expiresAt"`
	}{
		ExpiresAt: verificationCode.ExpiresAt,
	}

	if err := app.jsonResponse(w, http.StatusOK, "Verification code sent successfully", responseData); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling successful outbox transaction packet to client: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}

}

// verifyCodeHandler godoc
//	@Summary		Verify SMS registration/login code
//	@Description	Validates the 6-digit code against its stored SHA-256 hash block. If valid, deletes the code and returns the user ID and status ('pending' or 'complete').
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		VerifyCodeRequestPayload									true	"Verification code payload"
//	@Success		200		{object}	main.Envelope{message=string,data=VerifyCodeResponseData}	"Verification code confirmed successfully"
//	@Failure		400		{object}	main.Envelope{error=string}									"Malformed payload data or validation constraints failure"
//	@Failure		401		{object}	main.Envelope{error=string}									"Verification code expired or incorrect validation strings"
//	@Failure		500		{object}	main.Envelope{error=string}									"Internal database storage fault or processing error"
//	@Router			/v1/auth/verify-code [post]

func (app *application) verifyCodeHandler(w http.ResponseWriter, r *http.Request) {
	var payload VerifyCodeRequestPayload

	if err := readJSON(w, r, &payload); err != nil {
		wrappedErr := fmt.Errorf("failed parsing/reading inbound verification request JSON payload: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		wrappedErr := fmt.Errorf("inbound verification token payload failed validation criteria: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	// 1. EVALUATE SMS CODE EXPIRATION & TRUTH MATRIX
	existingCode, err := app.store.Auth.GetVerificationCodeByPhone(r.Context(), payload.PhoneNumber)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			wrappedErr := fmt.Errorf("no verification code record found for the provided phone number: %w", err)

			// Pass the raw error to your logs, and a beautiful descriptive string to the user
			app.unauthorizedErrorResponse(w, r, wrappedErr, "The verification code provided is invalid or has expired")
			return
		}
		wrappedErr := fmt.Errorf("failed searching verification records during payload verification: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	if time.Now().After(existingCode.ExpiresAt) {
		err := app.store.Auth.DeleteVerificationCodeByPhone(r.Context(), payload.PhoneNumber)
		if err != nil {
			wrappedErr := fmt.Errorf("failed executing deletion of expired verification code record: %w", err)
			app.internalServerError(w, r, wrappedErr)
			return
		}

		// Fix: Define a clear expiration log reason instead of using a nil 'err'
		logErr := errors.New("the verification code record exists but has passed its expiration lifespan")
		app.unauthorizedErrorResponse(w, r, logErr, "The verification code provided is invalid or has expired")
		return
	}

	inputHashStr := HashToken(payload.Code)

	if existingCode.Code != inputHashStr {
		// Wrap a descriptive log error for yourself
		wrappedErr := fmt.Errorf("user payload code hash mismatch against stored token")

		// Pass the wrapped error to your terminal, and a secure generic text to the client
		app.unauthorizedErrorResponse(w, r, wrappedErr, "The verification code provided is invalid or has expired")
		return
	}

	// 2. IDENTITY TRANSITION SYSTEM (PENDING VS LOGGED IN STATE MANAGEMENT)
	var targetUser *store.User
	userExists := true

	// Look up if a record exists for this phone number in our users directory
	targetUser, err = app.store.Users.GetByPhone(r.Context(), payload.PhoneNumber)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// Explicit state marker tracking that this is a completely new visitor
			userExists = false
		} else {
			// Log unforeseen storage failures securely
			wrappedErr := fmt.Errorf("failed fetching user tracking identities across registration queries: %w", err)
			app.internalServerError(w, r, wrappedErr)
			return
		}
	}

	// If the user record is entirely absent, provision a fresh tracking identity in a pending state
	if !userExists {
		targetUser = &store.User{
			PhoneNumber: payload.PhoneNumber,
			Status:      "pending", // Set as pending until username and password are provided later
			UserType:    "normal_user",
		}

		// Save the pending baseline profile to get an explicit auto-incremented database ID
		if err := app.store.Users.CreatePendingUser(r.Context(), targetUser); err != nil {
			wrappedErr := fmt.Errorf("failed provisioning new pending registration state tracking profile: %w", err)
			app.internalServerError(w, r, wrappedErr)
			return
		}
	}

	// Delete the code immediately so it cannot be re-used under any circumstance
	if err := app.store.Auth.DeleteVerificationCodeByPhone(r.Context(), payload.PhoneNumber); err != nil {
		wrappedErr := fmt.Errorf("failed executing immediate one-time code invalidation cleanup: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	responsePayload := VerifyCodeResponseData{
		Id:         targetUser.Id,
		UserStatus: targetUser.Status, // Will safely be "pending" for both new and incomplete users
	}

	if err := app.jsonResponse(w, http.StatusOK, "Verification code confirmed successfully", responsePayload); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling successful code validation payload stream: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}

	// // 3. SECURE SECURITY LIFELINE GENERATION (JWT + COMPLIANT REFRESH PAIR)
	// userIDStr := fmt.Sprintf("%d", targetUser.Id)
	// accessToken, err := app.authenticator.GenerateToken(userIDStr, targetUser.UserType)
	// if err != nil {
	// 	wrappedErr := fmt.Errorf("failed generating access validation token mapping frames: %w", err)
	// 	app.internalServerError(w, r, wrappedErr)
	// 	return
	// }

	// plainRefreshToken, err := generateRefreshTokenString()
	// if err != nil {
	// 	wrappedErr := fmt.Errorf("failed generating cryptographic security refresh entropy blocks: %w", err)
	// 	app.internalServerError(w, r, wrappedErr)
	// 	return
	// }

	// refreshHashStr := HashToken(plainRefreshToken)
	// refreshTokenExpiry := time.Now().Add(app.config.auth.refreshToken.exp)

	// refreshTokenModel := &store.RefreshToken{
	// 	UserId:    targetUser.Id,
	// 	TokenHash: refreshHashStr,
	// 	ExpiresAt: refreshTokenExpiry,
	// }

	// if err := app.store.Auth.CreateRefreshToken(r.Context(), refreshTokenModel); err != nil {
	// 	wrappedErr := fmt.Errorf("failed serialization persisting refresh token vector blocks: %w", err)
	// 	app.internalServerError(w, r, wrappedErr)
	// 	return
	// }

	// // 4. ATOMIC POST-SUCCESS CLEANUP
	// if err := app.store.Auth.DeleteVerificationCodeByPhone(r.Context(), payload.PhoneNumber); err != nil {
	// 	app.logger.Warnw("failed executing atomic verification data cache garbage collection", "error", err.Error())
	// }

	// // 5. MARSHAL SECURE TRANSACTIONS BACK TO TRANSIT LINE
	// responsePayload := VerifyCodeResponseData{
	// 	ID:                    targetUser.Id, // ✅ Always included
	// 	AccessToken:           accessToken,
	// 	RefreshToken:          plainRefreshToken,
	// 	UserStatus:            targetUser.Status,
	// }

	// if err := app.jsonResponse(w, http.StatusOK, "Verification code confirmed successfully", responsePayload); err != nil {
	// 	wrappedErr := fmt.Errorf("failed marshalling successful code validation payload stream: %w", err)
	// 	app.internalServerError(w, r, wrappedErr)
	// }
}
