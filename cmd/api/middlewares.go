package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"github.com/waterregen/backend/internal/store"

)

// 1. DEFINE A TYPE-SAFE CONTEXT KEY
// Using a private custom type prevents context collisions across different packages or third-party libraries.
type contextKey string

const userCtxKey contextKey = "authenticated_user"

// AuthTokenMiddleware orchestrates the stateless cryptographic lifeline checking perimeter
func (app *application) AuthTokenMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 2. EXTRACT AUTHORIZATION HEADER PACKET
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			logErr := errors.New("security boundary perimeter breach: inbound request missing HTTP authorization header matrix")
			app.unauthorizedErrorResponse(w, r, logErr, "Authorization header is missing")
			return
		}

		// 3. PARSE AND VERIFY THE BEARER SCHEME TOKEN FORMAT
		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			logErr := fmt.Errorf("malformed authentication transport: string splitting yielded length %d matching schema mismatch bounds", len(parts))
			app.unauthorizedErrorResponse(w, r, logErr, "Authorization header is malformed")
			return
		}

		rawTokenStr := parts[1]

		// 4. LEVERAGE OPTION B: EXTRACT VERIFIED TYPE-SAFE CLAIMS DIRECTLY
		// No messy, bug-prone manual map castings or strconv float float64-to-int parsing strings!
		claims, err := app.authenticator.ValidateToken(rawTokenStr)
		if err != nil {
			logErr := fmt.Errorf("cryptographic token lifetime validation evaluation signature exception: %w", err)
			app.unauthorizedErrorResponse(w, r, logErr, "Your session token is invalid or has expired")
			return
		}

		// 5. EXTRACT SUBJECT IDENTIFIER FROM REGISTERED CLAIMS
		// claims.Subject holds your string-formatted user ID (e.g., "101")
		var userID int64
		_, err = fmt.Sscanf(claims.Subject, "%d", &userID)
		if err != nil {
			logErr := fmt.Errorf("failed extraction parsing scalar base-10 integer representation out of claims subject frame: %w", err)
			app.unauthorizedErrorResponse(w, r, logErr, "Your session token payload layout is corrupted")
			return
		}

		// 6. RESOLVE USER ENTITY RECORD FROM STORAGE
		// Uses your explicit `GetById` store routine to guarantee the account is registered
		user, err := app.store.Users.GetById(r.Context(), userID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				logErr := fmt.Errorf("security mismatch error: active verification token specifies a user ID %d which does not exist in database record directories", userID)
				app.unauthorizedErrorResponse(w, r, logErr, "User account not found")
				return
			}
			logErr := fmt.Errorf("failed looking up database account record context profile inside authentication middleware boundary: %w", err)
			app.internalServerError(w, r, logErr)
			return
		}

		// 7. ACCOUNT LIFECYCLE GUARD
		// Ensures that if an account is manually revoked, banned, or marked 'pending' while their JWT is still technically unexpired, they are blocked immediately.
		if user.Status != "complete" {
			logErr := fmt.Errorf("access rejected: user ID %d authenticated successfully but status remains in restricted '%s' phase", user.Id, user.Status)
			app.unauthorizedErrorResponse(w, r, logErr, "Your user profile is not active or incomplete")
			return
		}

		// 8. PERSIST ACCESSIBLE STATE VIA CONTEXT HOOKS DOWN-STREAM
		ctx := context.WithValue(r.Context(), userCtxKey, user)
		
		// Hand the request to the next designated routing handler block securely
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}