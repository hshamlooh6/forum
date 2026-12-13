package handlers

import (
	"database/sql"
	"log"
	"net/http"

	"forum/internal/middleware"
)

// ErrorPageData is passed into error.html. It includes LoggedIn
// because layout.html reads that field on every page.
type ErrorPageData struct {
	LoggedIn   bool
	StatusCode int
	Message    string
}

// RenderError sets the HTTP status code, logs it, and renders error.html.
// It takes db so the nav bar can show the right buttons for logged-in users.
func RenderError(db *sql.DB, w http.ResponseWriter, r *http.Request, statusCode int, message string) {
	log.Printf("[%d] %s %s - %s", statusCode, r.Method, r.URL.Path, message)

	_, loggedIn := middleware.GetLoggedInUser(db, r)

	w.WriteHeader(statusCode)

	RenderTemplate(w, "error.html", ErrorPageData{
		LoggedIn:   loggedIn,
		StatusCode: statusCode,
		Message:    message,
	})
}
