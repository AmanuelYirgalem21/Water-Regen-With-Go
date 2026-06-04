package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type EnvelopeSuccessResponse struct {
	Message string `json:"message"`
	Data    any    `json:"data"`
}

type EnvelopeErrorResponse struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, data any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(data)
}

func readJSON(w http.ResponseWriter, r *http.Request, data any) error {
	// 1. Enforce strict JSON Content-Type validation
	ct := r.Header.Get("Content-Type")
	if ct != "" {
		mediaType := strings.Split(ct, ";")[0]
		if strings.TrimSpace(strings.ToLower(mediaType)) != "application/json" {
			return fmt.Errorf("Content-Type header is not application/json")
		}
	} else {
		return fmt.Errorf("Content-Type header is missing")
	}

	// 2. Limit the size of the request body to prevent abuse (e.g., DoS attacks)

	maxBytes := 1_048_576 // Exactly 1MB
	r.Body = http.MaxBytesReader(w, r.Body, int64(maxBytes))

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields() // Excellent - keep this!

	if err := decoder.Decode(data); err != nil {
		return err
	}

	// 2. Prevent trailing garbage injection strings (Ensure only 1 JSON structure exists)
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("body must only contain a single JSON value")
	}

	return nil
}

func writeJSONError(w http.ResponseWriter, status int, message string) error {
	return writeJSON(w, status, &EnvelopeErrorResponse{Error: message})
}

func (app *application) jsonResponse(w http.ResponseWriter, status int, message string, data any) error {
	return writeJSON(w, status, &EnvelopeSuccessResponse{Message: message, Data: data})
}


