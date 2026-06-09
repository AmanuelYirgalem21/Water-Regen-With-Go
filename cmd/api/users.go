package main

import (
	"errors"
	"fmt"
	"net/http"
	"time"
	"encoding/json"
	"net/url"
	"strings"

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

type ConfirmPasswordChangePayload struct {
	NewPassword string `json:"newPassword" validate:"required,min=8,max=20,customPassword"`
	Code        string `json:"code" validate:"required,len=6,numeric"`
}

type LinkOAuthPayload struct {
    AccessToken string `json:"accessToken" validate:"required"`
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

// 2. HANDLER IMPLEMENTATIONS

// requestPasswordChangeCodeHandler godoc
//
//	@Summary		Request Password Change Verification Code (Step 1)
//	@Description	Extracts the logged-in user's current verified phone number from context, enforces a 60-second cooling window, and dispatches a 6-digit security verification PIN via SMS under the isolated 'change_password' token type.
//	@Tags			Users
//	@Produce		json
//	@Success		200	{object}	EnvelopeSuccessResponse{data=SendCodeResponse}	"Verification code sent successfully to your registered mobile number"
//	@Failure		429	{object}	EnvelopeErrorResponse							"Rate limit threshold reached (60-second operational cooldown window is active)"
//	@Failure		500	{object}	EnvelopeErrorResponse							"Unexpected internal server or SMS delivery pipeline exception"
//	@Security		BearerAuth
//	@Router			/v1/users/change-password/request [post]
func (app *application) requestPasswordChangeCodeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := app.getUserFromContext(r)

	if user.PhoneNumber == "" {
		app.badRequestResponse(w, r, errors.New("no registered phone number found on your profile to send verification code to"))
		return
	}

	// 1. COOL-DOWN RATE LIMIT GUARD (Now strictly isolated using 'change_password')
	existingCode, err := app.store.Auth.GetVerificationCodeByPhoneAndType(ctx, user.PhoneNumber, "change_password")
	if err == nil {
		timePassed := time.Since(existingCode.UpdatedAt)
		coolDownDuration := 60 * time.Second

		if timePassed < coolDownDuration {
			remainingSeconds := int((coolDownDuration - timePassed).Seconds())
			app.rateLimitExceededResponse(w, r, fmt.Sprintf("%d", remainingSeconds))
			return
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		app.internalServerError(w, r, fmt.Errorf("failed looking up existing verification structures: %w", err))
		return
	}

	// 2. GENERATE AND HASH THE 6-DIGIT CODE
	plainCode, err := generateVerificationCode(6)
	if err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed generating cryptographic token sequence: %w", err))
		return
	}

	hashCode := HashToken(plainCode)

	verificationCode := &store.VerificationCode{
		PhoneNumber: user.PhoneNumber,
		Code:        hashCode,
		CodeType:    "change_password", // <── Secured behind your isolated enum boundary
		ExpiresAt:   time.Now().Add(app.config.sms.exp),
	}

	if err := app.store.Auth.CreateVerificationCode(ctx, verificationCode); err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed persisting verification records to ledger: %w", err))
		return
	}

	// 3. DISPATCH SMS PACKET OVER VENDOR NETWORKS
	smsMessageText := fmt.Sprintf("Your Water-Regen security code for changing password is: %s", plainCode)
	if err := app.sms.Send(ctx, user.PhoneNumber, smsMessageText); err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed routing password change verification SMS outbound: %w", err))
		return
	}

	app.logger.Infow("password change verification code dispatched", "user_id", user.Id)

	responseData := SendCodeResponse{
		ExpiresAt: verificationCode.ExpiresAt,
	}

	if err := app.jsonResponse(w, http.StatusOK, "Verification code sent successfully to your registered mobile number", responseData); err != nil {
		app.internalServerError(w, r, err)
	}
}


// confirmPasswordChangeHandler godoc
//
//	@Summary		Verify Phone Code and Update Password without Old Password (Step 2)
//	@Description	Atomically checks the SMS verification code from the isolated 'change_password' registry. If valid, directly hashes and overwrites the user's password field, bypassing any old password validation checks.
//	@Tags			Users
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		ConfirmPasswordChangePayload	true	"Payload including verification code and the new target password"
//	@Success		200		{object}	EnvelopeSuccessResponse			"Your account password has been updated successfully"
//	@Failure		400		{object}	EnvelopeErrorResponse			"Validation failure, or new password matches username"
//	@Failure		401		{object}	EnvelopeErrorResponse			"The verification code provided is invalid or has expired"
//	@Failure		500		{object}	EnvelopeErrorResponse			"Unexpected database transaction or password hashing exception"
//	@Security		BearerAuth
//	@Router			/v1/users/change-password/confirm [post]
func (app *application) confirmPasswordChangeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := app.getUserFromContext(r)

	var payload ConfirmPasswordChangePayload
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("failed parsing input confirmation payload: %w", err))
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("payload validation constraints violated: %w", err))
		return
	}

	// 1. ATOMIC SMS CODE VERIFICATION (Strictly matching 'change_password')
	existingCode, err := app.store.Auth.GetVerificationCodeByPhoneAndType(ctx, user.PhoneNumber, "change_password")
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			app.unauthorizedErrorResponse(w, r, err, "The verification code provided is invalid or has expired")
			return
		}
		app.internalServerError(w, r, fmt.Errorf("failed fetching verification tracking state: %w", err))
		return
	}

	// Check time expiration bounds
	if time.Now().After(existingCode.ExpiresAt) {
		_ = app.store.Auth.DeleteVerificationCodeByPhoneAndType(ctx, user.PhoneNumber, "change_password")
		app.unauthorizedErrorResponse(w, r, errors.New("code expired"), "The verification code provided is invalid or has expired")
		return
	}

	// Evaluate cryptographic hash match
	inputHashStr := HashToken(payload.Code)
	if existingCode.Code != inputHashStr {
		app.unauthorizedErrorResponse(w, r, errors.New("verification code hash mismatch"), "The verification code provided is invalid or has expired")
		return
	}

	// 2. BUSINESS TRUTH MATRIX GUARDS
	// Prevent users from using their username string as their password
	if payload.NewPassword == user.UserName {
		app.badRequestResponse(w, r, errors.New("your password cannot be identical to your profile username"))
		return
	}

	// 3. HASH AND SAVE NEW PASSWORD
	newPasswordHashStr, err := HashPassword(payload.NewPassword)
	if err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed hashing password structural layers: %w", err))
		return
	}

	// Commits the new hash directly to the database user row
	err = app.store.Users.ResetPassword(ctx, user.Id, newPasswordHashStr)
	if err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed writing updated password data block to ledger: %w", err))
		return
	}

	// 4. ANTI-REPLAY CLEANUP: Clean verification pin map row instantly on success
	if err := app.store.Auth.DeleteVerificationCodeByPhoneAndType(ctx, user.PhoneNumber, "change_password"); err != nil {
		app.logger.Warnw("failed executing one-time change_password code ledger removal", "error", err)
	}

	app.logger.Infow("user verified identity via SMS code and successfully updated password", "user_id", user.Id)

	if err := app.jsonResponse(w, http.StatusOK, "Your account password has been updated successfully", nil); err != nil {
		app.internalServerError(w, r, err)
	}
}

// deleteAccountDirectHandler godoc
//
//	@Summary		Permanently Purge User Account Immediately
//	@Description	Extracts the logged-in user's identity from the context memory token and completely deletes their row record from the database. No confirmation codes or extra payloads required. This action is completely irreversible.
//	@Tags			Users
//	@Produce		json
//	@Success		200	{object}	EnvelopeSuccessResponse	"Your account has been permanently removed from our systems."
//	@Failure		500	{object}	EnvelopeErrorResponse	"Unexpected internal storage error or database mutation fault"
//	@Security		BearerAuth
//	@Router			/v1/users [delete]
func (app *application) deleteAccountDirectHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	
	// Extract the authenticated caller's identity context matrix
	user := app.getUserFromContext(r)

	// Execute the final database row removal operation directly
	err := app.store.Users.DeleteUser(ctx, user.Id)
	if err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed completely purging user row record from core tables: %w", err))
		return
	}

	app.logger.Errorw("account permanently deleted from system data cores via direct call", "user_id", user.Id)
	
	// Return clean success payload response
	if err := app.jsonResponse(w, http.StatusOK, "Your account has been permanently removed from our systems.", nil); err != nil {
		app.internalServerError(w, r, err)
	}
}


// linkGoogleOAuthHandler godoc
//
//	@Summary		Link Google OAuth to Existing Account
//	@Description	Accepts a valid Google access token from an authenticated user, verifies it, checks if the Google account is already linked elsewhere, and creates a local social link with linked_during_signup set to false.
//	@Tags			Users
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		LinkOAuthPayload	true	"Google access token payload"
//	@Success		200		{object}	EnvelopeSuccessResponse	"Google account linked successfully"
//	@Failure		400		{object}	EnvelopeErrorResponse	"Google account already linked or invalid token"
//	@Failure		500		{object}	EnvelopeErrorResponse	"Database connection or mutation fault"
//	@Security		BearerAuth
//	@Router			/v1/users/oauth/link [post]
func (app *application) linkGoogleOAuthHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := app.getUserFromContext(r)

	var payload LinkOAuthPayload
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("failed parsing link payload: %w", err))
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("payload validation failed: %w", err))
		return
	}

	token := strings.TrimSpace(payload.AccessToken)
	if strings.HasPrefix(strings.ToLower(token), "bearer ") {
		token = strings.TrimSpace(token[7:])
	}

	if token == "" {
		app.badRequestResponse(w, r, errors.New("access token cannot be empty"))
		return
	}

	// 1. VERIFY GOOGLE ACCESS TOKEN
	verifyURL := fmt.Sprintf("https://www.googleapis.com/oauth2/v3/userinfo?access_token=%s", url.QueryEscape(token))
	resp, err := http.Get(verifyURL)
	if err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed reaching google verification servers: %w", err))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		app.badRequestResponse(w, r, fmt.Errorf("google verification endpoint rejected token status: %d", resp.StatusCode))
		return
	}

	var googleProfile GoogleProfile
	if err := json.NewDecoder(resp.Body).Decode(&googleProfile); err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed to decode google profile data: %w", err))
		return
	}

	// 2. CONSTRAINT CHECK: Is this Google profile string already claimed anywhere?
	existingLink, err := app.store.OAuth.GetOAuthAccountByProviderDetails(ctx, "google", googleProfile.GoogleID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		app.internalServerError(w, r, fmt.Errorf("database lookup validation error: %w", err))
		return
	}

	if existingLink != nil {
		if existingLink.UserId == user.Id {
			app.badRequestResponse(w, r, errors.New("this specific google account is already linked to your profile"))
		} else {
			app.badRequestResponse(w, r, errors.New("this google account is already associated with another user profile"))
		}
		return
	}

	// 3. EXECUTE SAFELY WITH OUR NEW MAPPER
	newOAuthLink := &store.UserOAuthAccount{
		UserId:             user.Id,
		Provider:           "google",
		ProviderUserId:     googleProfile.GoogleID,
		LinkedDuringSignup: false, // Post-signup linkage
	}

	err = app.store.OAuth.LinkOAuthToExistingUser(ctx, newOAuthLink)
	if err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed creating social account ledger link entry: %w", err))
		return
	}

	app.logger.Infow("successfully connected google account identity map link", "user_id", user.Id)

	if err := app.jsonResponse(w, http.StatusOK, "Google account linked to your profile successfully", nil); err != nil {
		app.internalServerError(w, r, err)
	}
}

// unlinkGoogleOAuthHandler godoc
//
//	@Summary		Unlink Google OAuth from Account
//	@Description	Evaluates structural constraints on the current active user's social mappings. Prevents unlinking if the Google connection was created during registration, or if removing it leaves the user without an active password/phone login fallback path.
//	@Tags			Users
//	@Produce		json
//	@Success		200	{object}	EnvelopeSuccessResponse	"Google account unlinked successfully"
//	@Failure		400	{object}	EnvelopeErrorResponse	"Business constraint violation (e.g. registered via google or no password fallback)"
//	@Failure		500	{object}	EnvelopeErrorResponse	"Database transaction breakdown"
//	@Security		BearerAuth
//	@Router			/v1/users/oauth/unlink [post]
func (app *application) unlinkGoogleOAuthHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := app.getUserFromContext(r)

	// 1. LOOKUP: Using internal user.Id row mapping key directly
	oauthAccount, err := app.store.OAuth.GetOAuthAccountByLocalUserID(ctx, "google", user.Id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			app.badRequestResponse(w, r, errors.New("no active google social connection map row detected on your profile"))
			return
		}
		app.internalServerError(w, r, fmt.Errorf("failed fetching user social configuration maps: %w", err))
		return
	}

	// 2. CONSTRAINT GUARD A: Block unlinking if created during sign-up
	if oauthAccount.LinkedDuringSignup {
		app.badRequestResponse(w, r, errors.New("accounts created using google sign-in cannot detach their primary social identifier connection"))
		return
	}

	// 3. CONSTRAINT GUARD B: Safety protection against locking themselves out completely
	if user.PasswordHash == "" && user.PhoneNumber == "" {
		app.badRequestResponse(w, r, errors.New("cannot unlink account. you must configure an alternate password or phone credential path first"))
		return
	}

	// 4. PERSISTENT MUTATION PURGE
	err = app.store.OAuth.DeleteOAuthLink(ctx, user.Id, "google")
	if err != nil {
		app.internalServerError(w, r, fmt.Errorf("failed purging social link data matrices: %w", err))
		return
	}

	app.logger.Infow("successfully severed google account connection block mapping", "user_id", user.Id)

	if err := app.jsonResponse(w, http.StatusOK, "Google account unlinked from your profile successfully", nil); err != nil {
		app.internalServerError(w, r, err)
	}
}