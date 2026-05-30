package env

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// GetString returns the env value, falling back if it's missing or completely empty.
func GetString(key, fallback string) string {
	val, ok := os.LookupEnv(key)
	// If it doesn't exist, OR it exists but is completely blank, use fallback
	if !ok || strings.TrimSpace(val) == "" {
		return fallback
	}
	return val
}

// GetInt returns the env value as an int, falling back if missing, empty, or invalid.
func GetInt(key string, fallback int) int {
	val, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(val) == "" {
		return fallback
	}

	valAsInt, err := strconv.Atoi(val)
	if err != nil {
		return fallback
	}
	return valAsInt
}

// GetDuration returns the env value as a time.Duration, falling back if missing, empty, or invalid.
func GetDuration(key string, fallback time.Duration) time.Duration {
	val, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(val) == "" {
		return fallback
	}

	valAsDuration, err := time.ParseDuration(val)
	if err != nil {
		return fallback
	}
	return valAsDuration
}
