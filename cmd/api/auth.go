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
//	@Failure		500		{object}	main.Envelope{error=string}										"Internal database storage fault or external messaging gateway dropouts"
//	@Router			/v1/auth/send-code [post]

func (app *application) sendCodeHandler(w http.ResponseWriter, r *http.Request) {
	var payload SendCodeRequestPayload

	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	plainCode, err := generateVerificationCode(6)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}

	hashCode := HashToken(plainCode)

	verificationCode := &store.VerificationCode{
		PhoneNumber: payload.PhoneNumber,
		Code:        hashCode,
		ExpiresAt:   time.Now().Add(app.config.sms.exp),
	}

	if err := app.store.Auth.CreateVerificationCode(r.Context(), verificationCode); err != nil {
		app.internalServerError(w, r, err)
		return
	}

	// 2. Dispatch real physical message blocks over external vendor lines
	smsMessageText := fmt.Sprintf("Your Water-Regen verification code is: %s", plainCode)

	// Execute Send routine passing original baseline context pipeline vectors safely
	if err := app.sms.Send(r.Context(), verificationCode.PhoneNumber, smsMessageText); err != nil {
		app.logger.Errorw("failed transmitting outward verification payload stream", "error", err)

		// Note: Depending on logic, you can drop or delete records here if messaging fails.
		app.internalServerError(w, r, errors.New("failed transmitting outbound message authentication blocks"))
		return
	}

	app.logger.Infow("verification transaction completed cleanly over transmission lines", "target", verificationCode.PhoneNumber)

	responseData := struct {
		ExpiresAt time.Time `json:"expiresAt"`
	}{
		ExpiresAt: verificationCode.ExpiresAt,
	}

	if err := app.jsonResponse(w, http.StatusOK, "Verification code sent successfully", responseData); err != nil {
		app.internalServerError(w, r, err)
	}

}
