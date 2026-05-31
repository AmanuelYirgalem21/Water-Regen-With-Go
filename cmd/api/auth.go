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
		wrappedErr := fmt.Errorf("failed parsing inbound request JSON payload: %w", err)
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
