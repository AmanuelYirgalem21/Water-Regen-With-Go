package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/waterregen/backend/internal/store"
)

type SendCodeRequestPayload struct {
	PhoneNumber string `json:"phoneNumber" validate:"required,ethiopianPhone"`
}

type SendCodeRequestParams struct {
	CodeType string `validate:"required,oneof=register reset"`
}

type SendCodeResponse struct {
	ExpiresAt time.Time `json:"expiresAt"`
}

type VerifyCodeRequestParams struct {
	CodeType string `validate:"required,oneof=register reset"`
}

type VerifyCodeRequestPayload struct {
	PhoneNumber string `json:"phoneNumber" validate:"required,ethiopianPhone"`
	Code        string `json:"code" validate:"required,len=6,numeric"`
	UserId      *int64 `json:"userId,omitempty"` // <── Optional ID from OAuth registration flow
}

type VerifyCodeResponseData struct {
	Id         int64   `json:"id"`
	UserStatus string  `json:"userStatus"`
	UserName   *string `json:"userName"`
	ResetToken *string `json:"resetToken,omitempty"` // Added: Omitempty ensures it is hidden during normal registration
}

type CompleteProfileRequestPayload struct {
	Id       int64  `json:"id" validate:"required,gt=0"`
	UserName string `json:"userName" validate:"required,min=5,max=20,customUsername"`
	Password string `json:"password" validate:"required,min=8,max=20,customPassword,nefield=UserName"`
}

type CompleteProfileResponseData struct {
	Id           int64  `json:"id"`
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	UserStatus   string `json:"userStatus"` // Will be 'complete'
}

type RefreshTokenRequestPayload struct {
	RefreshToken string `json:"refreshToken" validate:"required"`
}

type RefreshTokenResponseData struct {
	Id           int64  `json:"id"`
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

type LoginRequestPayload struct {
	UserName string `json:"userName" validate:"required,min=5,max=20,customUsername"`
	Password string `json:"password" validate:"required,min=8,max=20"`
}

type LoginResponseData struct {
	Id           int64  `json:"id"`
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	UserType     string `json:"userType"`
}

type ResetPasswordRequestPayload struct {
	ResetToken string `json:"resetToken" validate:"required"`
	Password   string `json:"password" validate:"required,min=8,max=20,customPassword"`
}

// // GoogleTokenResponse maps the outbound token exchange payload returned by Google
// type GoogleTokenResponse struct {
// 	AccessToken string `json:"access_token"`
// 	IdToken     string `json:"id_token"`
// 	ExpiresIn   int    `json:"expires_in"`
// 	TokenType   string `json:"token_type"`
// }

// // GoogleUserInfo maps the identity metadata profile returned by Google's resource server
// type GoogleUserInfo struct {
// 	Sub           string `json:"sub"` // Google's permanent, unique user identifier string
// 	Email         string `json:"email"`
// 	Name          string `json:"name"`
// 	VerifiedEmail bool   `json:"verified_email"`
// }

// type OAuthSignupPendingResponse struct {
// 	UserId int64  `json:"userId"`
// 	Status string `json:"status"`
// }

// type GoogleOAuthResponseData = LoginResponseData

// -----------------------------
// type GoogleMobileCallbackPayload struct {
// 	Code string `json:"code" validate:"required"`
// }

// type OAuthSignupPendingResponse struct {
// 	UserId int64  `json:"userId"`
// 	Status string `json:"status"`
// }

// type GoogleTokenResponse struct {
// 	AccessToken string `json:"access_token"`
// 	IdToken     string `json:"id_token"`
// 	ExpiresIn   int    `json:"expires_in"`
// 	TokenType   string `json:"token_type"`
// }

// type GoogleUserInfo struct {
// 	Sub           string `json:"sub"`
// 	Email         string `json:"email"`
// 	Name          string `json:"name"`
// 	VerifiedEmail bool   `json:"verified_email"`
// }

// type GoogleOAuthResponseData struct {
// 	Id           int64  `json:"id"`
// 	AccessToken  string `json:"accessToken"`
// 	RefreshToken string `json:"refreshToken"`
// 	UserType     string `json:"userType"`
// }
//----------------------------------
type GoogleMobileCallbackPayload struct {
	AccessToken string `json:"accessToken" validate:"required"`
}

type OAuthSignupPendingResponse struct {
	UserId int64  `json:"userId"`
	Status string `json:"status"`
}

type GoogleUserInfo struct {
	Sub           string `json:"sub"`
	Email         string `json:"email"`
	Name          string `json:"name"`
	VerifiedEmail bool   `json:"verified_email"`
}

type GoogleOAuthResponseData struct {
	Id           int64  `json:"id"`
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	UserType     string `json:"userType"`
}
//--------------------------------
// GoogleAuthPayload handles what the mobile app sends us
type GoogleAuthPayload struct {
	AccessToken string `json:"accessToken" validate:"required"`
}

// PendingUserResponse handles users who haven't completed onboarding
type PendingUserResponse struct {
	UserID int64  `json:"userId"`
	Status string `json:"status"`
}

// GoogleProfile holds the data we get back from Google's servers
type GoogleProfile struct {
	GoogleID      string `json:"sub"`
	Email         string `json:"email"`
	Name          string `json:"name"`
	EmailVerified bool   `json:"verified_email"`
}

// LoginResponse handles our own application tokens for active users
type LoginResponse struct {
	UserID       int64  `json:"id"`
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	UserType     string `json:"userType"`
}
//--------------------------------

// SendCodeHandler Dispatches real physical verification tokens across external vendor channels
//
//	@Summary		Transmit verification token codes out to target endpoints
//	@Description	Parses incoming requests, validates parameters, and dispatches verification payloads
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			codeType	path		string											true	"The context pathway tracking state intent"	Enums(register, reset)
//	@Param			payload		body		SendCodeRequestPayload							true	"Inbound data parameters holding contact strings"
//	@Success		200			{object}	EnvelopeSuccessResponse{data=SendCodeResponse}	"Verification code sent successfully"
//	@Failure		400			{object}	EnvelopeErrorResponse							"Malformed request payload, invalid route paths, or structural validation constraints violation"
//	@Failure		429			{object}	EnvelopeErrorResponse							"Rate limit threshold reached (60-second operational cooldown window is active)"
//	@Failure		500			{object}	EnvelopeErrorResponse							"Internal network, database runtime, or external transmission pipeline exception"
//	@Router			/v1/auth/send-code/{codeType} [post]
func (app *application) sendCodeHandler(w http.ResponseWriter, r *http.Request) {
	// 1. Initialize an instance of your globally defined struct
	var params SendCodeRequestParams

	// 2. Extract the route path variable and normalize it to lowercase
	rawCodeType := chi.URLParam(r, "codeType")
	params.CodeType = strings.ToLower(rawCodeType)

	// 3. Execute your standard struct evaluation logic
	if err := Validate.Struct(params); err != nil {
		wrappedErr := fmt.Errorf("invalid route parameters context: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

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

	// 1. COOL-DOWN RATE LIMIT GUARD (NOW ISOLATED BY CODE TYPE CONTEXT)
	// We pass params.CodeType so the rate limit only applies to this specific flow
	existingCode, err := app.store.Auth.GetVerificationCodeByPhoneAndType(r.Context(), payload.PhoneNumber, params.CodeType)
	if err == nil {
		// A record exists for this specific type! Evaluate the cool-down window
		timePassed := time.Since(existingCode.UpdatedAt)
		coolDownDuration := 60 * time.Second

		if timePassed < coolDownDuration {
			remainingSeconds := int((coolDownDuration - timePassed).Seconds())
			retryAfterStr := fmt.Sprintf("%d", remainingSeconds)

			app.rateLimitExceededResponse(w, r, retryAfterStr)
			return
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		wrappedErr := fmt.Errorf("failed looking up existing verification record tracking states for %s: %w", params.CodeType, err)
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
		CodeType:    params.CodeType, // Store the code type for more granular tracking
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
		wrappedErr := fmt.Errorf("failed transmitting [SMS] outward verification payload stream: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	app.logger.Infow("verification transaction [SENDING SMS] completed cleanly over transmission lines", "target", verificationCode.PhoneNumber)

	responseData := SendCodeResponse{
		ExpiresAt: verificationCode.ExpiresAt,
	}

	if err := app.jsonResponse(w, http.StatusOK, "Verification code sent successfully", responseData); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling successful outbox transaction packet to client: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}

}

// // verifyCodeHandler godoc
// //
// //	@Summary		Verify SMS code context and state transition vectors
// //	@Description	Validates the inbound 6-digit cryptographic text PIN against localized storage hashes. If context matches 'register' and the visitor identity profiles do not exist, a baseline row is provisioned in a pending state. If context matches 'reset', the user status matrix is checked, and a unique, one-time alphanumeric password recovery token is initialized and returned.
// //	@Tags			Auth
// //	@Accept			json
// //	@Produce		json
// //	@Param			codeType	path		string													true	"The verification workflow execution scope context"	Enums(register, reset)
// //	@Param			payload		body		VerifyCodeRequestPayload								true	"Verification token signature payload matching the customer's identity"
// //	@Success		200			{object}	EnvelopeSuccessResponse{data=VerifyCodeResponseData}	"Verification matched successfully. Data object yields 'resetToken' ONLY on reset context execution, and null/omitted string structures on registration branches"
// //	@Failure		400			{object}	EnvelopeErrorResponse									"Inbound request payload malformed or failed parameters structural criteria schema constraints"
// //	@Failure		401			{object}	EnvelopeErrorResponse									"The verification code provided is invalid, has passed its expiration lifespan, or access was denied by identity matrix constraints"
// //	@Failure		500			{object}	EnvelopeErrorResponse									"Unexpected state store database faults, context tracking timeouts, or internal token generation library dropouts"
// //	@Router			/v1/auth/verify-code/{codeType} [post]
// func (app *application) verifyCodeHandler(w http.ResponseWriter, r *http.Request) {
// 	// 1. Initialize an instance of your globally defined struct
// 	var params VerifyCodeRequestParams

// 	// 2. Extract the route path variable and normalize it to lowercase
// 	rawCodeType := chi.URLParam(r, "codeType")
// 	params.CodeType = strings.ToLower(rawCodeType)

// 	// 3. Execute your standard struct evaluation logic
// 	if err := Validate.Struct(params); err != nil {
// 		wrappedErr := fmt.Errorf("invalid route parameters context: %w", err)
// 		app.badRequestResponse(w, r, wrappedErr)
// 		return
// 	}
// 	var payload VerifyCodeRequestPayload

// 	if err := readJSON(w, r, &payload); err != nil {
// 		wrappedErr := fmt.Errorf("failed parsing/reading inbound verification request JSON payload: %w", err)
// 		app.badRequestResponse(w, r, wrappedErr)
// 		return
// 	}

// 	if err := Validate.Struct(payload); err != nil {
// 		wrappedErr := fmt.Errorf("inbound verification token payload failed validation criteria: %w", err)
// 		app.badRequestResponse(w, r, wrappedErr)
// 		return
// 	}

// 	// 1. EVALUATE SMS CODE EXISTENCE & CONTEXT MATRIX
// 	// Lookup the verification record isolated by both phone number and operational code type
// 	existingCode, err := app.store.Auth.GetVerificationCodeByPhoneAndType(r.Context(), payload.PhoneNumber, params.CodeType)
// 	if err != nil {
// 		if errors.Is(err, store.ErrNotFound) {
// 			// Include the specific codeType context in the wrapped error for internal debugging logs
// 			wrappedErr := fmt.Errorf("no verification record found for phone number under context '%s': %w", params.CodeType, err)

// 			// Return a clean, security-conscious message to the user.
// 			// (We explicitly avoid telling the client *why* it failed to prevent phone-enumeration scanning)
// 			app.unauthorizedErrorResponse(w, r, wrappedErr, "The verification code is invalid or has expired")
// 			return
// 		}

// 		// Handle database connectivity or context deadline issues
// 		wrappedErr := fmt.Errorf("database query failure during verification state lookup for %s: %w", params.CodeType, err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	// 2. ENFORCE TEMPORAL EXPIRATION LIFESPAN
// 	if time.Now().After(existingCode.ExpiresAt) {
// 		// FIX: Use an isolated cleanup routine targeting both phone and code type
// 		err := app.store.Auth.DeleteVerificationCodeByPhoneAndType(r.Context(), payload.PhoneNumber, params.CodeType)
// 		if err != nil {
// 			wrappedErr := fmt.Errorf("failed executing deletion cleanup of expired '%s' verification code: %w", params.CodeType, err)
// 			app.internalServerError(w, r, wrappedErr)
// 			return
// 		}

// 		// Track a clearly contextualized error stack internally for your telemetry dashboards
// 		logErr := fmt.Errorf("the '%s' verification code record exists but has passed its expiration lifespan", params.CodeType)
// 		app.unauthorizedErrorResponse(w, r, logErr, "The verification code provided is invalid or has expired")
// 		return
// 	}

// 	inputHashStr := HashToken(payload.Code)

// 	if existingCode.Code != inputHashStr {
// 		// Wrap a descriptive log error for yourself
// 		wrappedErr := fmt.Errorf("user payload code hash mismatch against stored token")

// 		// Pass the wrapped error to your terminal, and a secure generic text to the client
// 		app.unauthorizedErrorResponse(w, r, wrappedErr, "The verification code provided is invalid or has expired")
// 		return
// 	}

// 	// 2. IDENTITY TRANSITION SYSTEM (PENDING VS LOGGED IN STATE MANAGEMENT)
// 	var targetUser *store.User
// 	userExists := true

// 	// Look up if a record exists for this phone number in our users directory
// 	targetUser, err = app.store.Users.GetByPhone(r.Context(), payload.PhoneNumber)
// 	if err != nil {
// 		if errors.Is(err, store.ErrNotFound) {
// 			// Explicit state marker tracking that this is a completely new visitor
// 			userExists = false
// 		} else {
// 			// Log unforeseen storage failures securely
// 			wrappedErr := fmt.Errorf("failed fetching user tracking identities across registration queries: %w", err)
// 			app.internalServerError(w, r, wrappedErr)
// 			return
// 		}
// 	}

// 	// Variables to hold password reset context if needed
// 	var plainResetTokenStr string
// 	var responseResetToken *string

// 	// 7. ROUTE CONTEXT ACCESS INTEGRITY MATRIX VALIDATION
// 	if params.CodeType == "reset" {
// 		// STRICT RULE: If user doesn't exist, OR exists but is "pending", deny access immediately
// 		if !userExists || targetUser.Status == "pending" {
// 			wrappedErr := fmt.Errorf("unauthorized password recovery validation branch execution intercepted for identity state (exists: %t)", userExists)
// 			app.unauthorizedErrorResponse(w, r, wrappedErr, "The verification code provided is invalid or has expired")
// 			return
// 		}

// 		// USER IS VALID AND COMPLETE: Generate the password reset token
// 		// Generating a random secure token sequence (e.g., using a cryptographically secure helper)
// 		plainResetTokenStr, err = generateRandomTokenString() // Returns a random hex/alphanumeric string
// 		if err != nil {
// 			wrappedErr := fmt.Errorf("failed generating secure random reset token: %w", err)
// 			app.internalServerError(w, r, wrappedErr)
// 			return
// 		}

// 		// Hash the token string to varchar(64) using your system standard (e.g., SHA-256 hex encoder)
// 		hashedTokenStr := HashToken(plainResetTokenStr)

// 		// Create token entity with explicit expiration lifespan (e.g., 10 minutes)
// 		resetTokenModel := &store.ResetToken{
// 			Token:     hashedTokenStr,
// 			UserId:    targetUser.Id,
// 			ExpiresAt: time.Now().Add(app.config.resetToken.exp),
// 		}

// 		// Persist to password_reset_tokens table. Your SQL statement inside should handle
// 		// "ON CONFLICT (user_id) DO UPDATE" to preserve the clean 1:1 relationship state.
// 		if err := app.store.ResetTokens.CreatePasswordResetToken(r.Context(), resetTokenModel); err != nil {
// 			wrappedErr := fmt.Errorf("failed saving password reset token state to storage: %w", err)
// 			app.internalServerError(w, r, wrappedErr)
// 			return
// 		}

// 		// Map to a string pointer for the JSON response payload object
// 		responseResetToken = &plainResetTokenStr

// 	} else if params.CodeType == "register" {
// 		// ORIGINAL FLOW: Only auto-provision a transient record during registration
// 		if !userExists {
// 			targetUser = &store.User{
// 				PhoneNumber: payload.PhoneNumber,
// 				Status:      "pending",
// 				UserType:    "normal_user",
// 			}

// 			if err := app.store.Users.CreatePendingUser(r.Context(), targetUser); err != nil {
// 				wrappedErr := fmt.Errorf("failed provisioning new pending registration state tracking profile: %w", err)
// 				app.internalServerError(w, r, wrappedErr)
// 				return
// 			}
// 		}
// 	}

// 	// 8. IMMEDIATE ONE-TIME PIN INVALIDATION (ANTI-REPLAY CLEANUP)
// 	if err := app.store.Auth.DeleteVerificationCodeByPhoneAndType(r.Context(), payload.PhoneNumber, params.CodeType); err != nil {
// 		wrappedErr := fmt.Errorf("failed executing immediate one-time '%s' code invalidation cleanup: %w", params.CodeType, err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	// 9. RESPONSE MAPPING & POINTER ENVELOPE STRUCTURING
// 	var responseUserName *string
// 	if targetUser.Status == "complete" {
// 		userNameVal := targetUser.UserName
// 		responseUserName = &userNameVal
// 	}

// 	responsePayload := VerifyCodeResponseData{
// 		Id:         targetUser.Id,
// 		UserStatus: targetUser.Status,
// 		UserName:   responseUserName,
// 		ResetToken: responseResetToken, // Will pass raw string if reset, or omit completely if register
// 	}

// 	if err := app.jsonResponse(w, http.StatusOK, "Verification code confirmed successfully", responsePayload); err != nil {
// 		wrappedErr := fmt.Errorf("failed marshalling successful '%s' code validation payload stream to client: %w", params.CodeType, err)
// 		app.internalServerError(w, r, wrappedErr)
// 	}
// }

// verifyCodeHandler godoc
//
//	@Summary		Verify SMS code context and state transition vectors
//	@Description	Validates the inbound 6-digit cryptographic text PIN against localized storage hashes. If a userId is passed, it links the verified phone number to the existing OAuth profile tracking row.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			codeType	path		string													true	"The verification workflow execution scope context" Enums(register, reset)
//	@Param			payload		body		VerifyCodeRequestPayload								true	"Verification token signature payload matching the customer's identity"
//	@Success		200			{object}	EnvelopeSuccessResponse{data=VerifyCodeResponseData}	"Verification matched successfully."
//	@Failure		400			{object}	EnvelopeErrorResponse									"Inbound request payload malformed"
//	@Failure		401			{object}	EnvelopeErrorResponse									"The verification code provided is invalid or expired"
//	@Failure		500			{object}	EnvelopeErrorResponse									"Unexpected database faults"
//	@Router			/v1/auth/verify-code/{codeType} [post]
func (app *application) verifyCodeHandler(w http.ResponseWriter, r *http.Request) {
	var params VerifyCodeRequestParams

	rawCodeType := chi.URLParam(r, "codeType")
	params.CodeType = strings.ToLower(rawCodeType)

	if err := Validate.Struct(params); err != nil {
		wrappedErr := fmt.Errorf("invalid route parameters context: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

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

	// 1. EVALUATE SMS CODE EXISTENCE & CONTEXT MATRIX
	existingCode, err := app.store.Auth.GetVerificationCodeByPhoneAndType(r.Context(), payload.PhoneNumber, params.CodeType)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			wrappedErr := fmt.Errorf("no verification record found for phone number under context '%s': %w", params.CodeType, err)
			app.unauthorizedErrorResponse(w, r, wrappedErr, "The verification code is invalid or has expired")
			return
		}
		wrappedErr := fmt.Errorf("database query failure during verification state lookup for %s: %w", params.CodeType, err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	// 2. ENFORCE TEMPORAL EXPIRATION LIFESPAN
	if time.Now().After(existingCode.ExpiresAt) {
		err := app.store.Auth.DeleteVerificationCodeByPhoneAndType(r.Context(), payload.PhoneNumber, params.CodeType)
		if err != nil {
			wrappedErr := fmt.Errorf("failed executing deletion cleanup of expired '%s' verification code: %w", params.CodeType, err)
			app.internalServerError(w, r, wrappedErr)
			return
		}

		logErr := fmt.Errorf("the '%s' verification code record exists but has passed its expiration lifespan", params.CodeType)
		app.unauthorizedErrorResponse(w, r, logErr, "The verification code provided is invalid or has expired")
		return
	}

	// 3. CRYPTOGRAPHIC PIN MATCH CHECK
	inputHashStr := HashToken(payload.Code)
	if existingCode.Code != inputHashStr {
		wrappedErr := fmt.Errorf("user payload code hash mismatch against stored token")
		app.unauthorizedErrorResponse(w, r, wrappedErr, "The verification code provided is invalid or has expired")
		return
	}

	var targetUser *store.User
	var plainResetTokenStr string
	var responseResetToken *string

	// 4. ROUTE EXECUTION MATRIX VALIDATION
	if params.CodeType == "reset" {
		// Strict Rule: Password recovery demands that a complete user must already exist for this phone number
		targetUser, err = app.store.Users.GetByPhone(r.Context(), payload.PhoneNumber)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				app.unauthorizedErrorResponse(w, r, err, "The verification code provided is invalid or has expired")
			} else {
				app.internalServerError(w, r, fmt.Errorf("failed fetching identity fields: %w", err))
			}
			return
		}

		if targetUser.Status == "pending" {
			app.unauthorizedErrorResponse(w, r, fmt.Errorf("denied access trace on pending user recovery profile attempt"), "The verification code provided is invalid or has expired")
			return
		}

		// User profile is verified. Generate the dynamic password reset verification token
		plainResetTokenStr, err = generateRandomTokenString()
		if err != nil {
			app.internalServerError(w, r, fmt.Errorf("failed generating secure random reset token: %w", err))
			return
		}

		hashedTokenStr := HashToken(plainResetTokenStr)
		resetTokenModel := &store.ResetToken{
			Token:     hashedTokenStr,
			UserId:    targetUser.Id,
			ExpiresAt: time.Now().Add(app.config.resetToken.exp),
		}

		if err := app.store.ResetTokens.CreatePasswordResetToken(r.Context(), resetTokenModel); err != nil {
			app.internalServerError(w, r, fmt.Errorf("failed saving password reset token state: %w", err))
			return
		}

		responseResetToken = &plainResetTokenStr

	} else if params.CodeType == "register" {
		
		// If an explicit ID is sent by the frontend, map phone to the existing OAuth profile row
		if payload.UserId != nil && *payload.UserId > 0 {
			targetUser, err = app.store.Users.GetById(r.Context(), *payload.UserId)
			if err != nil {
				if errors.Is(err, store.ErrNotFound) {
					app.badRequestResponse(w, r, fmt.Errorf("targeted onboarding user profile tracking record context not found"))
				} else {
					app.internalServerError(w, r, fmt.Errorf("failed fetching user by tracking id: %w", err))
				}
				return
			}

			targetUser.PhoneNumber = payload.PhoneNumber
			
			if err := app.store.Users.UpdateUserPhoneNumber(r.Context(), targetUser.Id, targetUser.PhoneNumber); err != nil {
				app.internalServerError(w, r, fmt.Errorf("failed assigning verified phone mapping parameters onto profile rows: %w", err))
				return
			}

		} else {
			// ──> ELSE BLOCK: Traditional flow runs only when no ID is sent by the frontend
			targetUser, err = app.store.Users.GetByPhone(r.Context(), payload.PhoneNumber)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				app.internalServerError(w, r, fmt.Errorf("failed querying users directory tracking blocks: %w", err))
				return
			}

			// If no record exists for this phone number, provision a brand new pending profile row
			if errors.Is(err, store.ErrNotFound) {
				targetUser = &store.User{
					PhoneNumber: payload.PhoneNumber,
					Status:      "pending",
					UserType:    "normal_user",
				}

				if err := app.store.Users.CreatePendingUser(r.Context(), targetUser); err != nil {
					app.internalServerError(w, r, fmt.Errorf("failed provisioning new pending registration state tracking profile: %w", err))
					return
				}
			}
		}
	}

	// 5. IMMEDIATE ONE-TIME PIN INVALIDATION (ANTI-REPLAY CLEANUP)
	if err := app.store.Auth.DeleteVerificationCodeByPhoneAndType(r.Context(), payload.PhoneNumber, params.CodeType); err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed executing immediate one-time '%s' code invalidation cleanup: %w", params.CodeType, err))
		return
	}

	// 6. RESPONSE MAPPING & STRUCTURING
	var responseUserName *string
	if targetUser.Status == "complete" {
		userNameVal := targetUser.UserName
		responseUserName = &userNameVal
	}

	responsePayload := VerifyCodeResponseData{
		Id:         targetUser.Id,
		UserStatus: targetUser.Status,
		UserName:   responseUserName,
		ResetToken: responseResetToken,
	}

	if err := app.jsonResponse(w, http.StatusOK, "Verification code confirmed successfully", responsePayload); err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed marshalling successful code validation payload stream: %w", err))
	}
}

// completeProfileHandler godoc
//
//	@Summary		Complete user profile setup
//	@Description	Finalizes onboarding for a pending user by saving their unique username and hashed password, then issues an Access Token and raw Refresh Token.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		CompleteProfileRequestPayload								true	"Profile completion payload"
//	@Success		200		{object}	EnvelopeSuccessResponse{data=CompleteProfileResponseData}	"Account registration finalized successfully"
//	@Failure		400		{object}	EnvelopeErrorResponse										"Malformed payload, validation errors, or username already taken"
//	@Failure		401		{object}	EnvelopeErrorResponse										"Invalid account reference or registration is already complete"
//	@Failure		500		{object}	EnvelopeErrorResponse										"Internal hashing, data mapping, or storage tracking failure"
//	@Router			/v1/auth/complete-profile [post]
func (app *application) completeProfileHandler(w http.ResponseWriter, r *http.Request) {
	var payload CompleteProfileRequestPayload

	if err := readJSON(w, r, &payload); err != nil {
		wrappedErr := fmt.Errorf("failed parsing/reading inbound complete profile request JSON payload: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		wrappedErr := fmt.Errorf("inbound complete profile payload failed structural validation: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	// 1. SECURELY HASH CLIENT PASSWORD
	// Standard practice utilizes app.store.Users or a bcrypt utility wrapper. Let's assume standard generating blocks.
	// Replace this with your project's custom hashing utility function if you have one!
	passwordHashStr, err := HashPassword(payload.Password)
	if err != nil {
		wrappedErr := fmt.Errorf("failed creating secure cryptographic hash from password payload: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	// 2. MUTATE IDENTITY STATE ATOMICALLY
	updatedUser, err := app.store.Users.CompletePendingUser(r.Context(), payload.Id, payload.UserName, passwordHashStr)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// This covers situations where the ID doesn't exist, OR it is already 'complete' (preventing modification)
			logErr := fmt.Errorf("attempted modification of an un-routable or already completed user entry: %d", payload.Id)
			app.unauthorizedErrorResponse(w, r, logErr, "Action unauthorized: Invalid account reference or registration is already complete")
			return
		}

		// Cleanly catch the domain conflict error
		if errors.Is(err, store.ErrConflict) {
			app.badRequestResponse(w, r, fmt.Errorf("username '%s' is already taken", payload.UserName))
			return
		}

		wrappedErr := fmt.Errorf("failed committing finalized configuration state metrics to profile: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	// 3. SECURE SECURITY LIFELINE GENERATION (JWT + COMPLIANT REFRESH PAIR)
	userIDStr := fmt.Sprintf("%d", updatedUser.Id)
	accessToken, err := app.authenticator.GenerateToken(userIDStr, updatedUser.UserType)
	if err != nil {
		wrappedErr := fmt.Errorf("failed generating access validation token mapping frames: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	plainRefreshToken, err := generateRandomTokenString()
	if err != nil {
		wrappedErr := fmt.Errorf("failed generating cryptographic security refresh entropy blocks: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	refreshHashStr := HashToken(plainRefreshToken)
	refreshTokenExpiry := time.Now().Add(app.config.auth.refreshToken.exp)

	refreshTokenModel := &store.RefreshToken{
		UserId:    updatedUser.Id,
		TokenHash: refreshHashStr,
		ExpiresAt: refreshTokenExpiry,
	}

	if err := app.store.RefreshTokens.CreateRefreshToken(r.Context(), refreshTokenModel); err != nil {
		wrappedErr := fmt.Errorf("failed serialization persisting refresh token vector blocks: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	// 4. PACK AND STREAM SECURE LOGGED-IN LIFE VECTOR TO CLIENT
	responsePayload := CompleteProfileResponseData{
		Id:           updatedUser.Id,
		AccessToken:  accessToken,
		RefreshToken: plainRefreshToken,
		UserStatus:   updatedUser.Status, // Evaluates clean to 'complete'
	}

	if err := app.jsonResponse(w, http.StatusOK, "Account registration finalized successfully", responsePayload); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling finalized structural registration stream packet: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}
}

// refreshTokenHandler godoc
//
//	@Summary		Rotate session credentials via Refresh Token
//	@Description	Validates an active plaintext refresh token, extends its database expiration lifespan by EXTEND_REFRESH_TOKEN_BY, and issues a new valid Access Token.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		RefreshTokenRequestPayload								true	"Session renewal payload"
//	@Success		200		{object}	EnvelopeSuccessResponse{data=RefreshTokenResponseData}	"Session renewed and tokens issued cleanly"
//	@Failure		400		{object}	EnvelopeErrorResponse									"Malformed payload request or validation failure"
//	@Failure		401		{object}	EnvelopeErrorResponse									"Refresh token is invalid, revoked, or expired"
//	@Failure		500		{object}	EnvelopeErrorResponse									"Internal token generation or database operation failure"
//	@Router			/v1/auth/refresh [post]
func (app *application) refreshTokenHandler(w http.ResponseWriter, r *http.Request) {
	var payload RefreshTokenRequestPayload

	if err := readJSON(w, r, &payload); err != nil {
		wrappedErr := fmt.Errorf("failed parsing inbound token refresh request JSON payload: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		wrappedErr := fmt.Errorf("inbound token refresh payload failed structural validation: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	// 1. COMPUTE SECURE SEARCH HASH FROM PLAINTEXT INPUT
	tokenHashStr := HashToken(payload.RefreshToken)

	// 2. ATOMICALLY VERIFY LIFESPAN AND EXTEND THE EXPIRATION
	// app.config.auth.refreshToken.extendBy represents your EXTEND_REFRESH_TOKEN_BY duration
	session, err := app.store.RefreshTokens.RotateSession(r.Context(), tokenHashStr, app.config.auth.refreshToken.extendBy)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			logErr := fmt.Errorf("invalid or expired refresh token authentication attempt using hash: %s", tokenHashStr)
			app.unauthorizedErrorResponse(w, r, logErr, "Session expired or invalid. Please log in again.")
			return
		}
		wrappedErr := fmt.Errorf("failed executing atomic session rotation database query: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	// 3. GENERATE THE NEW ACCESS VALIDATION TOKEN
	userIDStr := fmt.Sprintf("%d", session.UserId)
	newAccessToken, err := app.authenticator.GenerateToken(userIDStr, session.UserType)
	if err != nil {
		wrappedErr := fmt.Errorf("failed generating renewed access token layer context: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	// 4. RESPOND BACK TO TRANSIT LINE WITH UPDATED LIFELINE PAIR
	responsePayload := RefreshTokenResponseData{
		Id:           session.UserId,
		AccessToken:  newAccessToken,
		RefreshToken: payload.RefreshToken, // Return the original plaintext token back to the client
	}

	if err := app.jsonResponse(w, http.StatusOK, "Session credentials renewed successfully", responsePayload); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling renewed credential token stream wrapper: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}
}

// loginHandler godoc
//
//	@Summary		User session Authentication via Username and Password
//	@Description	Validates account credentials against stored values and generates an authorized cryptographic session pair.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		LoginRequestPayload								true	"User credentials login payload"
//	@Success		200		{object}	EnvelopeSuccessResponse{data=LoginResponseData}	"User authenticated successfully"
//	@Failure		400		{object}	EnvelopeErrorResponse							"Malformed payload data or validation failure"
//	@Failure		401		{object}	EnvelopeErrorResponse							"Invalid username or password combinations"
//	@Failure		500		{object}	EnvelopeErrorResponse							"Internal cryptographic execution or storage query failure"
//	@Router			/v1/auth/login [post]
func (app *application) loginHandler(w http.ResponseWriter, r *http.Request) {
	var payload LoginRequestPayload

	if err := readJSON(w, r, &payload); err != nil {
		wrappedErr := fmt.Errorf("failed parsing inbound login credential request JSON payload: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		wrappedErr := fmt.Errorf("inbound login verification payload failed validation limits: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	// 1. LOOKUP USER SECURITY RECORD BY USERNAME
	user, err := app.store.Users.GetByUsername(r.Context(), payload.UserName)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// Generic text masks identity discovery vulnerabilities completely
			logErr := fmt.Errorf("login failed: username handle '%s' not found or not active", payload.UserName)
			app.unauthorizedErrorResponse(w, r, logErr, "Invalid username or password")
			return
		}
		wrappedErr := fmt.Errorf("failed executing database user directory lookup matching username: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	// 2. CRYPTOGRAPHICALLY EVALUATE PASSWORD HASH MATCH
	if !MatchesPassword(payload.Password, user.PasswordHash) {
		logErr := fmt.Errorf("login failed: password signature mismatch verification for user ID: %d", user.Id)
		app.unauthorizedErrorResponse(w, r, logErr, "Invalid username or password")
		return
	}

	// 3. SECURE SECURITY LIFELINE GENERATION (JWT + COMPLIANT REFRESH PAIR)
	userIDStr := fmt.Sprintf("%d", user.Id)
	accessToken, err := app.authenticator.GenerateToken(userIDStr, user.UserType)
	if err != nil {
		wrappedErr := fmt.Errorf("failed generating access validation token mapping frames: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	plainRefreshToken, err := generateRandomTokenString()
	if err != nil {
		wrappedErr := fmt.Errorf("failed generating cryptographic security refresh entropy blocks: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	refreshHashStr := HashToken(plainRefreshToken)
	refreshTokenExpiry := time.Now().Add(app.config.auth.refreshToken.exp)

	refreshTokenModel := &store.RefreshToken{
		UserId:    user.Id,
		TokenHash: refreshHashStr,
		ExpiresAt: refreshTokenExpiry,
	}

	if err := app.store.RefreshTokens.CreateRefreshToken(r.Context(), refreshTokenModel); err != nil {
		wrappedErr := fmt.Errorf("failed serialization persisting refresh token vector blocks: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	// 4. EMBARK DATA PACKETS OUT INTO LINE TRANSIT STREAM
	responsePayload := LoginResponseData{
		Id:           user.Id,
		AccessToken:  accessToken,
		RefreshToken: plainRefreshToken,
		UserType:     user.UserType, // Evaluates to 'complete'
	}

	if err := app.jsonResponse(w, http.StatusOK, "User authenticated successfully", responsePayload); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling authenticated structural configuration stream packet: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}
}

// resetPasswordHandler godoc
//
//	@Summary		Reset user password using verification token
//	@Description	Updates a user's password securely by checking a short-lived password reset token. Enforces security requirements, including verifying that the new password does not match the existing username handle, and invalidates the token immediately upon completion.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		ResetPasswordRequestPayload	true	"Password reset payload including secure token string and new password string"
//	@Success		200		{object}	EnvelopeSuccessResponse		"Password reset successfully. Please log in."
//	@Failure		400		{object}	EnvelopeErrorResponse		"Malformed payload data, validation constraints failure, or password matches username"
//	@Failure		401		{object}	EnvelopeErrorResponse		"The reset token is invalid, has expired, or is unauthorized"
//	@Failure		500		{object}	EnvelopeErrorResponse		"Internal server error, database mutation fault, or cryptographic processing failure"
//	@Router			/v1/auth/reset-password [post]
func (app *application) resetPasswordHandler(w http.ResponseWriter, r *http.Request) {
	var payload ResetPasswordRequestPayload

	if err := readJSON(w, r, &payload); err != nil {
		wrappedErr := fmt.Errorf("failed parsing/reading inbound password reset request JSON payload: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		wrappedErr := fmt.Errorf("validation failed: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	// 1. CRYPTOGRAPHIC MATCHING AGAINST THE STORAGE INDEX
	// Hash the raw token string provided by the client to locate its footprint in our table
	hashedTokenStr := HashToken(payload.ResetToken)

	// Fetch token metadata from the 1:1 relation database table
	resetTokenRecord, err := app.store.ResetTokens.GetPasswordResetTokenByHash(r.Context(), hashedTokenStr)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			wrappedErr := fmt.Errorf("no active password reset token structure located matching signature profile")
			// Obfuscate error response to mitigate brute forcing or tracking verification tokens
			app.unauthorizedErrorResponse(w, r, wrappedErr, "The password reset token is invalid or has expired")
			return
		}
		app.internalServerError(w, r, fmt.Errorf("database query failure look up on reset token schema: %w", err))
		return
	}

	// 2. ENFORCE TEMPORAL EXPIRATION LIFESPAN (STRICT TOKEN VALIDITY)
	if time.Now().After(resetTokenRecord.ExpiresAt) {
		// Clean up the expired entry asynchronously or inline to protect table space
		_ = app.store.ResetTokens.DeletePasswordResetTokenByUserId(r.Context(), resetTokenRecord.UserId)

		logErr := fmt.Errorf("password reset token verified but past its operational lifetime threshold")
		app.unauthorizedErrorResponse(w, r, logErr, "The password reset token is invalid or has expired")
		return
	}

	// 3. FETCH PROFILE ASSOCIATED SECURELY VIA 1:1 RELATION LINK
	targetUser, err := app.store.Users.GetById(r.Context(), resetTokenRecord.UserId)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			wrappedErr := fmt.Errorf("orphaned token state caught: user ID %d does not exist on core system", resetTokenRecord.UserId)
			app.unauthorizedErrorResponse(w, r, wrappedErr, "The password reset token is invalid or has expired")
			return
		}
		app.internalServerError(w, r, fmt.Errorf("failed fetching user profile during password validation: %w", err))
		return
	}

	// 4. ENFORCE THE USERNAME VS PASSWORD TRUTH MATRIX
	if payload.Password == targetUser.UserName {
		wrappedErr := fmt.Errorf("user ID %d attempted to use their username as their password security token", targetUser.Id)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	// 5. HASH THE NEW PASSWORD SAFELY
	passwordHashStr, err := HashPassword(payload.Password)
	if err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed hashing password: %w", err))
		return
	}

	// 6. UPDATE THE DATABASE RECORD
	err = app.store.Users.ResetPassword(r.Context(), targetUser.Id, passwordHashStr)
	if err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed updating password record: %w", err))
		return
	}

	// 7. ANTI-REPLAY ENFORCEMENT: IMMEDIATE ONE-TIME TOKEN DELETION
	// Crucial step: Erase the token from the 1:1 table immediately so it cannot be reused
	if err := app.store.ResetTokens.DeletePasswordResetTokenByUserId(r.Context(), targetUser.Id); err != nil {
		// Log the error internally but do not fail the request since the user's password has updated successfully
		wrappedErr := fmt.Errorf("post-reset token invalidation cleanup failed for user ID %d: %w", targetUser.Id, err)
		app.logger.Error(wrappedErr.Error())
	}

	// 8. RETURN SUCCESS
	if err := app.jsonResponse(w, http.StatusOK, "Password reset successfully. Please log in.", nil); err != nil {
		app.internalServerError(w, r, err)
	}
}

// // googleLoginHandler godoc
// //
// //	@Summary		Initiate Google OAuth Handshake Redirection
// //	@Description	Generates a secure, short-lived cryptographic state parameter to protect against CSRF, constructs the Google authorization URL using nested config properties, and issues a 302 redirect.
// //	@Tags			Auth
// //	@Produce		json
// //	@Success		302	"Redirects browser to accounts.google.com"
// //	@Failure		500	{object}	EnvelopeErrorResponse	"State generation failure"
// //	@Router			/v1/auth/google/login [get]
// func (app *application) googleLoginHandler(w http.ResponseWriter, r *http.Request) {
// 	// 1. GENERATE SECURE STATE USING YOUR EXISTING UTILITY
// 	stateToken, err := generateRandomTokenString()
// 	if err != nil {
// 		wrappedErr := fmt.Errorf("failed generating cryptographically secure state token: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	// NEW: SAVE THE STATE IN A SECURE, SHORT-LIVED COOKIE BEFORE REDIRECTING
// 	http.SetCookie(w, &http.Cookie{
// 		Name:     "oauth_state",
// 		Value:    stateToken,
// 		Path:     "/",
// 		MaxAge:   600,                  // 10 minutes is plenty of time to log in
// 		HttpOnly: true,                 // Crucial: Frontend JavaScript cannot steal this cookie
// 		Secure:   true,                 // In production, cookie only travels over HTTPS
// 		SameSite: http.SameSiteLaxMode, // Protects cookie tracking context
// 	})

// 	// 2. CONSTRUCT THE OUTBOUND URL USING YOUR CFG STRUCTURE
// 	googleAuthBaseURL := "https://accounts.google.com/o/oauth2/v2/auth"

// 	params := url.Values{}
// 	params.Set("client_id", app.config.oauth.google.clientID)
// 	params.Set("redirect_uri", app.config.oauth.google.redirectURL)
// 	params.Set("response_type", "code")
// 	params.Set("scope", "openid profile email")
// 	params.Set("state", stateToken) // Google will return this exact string back to us
// 	params.Set("access_type", "offline")
// 	params.Set("prompt", "select_account")

// 	finalRedirectURL := fmt.Sprintf("%s?%s", googleAuthBaseURL, params.Encode())

// 	app.logger.Infow("initiating google oauth redirect", "state", stateToken)

// 	// 3. EXECUTE REDIRECT
// 	http.Redirect(w, r, finalRedirectURL, http.StatusTemporaryRedirect)
// }

// // googleCallbackHandler godoc
// //
// //	@Summary		Handle Google OAuth Callback Verification
// //	@Description	Receives the short-lived authorization code from Google, exchanges it for identity tokens, evaluates the registration state matrix, and returns a JSON session payload or registration pending metrics.
// //	@Tags			Auth
// //	@Produce		json
// //	@Success		200	{object}	EnvelopeSuccessResponse{data=GoogleOAuthResponseData}		"Login successful. JWT issued."
// //	@Success		201	{object}	EnvelopeSuccessResponse{data=OAuthSignupPendingResponse}	"New profile initialized successfully. Redirect to completion step required."
// //	@Failure		400	{object}	EnvelopeErrorResponse										"Missing authorization parameter parameters or CSRF security state breach"
// //	@Failure		500	{object}	EnvelopeErrorResponse										"Internal server error or identity exchange mutation fault"
// //	@Router			/v1/auth/google/callback [get]
// func (app *application) googleCallbackHandler(w http.ResponseWriter, r *http.Request) {
// 	ctx := r.Context()

// 	// 1. EXTRACT URL PARAMETERS SENT BY GOOGLE
// 	code := r.URL.Query().Get("code")
// 	stateReceived := r.URL.Query().Get("state")

// 	if code == "" {
// 		app.badRequestResponse(w, r, errors.New("missing temporary authorization code parameter from google redirect payload"))
// 		return
// 	}

// 	// 2. CRYPTOGRAPHIC STATE VALIDATION (No longer optional!)
// 	// Retrieve the original state token we saved in the user's browser cookie
// 	stateCookie, err := r.Cookie("oauth_state")
// 	if err != nil {
// 		app.badRequestResponse(w, r, errors.New("missing or expired security state cookie"))
// 		return
// 	}

// 	// Strict check: Does the state from Google match the cookie?
// 	if stateReceived == "" || stateReceived != stateCookie.Value {
// 		app.badRequestResponse(w, r, errors.New("unauthorized security state mismatch: possible CSRF fraud detected"))
// 		return
// 	}

// 	// 3. STATE CLEANUP
// 	// Delete the state cookie instantly since it has served its security purpose
// 	http.SetCookie(w, &http.Cookie{
// 		Name:     "oauth_state",
// 		Path:     "/",
// 		MaxAge:   -1, // -1 tells the browser to wipe it from memory immediately
// 		HttpOnly: true,
// 		Secure:   true,
// 	})

// 	app.logger.Infow("google oauth security check passed, proceeding to token exchange", "code", code)

// 	// 4. EXCHANGE THE AUTHORIZATION CODE FOR GOOGLE ACCESS TOKENS
// 	tokenURL := "https://oauth2.googleapis.com/token"
// 	formValues := url.Values{}
// 	formValues.Set("client_id", app.config.oauth.google.clientID)
// 	formValues.Set("client_secret", app.config.oauth.google.clientSecret)
// 	formValues.Set("redirect_uri", app.config.oauth.google.redirectURL)
// 	formValues.Set("code", code)
// 	formValues.Set("grant_type", "authorization_code")

// 	resp, err := http.PostForm(tokenURL, formValues)
// 	if err != nil {
// 		wrappedErr := fmt.Errorf("failed executing direct back-channel token exchange handshake request with google: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}
// 	defer resp.Body.Close()

// 	if resp.StatusCode != http.StatusOK {
// 		var errMap map[string]interface{}
// 		_ = json.NewDecoder(resp.Body).Decode(&errMap)
// 		wrappedErr := fmt.Errorf("google token exchange endpoint rejected payload with status code %d: %v", resp.StatusCode, errMap)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	var tokenData GoogleTokenResponse
// 	if err := json.NewDecoder(resp.Body).Decode(&tokenData); err != nil {
// 		wrappedErr := fmt.Errorf("failed decoding token response payload object stream from google servers: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	// 5. FETCH THE UNIQUE GOOGLE USER PROFILE METADATA USING THE RETRIEVED ACCESS TOKEN
// 	userInfoURL := fmt.Sprintf("https://www.googleapis.com/oauth2/v3/userinfo?access_token=%s", url.QueryEscape(tokenData.AccessToken))
// 	userResp, err := http.Get(userInfoURL)
// 	if err != nil {
// 		wrappedErr := fmt.Errorf("failed executing profile request to google resource service: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}
// 	defer userResp.Body.Close()

// 	if userResp.StatusCode != http.StatusOK {
// 		wrappedErr := fmt.Errorf("failed retrieving google user info metadata profile, resource status code: %d", userResp.StatusCode)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	var googleUser GoogleUserInfo
// 	if err := json.NewDecoder(userResp.Body).Decode(&googleUser); err != nil {
// 		wrappedErr := fmt.Errorf("failed decoding user info structure response context stream: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	// 6. EXECUTE YOUR SYSTEM EVALUATION MATRIX
// 	// Scan your tracking table for this unique Google identifier 'sub'
// 	oauthAccount, err := app.store.OAuth.GetOAuthAccountByProviderDetails(ctx, "google", googleUser.Sub)

// 	if err != nil && !errors.Is(err, store.ErrNotFound) {
// 		wrappedErr := fmt.Errorf("database pipeline lookup failure checking existing social tracking keys: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	var finalUserID int64

// 	// CONDITION A: BRAND NEW VISITOR (Google account doesn't exist in our DB yet)
// 	if errors.Is(err, store.ErrNotFound) {
// 		// 1. Initialize the structs with required business parameters
// 		newUser := &store.User{
// 			Status: "pending", // System baseline default status
// 		}

// 		newOAuthMapping := &store.UserOAuthAccount{
// 			Provider:           "google",
// 			ProviderUserId:     googleUser.Sub,
// 			LinkedDuringSignup: true, // Permanently lock the link down
// 		}

// 		// 2. Fire the encapsulated store transaction routine
// 		err = app.store.OAuth.RegisterNewOAuthUser(ctx, newUser, newOAuthMapping)
// 		if err != nil {
// 			wrappedErr := fmt.Errorf("transaction pipeline failed executing profile initialization routines: %w", err)
// 			app.internalServerError(w, r, wrappedErr)
// 			return
// 		}

// 		// Capture the generated id populated by your RETURNING id database query
// 		finalUserID = newUser.Id

// 		app.logger.Infow("new user initialized via google sign-up track, blocking session and redirecting", "user_id", finalUserID)
		
// 		responseData := OAuthSignupPendingResponse{
// 			UserId: finalUserID,
// 			Status: newUser.Status,
// 		}

// 		// 3. Return the JSON payload with an HTTP 201 Created status
// 		if err := app.jsonResponse(w, http.StatusCreated, "New user tracking profile initialized successfully", responseData); err != nil {
// 			app.internalServerError(w, r, err)
// 		}
// 		return
// 	}

// 	// Extract details if the tracking row already existed
//     finalUserID = oauthAccount.UserId

//     // CONDITION B: GOOGLE RECORD EXISTS, BUT THE CORE PROFILE STATUS IS STILL PENDING
//     if oauthAccount.UserStatus == "pending" {
//         app.logger.Infow("returning pending registration tracker caught", "user_id", finalUserID)

//         // Structure the response payload using your named struct instead of redirecting
//         responseData := OAuthSignupPendingResponse{
//             UserId: finalUserID,
//             Status: oauthAccount.UserStatus, // will be "pending"
//         }

//         // Return the JSON payload with an HTTP 200 OK status
//         if err := app.jsonResponse(w, http.StatusOK, "Existing user registration profile is still pending completion", responseData); err != nil {
//             app.internalServerError(w, r, err)
//         }
//         return
//     }

// 	// CONDITION C: GOOGLE RECORD EXISTS AND IS FULLY COMPLETE
// 	app.logger.Infow("user identity successfully resolved and authorized via google track", "user_id", finalUserID)

// 	// 7.SECURE SECURITY LIFELINE GENERATION (JWT + COMPLIANT REFRESH PAIR)

// 	userIDStr := fmt.Sprintf("%d", finalUserID)
// 	accessToken, err := app.authenticator.GenerateToken(userIDStr, oauthAccount.UserType)
// 	if err != nil {
// 		wrappedErr := fmt.Errorf("failed generating access validation token mapping frames: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	plainRefreshToken, err := generateRandomTokenString()
// 	if err != nil {
// 		wrappedErr := fmt.Errorf("failed generating cryptographic security refresh entropy blocks: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	refreshHashStr := HashToken(plainRefreshToken)
// 	refreshTokenExpiry := time.Now().Add(app.config.auth.refreshToken.exp)

// 	refreshTokenModel := &store.RefreshToken{
// 		UserId:    finalUserID,
// 		TokenHash: refreshHashStr,
// 		ExpiresAt: refreshTokenExpiry,
// 	}

// 	if err := app.store.RefreshTokens.CreateRefreshToken(r.Context(), refreshTokenModel); err != nil {
// 		wrappedErr := fmt.Errorf("failed serialization persisting refresh token vector blocks: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	// 4. EMBARK DATA PACKETS OUT INTO LINE TRANSIT STREAM
// 	responsePayload := GoogleOAuthResponseData{
// 		Id:           finalUserID,
// 		AccessToken:  accessToken,
// 		RefreshToken: plainRefreshToken,
// 		UserType:     oauthAccount.UserType, // Evaluates to 'complete'
// 	}

// 	if err := app.jsonResponse(w, http.StatusOK, "Google authentication authorized successfully. User session ready.", responsePayload); err != nil {
// 		wrappedErr := fmt.Errorf("failed marshalling authenticated structural configuration stream packet: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 	}

// }


// // 2. HANDLER IMPLEMENTATION

// // googleMobileCallbackHandler godoc
// //
// //	@Summary		Handle Google OAuth Code From Mobile App
// //	@Description	Receives a short-lived authorization code caught by the mobile application, runs a direct back-channel token exchange with Google, evaluates local profile states, and returns either session tokens or pending parameters.
// //	@Tags			Auth
// //	@Accept			json
// //	@Produce		json
// //	@Param			payload	body		GoogleMobileCallbackPayload	true	"The authorization code captured by the mobile app deep link"
// //	@Success		200		{object}	EnvelopeSuccessResponse{data=GoogleOAuthResponseData}		"Login successful. User session tokens ready."
// //	@Success		201		{object}	EnvelopeSuccessResponse{data=OAuthSignupPendingResponse}	"New profile created. Mobile app must redirect to signup completion steps."
// //	@Failure		400		{object}	EnvelopeErrorResponse										"Payload structure or validation constraints error"
// //	@Failure		500		{object}	EnvelopeErrorResponse										"Internal token exchange or database transaction fault"
// //	@Router			/v1/auth/google/callback [post]
// func (app *application) googleMobileCallbackHandler(w http.ResponseWriter, r *http.Request) {
// 	ctx := r.Context()

// 	// 1. READ CODE PAYLOAD FROM MOBILE APP POST BODY
// 	var payload GoogleMobileCallbackPayload
// 	if err := readJSON(w, r, &payload); err != nil {
// 		app.badRequestResponse(w, r, fmt.Errorf("failed parsing mobile token request payload: %w", err))
// 		return
// 	}

// 	if err := Validate.Struct(payload); err != nil {
// 		app.badRequestResponse(w, r, fmt.Errorf("payload validation constraints violated: %w", err))
// 		return
// 	}

// 	app.logger.Infow("received mobile oauth code, initiating server back-channel exchange", "code", payload.Code)

// 	// 2. EXCHANGE AUTHORIZATION CODE FOR GOOGLE METADATA TOKENS
// 	tokenURL := "https://oauth2.googleapis.com/token"
// 	formValues := url.Values{}
// 	formValues.Set("client_id", app.config.oauth.google.clientID)
// 	formValues.Set("client_secret", app.config.oauth.google.clientSecret)
// 	formValues.Set("code", payload.Code)
// 	formValues.Set("grant_type", "authorization_code")
	
// 	// CRITICAL: Must exactly match the redirect URI registered in Google Console for mobile clients
// 	formValues.Set("redirect_uri", app.config.oauth.google.redirectURL)

// 	resp, err := http.PostForm(tokenURL, formValues)
// 	if err != nil {
// 		wrappedErr := fmt.Errorf("failed executing direct back-channel token exchange handshake request with google: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}
// 	defer resp.Body.Close()

// 	if resp.StatusCode != http.StatusOK {
// 		var errMap map[string]interface{}
// 		_ = json.NewDecoder(resp.Body).Decode(&errMap)
// 		wrappedErr := fmt.Errorf("google token exchange endpoint rejected payload with status code %d: %v", resp.StatusCode, errMap)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	var tokenData GoogleTokenResponse
// 	if err := json.NewDecoder(resp.Body).Decode(&tokenData); err != nil {
// 		wrappedErr := fmt.Errorf("failed decoding token response payload object stream from google servers: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	// 3. FETCH USER IDENTITY METADATA VIA UNIQUE ACCESS BADGE
// 	userInfoURL := fmt.Sprintf("https://www.googleapis.com/oauth2/v3/userinfo?access_token=%s", url.QueryEscape(tokenData.AccessToken))
// 	userResp, err := http.Get(userInfoURL)
// 	if err != nil {
// 		wrappedErr := fmt.Errorf("failed executing profile request to google resource service: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}
// 	defer userResp.Body.Close()

// 	if userResp.StatusCode != http.StatusOK {
// 		wrappedErr := fmt.Errorf("failed retrieving google user info metadata profile, resource status code: %d", userResp.StatusCode)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	var googleUser GoogleUserInfo
// 	if err := json.NewDecoder(userResp.Body).Decode(&googleUser); err != nil {
// 		wrappedErr := fmt.Errorf("failed decoding user info structure response context stream: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	// 4. EXECUTE LOCAL ACCOUNT EVALUATION SYSTEM MATRIX
// 	oauthAccount, err := app.store.OAuth.GetOAuthAccountByProviderDetails(ctx, "google", googleUser.Sub)
// 	if err != nil && !errors.Is(err, store.ErrNotFound) {
// 		wrappedErr := fmt.Errorf("database pipeline lookup failure checking existing social tracking keys: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	var finalUserID int64

// 	// CONDITION A: BRAND NEW VISITOR (Registration Track)
// 	if errors.Is(err, store.ErrNotFound) {
// 		newUser := &store.User{
// 			Status: "pending", // Baseline initialization tracking value
// 		}

// 		newOAuthMapping := &store.UserOAuthAccount{
// 			Provider:           "google",
// 			ProviderUserId:     googleUser.Sub,
// 			LinkedDuringSignup: true,
// 		}

// 		err = app.store.OAuth.RegisterNewOAuthUser(ctx, newUser, newOAuthMapping)
// 		if err != nil {
// 			wrappedErr := fmt.Errorf("transaction pipeline failed executing profile initialization routines: %w", err)
// 			app.internalServerError(w, r, wrappedErr)
// 			return
// 		}

// 		finalUserID = newUser.Id
// 		app.logger.Infow("new mobile profile initialized via google track, structural completion required", "user_id", finalUserID)

// 		responseData := OAuthSignupPendingResponse{
// 			UserId: finalUserID,
// 			Status: newUser.Status,
// 		}

// 		// Returns 201 Created to instruct the mobile client to navigate to the phone collection layout screen
// 		if err := app.jsonResponse(w, http.StatusCreated, "New user tracking profile initialized successfully", responseData); err != nil {
// 			app.internalServerError(w, r, err)
// 		}
// 		return
// 	}

// 	// Extract target user mappings if found
// 	finalUserID = oauthAccount.UserId

// 	// CONDITION B: USER EXISTS BUT BASE PROFILE REGISTRATION IS STILL INCOMPLETE
// 	if oauthAccount.UserStatus == "pending" {
// 		app.logger.Infow("returning mobile pending registration tracker state", "user_id", finalUserID)

// 		responseData := OAuthSignupPendingResponse{
// 			UserId: finalUserID,
// 			Status: oauthAccount.UserStatus,
// 		}

// 		if err := app.jsonResponse(w, http.StatusOK, "Existing user registration profile is still pending completion", responseData); err != nil {
// 			app.internalServerError(w, r, err)
// 		}
// 		return
// 	}

// 	// CONDITION C: PROFILE VALID AND FULLY COMPLETE (Login Track)
// 	app.logger.Infow("user identity successfully verified via mobile google flow", "user_id", finalUserID)

// 	// 5. ISSUE APPLICATION SECURITY LIFELINE LIFECYCLES (JWT + REFRESH TOKEN PAIR)
// 	userIDStr := fmt.Sprintf("%d", finalUserID)
// 	accessToken, err := app.authenticator.GenerateToken(userIDStr, oauthAccount.UserType)
// 	if err != nil {
// 		wrappedErr := fmt.Errorf("failed generating access validation token mapping frames: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	plainRefreshToken, err := generateRandomTokenString()
// 	if err != nil {
// 		wrappedErr := fmt.Errorf("failed generating cryptographic security refresh entropy blocks: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	refreshHashStr := HashToken(plainRefreshToken)
// 	refreshTokenExpiry := time.Now().Add(app.config.auth.refreshToken.exp)

// 	refreshTokenModel := &store.RefreshToken{
// 		UserId:    finalUserID,
// 		TokenHash: refreshHashStr,
// 		ExpiresAt: refreshTokenExpiry,
// 	}

// 	if err := app.store.RefreshTokens.CreateRefreshToken(ctx, refreshTokenModel); err != nil {
// 		wrappedErr := fmt.Errorf("failed serialization persisting refresh token vector blocks: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	// 6. RETURN RESPONSIVE SESSION METRICS PACKETS TO MOBILE ENGINE
// 	responsePayload := GoogleOAuthResponseData{
// 		Id:           finalUserID,
// 		AccessToken:  accessToken,
// 		RefreshToken: plainRefreshToken,
// 		UserType:     oauthAccount.UserType,
// 	}

// 	if err := app.jsonResponse(w, http.StatusOK, "Google authentication authorized successfully. User session ready.", responsePayload); err != nil {
// 		app.logger.Errorw("failed marshalling authenticated structural configuration stream packet", "error", err)
// 	}
// }



// // 2. HANDLER IMPLEMENTATION

// // googleMobileCallbackHandler godoc
// //
// //	@Summary		Handle Google OAuth Access Token From Mobile App
// //	@Description	Receives a short-lived access token caught by the native mobile application SDK, runs a direct validation handshake verification check with Google, evaluates local profile states, and returns either session tokens or pending parameters.
// //	@Tags			Auth
// //	@Accept			json
// //	@Produce		json
// //	@Param			payload	body		GoogleMobileCallbackPayload	true	"The raw Google access token captured by the mobile client app"
// //	@Success		200		{object}	EnvelopeSuccessResponse{data=GoogleOAuthResponseData}		"Login successful. User session tokens ready."
// //	@Success		201		{object}	EnvelopeSuccessResponse{data=OAuthSignupPendingResponse}	"New profile created. Mobile app must redirect to signup completion steps."
// //	@Failure		400		{object}	EnvelopeErrorResponse										"Payload structure, sanitation validation constraints, or token verification error"
// //	@Failure		500		{object}	EnvelopeErrorResponse										"Internal database transaction fault"
// //	@Router			/v1/auth/google/callback [post]
// func (app *application) googleMobileCallbackHandler(w http.ResponseWriter, r *http.Request) {
// 	ctx := r.Context()

// 	// 1. READ ACCESS TOKEN PAYLOAD FROM MOBILE APP POST BODY
// 	var payload GoogleMobileCallbackPayload
// 	if err := readJSON(w, r, &payload); err != nil {
// 		app.badRequestResponse(w, r, fmt.Errorf("failed parsing mobile token request payload: %w", err))
// 		return
// 	}

// 	if err := Validate.Struct(payload); err != nil {
// 		app.badRequestResponse(w, r, fmt.Errorf("payload validation constraints violated: %w", err))
// 		return
// 	}

// 	// SANITATION: Strip out optional "Bearer " prefixing structures if passed by the client framework
// 	accessTokenFromClient := strings.TrimSpace(payload.AccessToken)
// 	if strings.HasPrefix(strings.ToLower(accessTokenFromClient), "bearer ") {
// 		accessTokenFromClient = strings.TrimSpace(accessTokenFromClient[7:])
// 	}

// 	if accessTokenFromClient == "" {
// 		app.badRequestResponse(w, r, errors.New("invalid or empty access token payload parameter"))
// 		return
// 	}

// 	app.logger.Infow("received mobile oauth token, initiating verification check handshake", "token_truncated", accessTokenFromClient[:8]+"...")

// 	// 2. FETCH USER IDENTITY METADATA VIA UNIQUE ACCESS BADGE (DIRECT VERIFICATION)
// 	userInfoURL := fmt.Sprintf("https://www.googleapis.com/oauth2/v3/userinfo?access_token=%s", url.QueryEscape(accessTokenFromClient))
// 	userResp, err := http.Get(userInfoURL)
// 	if err != nil {
// 		wrappedErr := fmt.Errorf("failed executing profile validation request to google resource service: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}
// 	defer userResp.Body.Close()

// 	if userResp.StatusCode != http.StatusOK {
// 		app.badRequestResponse(w, r, fmt.Errorf("google token verification endpoint rejected token, resource status code: %d", userResp.StatusCode))
// 		return
// 	}

// 	var googleUser GoogleUserInfo
// 	if err := json.NewDecoder(userResp.Body).Decode(&googleUser); err != nil {
// 		wrappedErr := fmt.Errorf("failed decoding user info structure response context stream: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	// 4. EXECUTE LOCAL ACCOUNT EVALUATION SYSTEM MATRIX (UNCHANGED FLOW)
// 	oauthAccount, err := app.store.OAuth.GetOAuthAccountByProviderDetails(ctx, "google", googleUser.Sub)
// 	if err != nil && !errors.Is(err, store.ErrNotFound) {
// 		wrappedErr := fmt.Errorf("database pipeline lookup failure checking existing social tracking keys: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	var finalUserID int64

// 	// CONDITION A: BRAND NEW VISITOR (Registration Track)
// 	if errors.Is(err, store.ErrNotFound) {
// 		newUser := &store.User{
// 			Status: "pending", // Baseline initialization tracking value
// 		}

// 		newOAuthMapping := &store.UserOAuthAccount{
// 			Provider:           "google",
// 			ProviderUserId:     googleUser.Sub,
// 			LinkedDuringSignup: true,
// 		}

// 		err = app.store.OAuth.RegisterNewOAuthUser(ctx, newUser, newOAuthMapping)
// 		if err != nil {
// 			wrappedErr := fmt.Errorf("transaction pipeline failed executing profile initialization routines: %w", err)
// 			app.internalServerError(w, r, wrappedErr)
// 			return
// 		}

// 		finalUserID = newUser.Id
// 		app.logger.Infow("new mobile profile initialized via google track, structural completion required", "user_id", finalUserID)

// 		responseData := OAuthSignupPendingResponse{
// 			UserId: finalUserID,
// 			Status: newUser.Status,
// 		}

// 		// Returns 201 Created to instruct the mobile client to navigate to the phone collection layout screen
// 		if err := app.jsonResponse(w, http.StatusCreated, "New user tracking profile initialized successfully", responseData); err != nil {
// 			app.internalServerError(w, r, err)
// 		}
// 		return
// 	}

// 	// Extract target user mappings if found
// 	finalUserID = oauthAccount.UserId

// 	// CONDITION B: USER EXISTS BUT BASE PROFILE REGISTRATION IS STILL INCOMPLETE
// 	if oauthAccount.UserStatus == "pending" {
// 		app.logger.Infow("returning mobile pending registration tracker state", "user_id", finalUserID)

// 		responseData := OAuthSignupPendingResponse{
// 			UserId: finalUserID,
// 			Status: oauthAccount.UserStatus,
// 		}

// 		if err := app.jsonResponse(w, http.StatusOK, "Existing user registration profile is still pending completion", responseData); err != nil {
// 			app.internalServerError(w, r, err)
// 		}
// 		return
// 	}

// 	// CONDITION C: PROFILE VALID AND FULLY COMPLETE (Login Track)
// 	app.logger.Infow("user identity successfully verified via mobile google flow", "user_id", finalUserID)

// 	// 5. ISSUE APPLICATION SECURITY LIFELINE LIFECYCLES (JWT + REFRESH TOKEN PAIR)
// 	userIDStr := fmt.Sprintf("%d", finalUserID)
// 	accessToken, err := app.authenticator.GenerateToken(userIDStr, oauthAccount.UserType)
// 	if err != nil {
// 		wrappedErr := fmt.Errorf("failed generating access validation token mapping frames: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	plainRefreshToken, err := generateRandomTokenString()
// 	if err != nil {
// 		wrappedErr := fmt.Errorf("failed generating cryptographic security refresh entropy blocks: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	refreshHashStr := HashToken(plainRefreshToken)
// 	refreshTokenExpiry := time.Now().Add(app.config.auth.refreshToken.exp)

// 	refreshTokenModel := &store.RefreshToken{
// 		UserId:    finalUserID,
// 		TokenHash: refreshHashStr,
// 		ExpiresAt: refreshTokenExpiry,
// 	}

// 	if err := app.store.RefreshTokens.CreateRefreshToken(ctx, refreshTokenModel); err != nil {
// 		wrappedErr := fmt.Errorf("failed serialization persisting refresh token vector blocks: %w", err)
// 		app.internalServerError(w, r, wrappedErr)
// 		return
// 	}

// 	// 6. RETURN RESPONSIVE SESSION METRICS PACKETS TO MOBILE ENGINE
// 	responsePayload := GoogleOAuthResponseData{
// 		Id:           finalUserID,
// 		AccessToken:  accessToken,
// 		RefreshToken: plainRefreshToken,
// 		UserType:     oauthAccount.UserType,
// 	}

// 	if err := app.jsonResponse(w, http.StatusOK, "Google authentication authorized successfully. User session ready.", responsePayload); err != nil {
// 		app.logger.Errorw("failed marshalling authenticated structural configuration stream packet", "error", err)
// 	}
// }



// 2. CLEAN HANDLER IMPLEMENTATION

// verifyGoogleAuthHandler godoc
//
//	@Summary		Verify Google Token from Mobile Client
//	@Description	Receives a Google access token from the mobile app, validates it with Google, determines account state, and returns session tokens.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		GoogleAuthPayload	true	"Google Access Token payload"
//	@Success		200		{object}	EnvelopeSuccessResponse{data=LoginResponse}			"Login successful. Local session tokens ready."
//	@Success		201		{object}	EnvelopeSuccessResponse{data=PendingUserResponse}	"New profile created. Onboarding required."
//	@Failure		400		{object}	EnvelopeErrorResponse								"Invalid token or request body format error"
//	@Failure		500		{object}	EnvelopeErrorResponse								"Database transaction failure"
//	@Router			/v1/auth/google/callback [post]
func (app *application) verifyGoogleAuthHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// 1. INGEST AND VALIDATE THE PAYLOAD
	var payload GoogleAuthPayload
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("failed to parse json body: %w", err))
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("payload validation failed: %w", err))
		return
	}

	// SANITATION: Strip out "Bearer " if the mobile framework automatically attached it
	token := strings.TrimSpace(payload.AccessToken)
	if strings.HasPrefix(strings.ToLower(token), "bearer ") {
		token = strings.TrimSpace(token[7:])
	}

	if token == "" {
		app.badRequestResponse(w, r, errors.New("access token cannot be empty"))
		return
	}

	app.logger.Infow("received mobile google token, verifying with google", "token_preview", token[:8]+"...")

	// 2. VERIFY THE TOKEN DIRECTLY WITH GOOGLE
	verifyURL := fmt.Sprintf("https://www.googleapis.com/oauth2/v3/userinfo?access_token=%s", url.QueryEscape(token))
	resp, err := http.Get(verifyURL)
	if err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed reaching google verification servers: %w", err))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		app.badRequestResponse(w, r, fmt.Errorf("google rejected this access token with status: %d", resp.StatusCode))
		return
	}

	var googleProfile GoogleProfile
	if err := json.NewDecoder(resp.Body).Decode(&googleProfile); err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed to decode google user info JSON: %w", err))
		return
	}

	// 3. LOOK UP THE ACCOUNT IN OUR DATABASE
	account, err := app.store.OAuth.GetOAuthAccountByProviderDetails(ctx, "google", googleProfile.GoogleID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		app.internalServerError(w, r, fmt.Errorf("database lookup error checking social account: %w", err))
		return
	}

	var userID int64

	// ── CONDITION A: BRAND NEW USER (Sign-Up Track)
	if errors.Is(err, store.ErrNotFound) {
		newUser := &store.User{
			Status: "pending", // Baseline status for incomplete registrations
		}

		newOAuthLink := &store.UserOAuthAccount{
			Provider:           "google",
			ProviderUserId:     googleProfile.GoogleID,
			LinkedDuringSignup: true,
		}

		err = app.store.OAuth.RegisterNewOAuthUser(ctx, newUser, newOAuthLink)
		if err != nil {
			app.internalServerError(w, r, fmt.Errorf("failed to register new social user transaction: %w", err))
			return
		}

		userID = newUser.Id
		app.logger.Infow("created fresh pending user profile via google", "user_id", userID)

		pendingResponse := PendingUserResponse{
			UserID: userID,
			Status: newUser.Status,
		}

		// Return 201 Created to signal the mobile app to show onboarding screens
		if err := app.jsonResponse(w, http.StatusCreated, "New user registered successfully, onboarding required", pendingResponse); err != nil {
			app.internalServerError(w, r, err)
		}
		return
	}

	// Extract the actual local database user ID mapping if they already exist
	userID = account.UserId

	// ── CONDITION B: USER EXISTS BUT ONBOARDING IS INCOMPLETE
	if account.UserStatus == "pending" {
		app.logger.Infow("returning pending registration state for existing user", "user_id", userID)

		pendingResponse := PendingUserResponse{
			UserID: userID,
			Status: account.UserStatus,
		}

		if err := app.jsonResponse(w, http.StatusOK, "User account is still pending profile completion", pendingResponse); err != nil {
			app.internalServerError(w, r, err)
		}
		return
	}

	// ── CONDITION C: THE ACTIVE, RETURNING LOGIN USER
	app.logger.Infow("user successfully authenticated via google", "user_id", userID)

	// 4. GENERATE OUR REGEN APP SESSION TOKENS (JWT + REFRESH)
	userIDStr := fmt.Sprintf("%d", userID)
	accessToken, err := app.authenticator.GenerateToken(userIDStr, account.UserType)
	if err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed to generate app access token: %w", err))
		return
	}

	plainRefreshToken, err := generateRandomTokenString()
	if err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed to generate app refresh token: %w", err))
		return
	}

	refreshTokenHash := HashToken(plainRefreshToken)
	refreshTokenExpiry := time.Now().Add(app.config.auth.refreshToken.exp)

	refreshTokenModel := &store.RefreshToken{
		UserId:    userID,
		TokenHash: refreshTokenHash,
		ExpiresAt: refreshTokenExpiry,
	}

	if err := app.store.RefreshTokens.CreateRefreshToken(ctx, refreshTokenModel); err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed to save refresh token hash: %w", err))
		return
	}

	// 5. SHIP TOKENS BACK DOWN TO MOBILE CLIENT
	loginResponse := LoginResponse{
		UserID:       userID,
		AccessToken:  accessToken,
		RefreshToken: plainRefreshToken,
		UserType:     account.UserType,
	}

	if err := app.jsonResponse(w, http.StatusOK, "Authentication successful. Session active.", loginResponse); err != nil {
		app.logger.Errorw("failed serialization writing login response payload", "error", err)
	}
}