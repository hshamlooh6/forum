package middleware

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"forum/internal/database"
	"forum/internal/utils"
)

type contextKey string

const UserIDKey contextKey = "userID"


func RequireAuth(db *sql.DB, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, err := utils.GetSessionCookie(r)
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		userID, expiresAt, err := database.GetSessionByToken(db, token)
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		if time.Now().After(expiresAt) {
			database.DeleteSessionByToken(db, token)
			utils.ClearSessionCookie(w)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		ctx := context.WithValue(r.Context(), UserIDKey, userID)
		next(w, r.WithContext(ctx))
	}
}


func GetLoggedInUser(db *sql.DB, r *http.Request) (int, bool) {
	token, err := utils.GetSessionCookie(r)
	if err != nil {
		return 0, false
	}

	userID, expiresAt, err := database.GetSessionByToken(db, token)
	if err != nil {
		return 0, false
	}

	if time.Now().After(expiresAt) {
		return 0, false
	}

	return userID, true
}
