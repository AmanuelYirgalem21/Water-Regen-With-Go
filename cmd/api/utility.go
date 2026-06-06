package main

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"math/big"
	"net/http"

	"github.com/waterregen/backend/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// generateVerificationCode generates a cryptographically secure random number string of length n
func generateVerificationCode(n int) (string, error) {
	// Fallback/Safety check: if length is invalid, default to a standard 6-digit code
	if n <= 0 {
		n = 6
	}

	// Define the allowed characters (0-9)
	digits := "0123456789"
	result := make([]byte, n)

	for i := 0; i < n; i++ {
		// Generate a random index between 0 and 9 safely
		num, err := rand.Int(rand.Reader, big.NewInt(int64(len(digits))))
		if err != nil {
			return "", err
		}
		result[i] = digits[num.Int64()]
	}

	return string(result), nil
}

func HashToken(plaintextToken string) string {
	// 1. Convert the string token to bytes and compute the SHA-256 checksum
	hashBytes := sha256.Sum256([]byte(plaintextToken))

	// 2. Format the byte array into a readable hexadecimal string (64 characters long)
	return fmt.Sprintf("%x", hashBytes)
}

// generateRandomTokenString creates a cryptographically secure 32-character
// alphanumeric string used as an opaque base for various token operations.
func generateRandomTokenString() (string, error) {
	// 32 characters provides 192 bits of entropy, exceeding production security standards
	const length = 32
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

	result := make([]byte, length)
	charsetLen := big.NewInt(int64(len(charset)))

	for i := 0; i < length; i++ {
		// Securely fetch a random index pointing into the alphanumeric pool character layout
		idx, err := rand.Int(rand.Reader, charsetLen)
		if err != nil {
			return "", err
		}
		result[i] = charset[idx.Int64()]
	}

	return string(result), nil
}

// HashPassword generates a secure bcrypt hash string from a plaintext password
// using the default cryptographic workload cost factor.
func HashPassword(plaintextPassword string) (string, error) {
	hashBytes, err := bcrypt.GenerateFromPassword([]byte(plaintextPassword), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashBytes), nil
}

// MatchesPassword compares a plaintext password string against a stored bcrypt hash
// string to see if they match. Returns true if they match, false otherwise.
func MatchesPassword(plaintextPassword, hashedEntry string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hashedEntry), []byte(plaintextPassword))
	return err == nil
}

func (app *application) getUserFromContext(r *http.Request) *store.User {
	user, ok := r.Context().Value(userCtxKey).(*store.User)
	if !ok {
		return nil
	}
	return user
}
