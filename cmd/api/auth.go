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
	Username   *string `json:"username"`
}

type CompleteProfileRequestPayload struct {
	Id       int64  `json:"id" validate:"required,gt=0"`
	Username string `json:"userName" validate:"required,min=5,max=20,customUsername"`
	Password string `json:"password" validate:"required,min=8,max=20,customPassword,nefield=Username"`
}

type CompleteProfileResponseData struct {
	Id					  int64     `json:"id"`
	AccessToken           string    `json:"accessToken"`
	RefreshToken          string    `json:"refreshToken"`
	UserStatus            string    `json:"userStatus"` // Will be 'complete'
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
	Username string `json:"username" validate:"required,min=5,max=20,customUsername"`
	Password string `json:"password" validate:"required,min=8,max=20"`
}

type LoginResponseData struct {
	Id           int64  `json:"id"`
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	UserType   string `json:"userType"` 
}

type ResetPasswordRequestPayload struct {
	Id          int64  `json:"id" validate:"required"`
	Password    string `json:"password" validate:"required,min=8,max=72, customPassword"`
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
//  @Summary        Verify SMS registration/login code
//  @Description    Validates the 6-digit code against its stored SHA-256 hash block. If valid, deletes the code and returns the user ID, status ('pending' or 'complete'), and the username (which is a string for 'complete' users or a literal null for 'pending' users).
//  @Tags           auth
//  @Accept         json
//  @Produce        json
//  @Param          payload body        VerifyCodeRequestPayload                                    true    "Verification code payload"
//  @Success        200     {object}    main.Envelope{message=string,data=VerifyCodeResponseData}   "Verification code confirmed successfully"
//  @Failure        400     {object}    main.Envelope{error=string}                                 "Malformed payload data or validation constraints failure"
//  @Failure        401     {object}    main.Envelope{error=string}                                 "Verification code expired or incorrect validation strings"
//  @Failure        500     {object}    main.Envelope{error=string}                                 "Internal database storage fault or processing error"
//  @Router         /v1/auth/verify-code [post]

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

	// 1. CONTROL THE CONSISTENT NULLABLE VALUE
	var responseUsername *string
	if targetUser.Status == "complete" {
		// Only point to the string if the user is fully completed
		responseUsername = &targetUser.Username
	} // If pending, responseUsername remains nil, forcing a literal 'null' in the JSON

	responsePayload := VerifyCodeResponseData{
		Id:         targetUser.Id,
		UserStatus: targetUser.Status, // Will safely be "pending" for both new and incomplete users
		Username: responseUsername,
	}

	if err := app.jsonResponse(w, http.StatusOK, "Verification code confirmed successfully", responsePayload); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling successful code validation payload stream: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}

}



// completeProfileHandler godoc
//	@Summary		Complete user profile setup
//	@Description	Finalizes onboarding for a pending user by saving their unique username and hashed password, then issues an Access Token and raw Refresh Token.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		CompleteProfileRequestPayload										true	"Profile completion payload"
//	@Success		200		{object}	main.Envelope{message=string,data=CompleteProfileResponseData}		"Account registration finalized successfully"
//	@Failure		400		{object}	main.Envelope{error=string}											"Malformed payload, validation errors, or username already taken"
//	@Failure		401		{object}	main.Envelope{error=string}											"Invalid account reference or registration is already complete"
//	@Failure		500		{object}	main.Envelope{error=string}											"Internal hashing, data mapping, or storage tracking failure"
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
	updatedUser, err := app.store.Users.CompletePendingUser(r.Context(), payload.Id, payload.Username, passwordHashStr)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// This covers situations where the ID doesn't exist, OR it is already 'complete' (preventing modification)
			logErr := fmt.Errorf("attempted modification of an un-routable or already completed user entry: %d", payload.Id)
			app.unauthorizedErrorResponse(w, r, logErr, "Action unauthorized: Invalid account reference or registration is already complete")
			return
		}
		
		// Cleanly catch the domain conflict error
		if errors.Is(err, store.ErrConflict) {
			app.badRequestResponse(w, r, fmt.Errorf("username '%s' is already taken", payload.Username))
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


	plainRefreshToken, err := generateRefreshTokenString()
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
		Id:                    updatedUser.Id,
		AccessToken:           accessToken,
		RefreshToken:          plainRefreshToken,
		UserStatus:            updatedUser.Status, // Evaluates clean to 'complete'
	}

	if err := app.jsonResponse(w, http.StatusOK, "Account registration finalized successfully", responsePayload); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling finalized structural registration stream packet: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}
}


// refreshTokenHandler godoc
//	@Summary		Rotate session credentials via Refresh Token
//	@Description	Validates an active plaintext refresh token, extends its database expiration lifespan by EXTEND_REFRESH_TOKEN_BY, and issues a new valid Access Token.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		RefreshTokenRequestPayload										true	"Session renewal payload"
//	@Success		200		{object}	main.Envelope{message=string,data=RefreshTokenResponseData}		"Session renewed and tokens issued cleanly"
//	@Failure		400		{object}	main.Envelope{error=string}											"Malformed payload request or validation failure"
//	@Failure		401		{object}	main.Envelope{error=string}											"Refresh token is invalid, revoked, or expired"
//	@Failure		500		{object}	main.Envelope{error=string}											"Internal token generation or database operation failure"
//	@Router			/v1/auth/refresh-token [post]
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
		Id:          session.UserId,
		AccessToken:  newAccessToken,
		RefreshToken: payload.RefreshToken, // Return the original plaintext token back to the client
	}

	if err := app.jsonResponse(w, http.StatusOK, "Session credentials renewed successfully", responsePayload); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling renewed credential token stream wrapper: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}
}


// loginHandler godoc
//	@Summary		User session Authentication via Username and Password
//	@Description	Validates account credentials against stored values and generates an authorized cryptographic session pair.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		LoginRequestPayload												true	"User credentials login payload"
//	@Success		200		{object}	main.Envelope{message=string,data=LoginResponseData}				"User authenticated successfully"
//	@Failure		400		{object}	main.Envelope{error=string}											"Malformed payload data or validation failure"
//	@Failure		401		{object}	main.Envelope{error=string}											"Invalid username or password combinations"
//	@Failure		500		{object}	main.Envelope{error=string}											"Internal cryptographic execution or storage query failure"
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
	user, err := app.store.Users.GetByUsername(r.Context(), payload.Username)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// Generic text masks identity discovery vulnerabilities completely
			logErr := fmt.Errorf("login failed: username handle '%s' not found or not active", payload.Username)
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

	plainRefreshToken, err := generateRefreshTokenString()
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
		UserType:   user.UserType, // Evaluates to 'complete'
	}

	if err := app.jsonResponse(w, http.StatusOK, "User authenticated successfully", responsePayload); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling authenticated structural configuration stream packet: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}
}



// resetPasswordHandler godoc
//  @Summary        Reset user password
//  @Description    Updates a user's password using their account ID. Enforces security requirements, including verifying that the new password does not match the existing username handle.
//  @Tags           auth
//  @Accept         json
//  @Produce        json
//  @Param          payload body        ResetPasswordRequestPayload                                 true    "Password reset payload including user ID and new password string"
//  @Success        200     {object}    main.Envelope{message=string}                               "Password reset successfully. Please log in."
//  @Failure        400     {object}    main.Envelope{error=string}                                 "Malformed payload data, validation constraints failure, or password matches username"
//  @Failure        401     {object}    main.Envelope{error=string}                                 "Invalid account reference, user is not complete, or reset unauthorized"
//  @Failure        500     {object}    main.Envelope{error=string}                                 "Internal server error, database mutation fault, or hashing processing failure"
//  @Router         /v1/auth/reset-password [post]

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

	// 1. FETCH THE USER RECORD TO VERIFY USERNAME
	// We look up the user by ID from the database using a standard GetById store method
	targetUser, err := app.store.Users.GetById(r.Context(), payload.Id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			wrappedErr := fmt.Errorf("user not found: %w", err)
			app.unauthorizedErrorResponse(w, r, wrappedErr, "Invalid account reference or password reset unauthorized")
			return
		}
		app.internalServerError(w, r, fmt.Errorf("failed fetching user profile during password validation: %w", err))
		return
	}

	// 2. ENFORCE THE USERNAME VS PASSWORD TRUTH MATRIX
	// Compare the inbound password directly against their stored username handle
	if payload.Password == targetUser.Username {
		wrappedErr := fmt.Errorf("user ID %d attempted to use their username as their password security token", payload.Id)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	// 3. HASH THE NEW PASSWORD SAFELY
	passwordHashStr, err := HashPassword(payload.Password)
	if err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed hashing password: %w", err))
		return
	}

	// 4. UPDATE THE DATABASE RECORD
	err = app.store.Users.ResetPassword(r.Context(), payload.Id, passwordHashStr)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			logErr := fmt.Errorf("password reset failed: user ID %d not found during password reset attempt", payload.Id)
			app.unauthorizedErrorResponse(w, r, logErr, "Invalid account reference or password reset unauthorized")
			return
		}
		app.internalServerError(w, r, fmt.Errorf("failed updating password record: %w", err))
		return
	}

	// 5. RETURN SUCCESS
	if err := app.jsonResponse(w, http.StatusOK, "Password reset successfully. Please log in.", nil); err != nil {
		app.internalServerError(w, r, err)
	}
}