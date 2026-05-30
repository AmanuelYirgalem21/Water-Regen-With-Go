package main

import (
	"regexp"

	"github.com/go-playground/validator/v10"
)

var Validate *validator.Validate

// Compile patterns once at startup for maximum performance
var ethiopianPhoneRegex = regexp.MustCompile(`^\+251[79]\d{8}$`)

func init() {
	// Initialize the validator instance
	Validate = validator.New(validator.WithRequiredStructEnabled())

	// Register all custom validation rules here
	Validate.RegisterValidation("ethiopianPhone", validateEthiopianPhone)
}

// Dedicated function wrapper keeps the init block clean
func validateEthiopianPhone(fl validator.FieldLevel) bool {
	phone := fl.Field().String()
	return ethiopianPhoneRegex.MatchString(phone)
}
