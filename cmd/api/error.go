package main

import (
	"net/http"
)

func (app *application) internalServerError(w http.ResponseWriter, r *http.Request, err error) {
	//  Fixed: Uniform structural key-value fields for clear logging metrics
	app.logger.Errorw("internal server execution fault",
		"method", r.Method,
		"path", r.URL.Path,
		"error", err.Error(),
	)
	writeJSONError(w, http.StatusInternalServerError, "the server encountered a problem")
}

func (app *application) forbiddenResponse(w http.ResponseWriter, r *http.Request, err error) {
	app.logger.Warnw("unauthorized access attempt blocked", "method", r.Method, "path", r.URL.Path, "error", err.Error())
	writeJSONError(w, http.StatusForbidden, "forbidden")
}

func (app *application) badRequestResponse(w http.ResponseWriter, r *http.Request, err error) {
	app.logger.Warnw("bad request parameters received",
		"method", r.Method,
		"path", r.URL.Path,
		"error", err.Error(),
	)
	// Clean structural text wrapper prevents internal configuration leaking out
	writeJSONError(w, http.StatusBadRequest, "the request payload is invalid or malformed")
}

func (app *application) conflictResponse(w http.ResponseWriter, r *http.Request, err error) {
	app.logger.Errorw("data resource execution state conflict",
		"method", r.Method,
		"path", r.URL.Path,
		"error", err.Error(),
	)
	writeJSONError(w, http.StatusConflict, "the request conflicts with the current state of the resource")
}

func (app *application) notFoundResponse(w http.ResponseWriter, r *http.Request, err error) {
	app.logger.Warnw("requested dynamic context asset not located",
		"method", r.Method,
		"path", r.URL.Path,
		"error", err.Error(),
	)
	writeJSONError(w, http.StatusNotFound, "resource not found")
}

func (app *application) unauthorizedErrorResponse(w http.ResponseWriter, r *http.Request, logErr error, clientMessage string) {
	//  Keep the full wrapped debug message safe in your private server terminal
	app.logger.Warnw("session credential authorization failed",
		"method", r.Method,
		"path", r.URL.Path,
		"error", logErr.Error(),
	)

	//  Send a clean, descriptive message straight to the mobile client
	writeJSONError(w, http.StatusUnauthorized, clientMessage)
}

// func (app *application) unauthorizedBasicErrorResponse(w http.ResponseWriter, r *http.Request, err error) {
// 	app.logger.Warnw("basic authentication challenge issued",
// 		"method", r.Method,
// 		"path", r.URL.Path,
// 		"error", err.Error(),
// 	)
// 	w.Header().Set("WWW-Authenticate", `Basic realm="restricted", charset="UTF-8"`)
// 	writeJSONError(w, http.StatusUnauthorized, "unauthorized")
// }

func (app *application) rateLimitExceededResponse(w http.ResponseWriter, r *http.Request, retryAfter string) {
	app.logger.Warnw("rate limits exceeded on route gate", "method", r.Method, "path", r.URL.Path)
	w.Header().Set("Retry-After", retryAfter)
	writeJSONError(w, http.StatusTooManyRequests, "rate limit exceeded, retry after: "+retryAfter)
}
