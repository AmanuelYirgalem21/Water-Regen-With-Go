package main

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"math/big"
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
