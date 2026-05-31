package main

import (
	"regexp"
	"unicode"

	"github.com/go-playground/validator/v10"
)

var Validate *validator.Validate

// Compile patterns once at startup for maximum performance
var (
	ethiopianPhoneRegex       = regexp.MustCompile(`^\+251[79]\d{8}$`)
	usernameCharsetRegex      = regexp.MustCompile(`^[a-z0-9_-]+$`)
	usernameAlphanumericRegex = regexp.MustCompile(`[a-z0-9]`)
)

func init() {
	// Initialize the validator instance
	Validate = validator.New(validator.WithRequiredStructEnabled())

	// Register all custom validation rules here
	Validate.RegisterValidation("ethiopianPhone", validateEthiopianPhone)
	Validate.RegisterValidation("customUsername", validateCustomUsername)
	Validate.RegisterValidation("customPassword", validateCustomPassword)
}

// Dedicated function wrapper keeps the init block clean
func validateEthiopianPhone(fl validator.FieldLevel) bool {
	phone := fl.Field().String()
	return ethiopianPhoneRegex.MatchString(phone)
}

// validateCustomUsername checks that the username is 5-20 characters,
// uses only lowercase letters, numbers, hyphens, or underscores,
// and contains at least one letter or number.
func validateCustomUsername(fl validator.FieldLevel) bool {
	username := fl.Field().String()

	// Length boundaries are safely caught by standard structural tags (min=5,max=20),
	// but we double check character sets here to enforce business rules explicitly.
	if !usernameCharsetRegex.MatchString(username) {
		return false
	}

	// Must contain at least one real letter or number (e.g., prevents "______")
	return usernameAlphanumericRegex.MatchString(username)
}

// validateCustomPassword checks that the password utilizes characters from 
// at least two distinct character type pools: letters, digits, or specialized symbols.
func validateCustomPassword(fl validator.FieldLevel) bool {
	password := fl.Field().String()

	var hasLetter, hasNumber, hasSymbol bool

	for _, r := range password {
		switch {
		case unicode.IsLetter(r): // Evaluates both uppercase and lowercase characters
			hasLetter = true
		case unicode.IsDigit(r):
			hasNumber = true
		// Explicitly allowed special character boundary set criteria
		case r == '!' || r == '@' || r == '#' || r == '$' || r == '%' || r == '^' || r == '&' || r == '*':
			hasSymbol = true
		}
	}

	// Calculate satisfied criteria conditions tally
	typeCount := 0
	if hasLetter {
		typeCount++
	}
	if hasNumber {
		typeCount++
	}
	if hasSymbol {
		typeCount++
	}

	return typeCount >= 2
}