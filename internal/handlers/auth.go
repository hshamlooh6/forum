package handlers

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"forum/internal/config"
	"forum/internal/database"
	"forum/internal/middleware"
	"forum/internal/utils"
)


func RegisterHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, loggedIn := middleware.GetLoggedInUser(db, r)

		if r.Method == http.MethodGet {
			RenderTemplate(w, "register.html", PageData{LoggedIn: loggedIn})
			return
		}

		if r.Method != http.MethodPost {
			RenderError(db, w, r, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
		username := strings.TrimSpace(r.FormValue("username"))
		password := r.FormValue("password")

		showError := func(message string) {
			log.Printf("[%d] %s %s - %s", http.StatusBadRequest, r.Method, r.URL.Path, message)
			w.WriteHeader(http.StatusBadRequest)
			RenderTemplate(w, "register.html", PageData{
				LoggedIn: loggedIn,
				Error:    message,
				Email:    email,
				Username: username,
			})
		}

		if message := validateRegistration(email, username, password); message != "" {
			showError(message)
			return
		}

		exists, err := database.EmailExists(db, email)
		if err != nil {
			log.Println("EMAIL EXISTS ERROR:", err)
			RenderError(db, w, r, http.StatusInternalServerError, "Something went wrong")
			return
		}
		if exists {
			showError("Email already registered")
			return
		}

		exists, err = database.UsernameExists(db, username)
		if err != nil {
			log.Println("USERNAME EXISTS ERROR:", err)
			RenderError(db, w, r, http.StatusInternalServerError, "Something went wrong")
			return
		}
		if exists {
			showError("Username already taken")
			return
		}

		hashed, err := utils.HashPassword(password)
		if err != nil {
			log.Println("HASH ERROR:", err)
			RenderError(db, w, r, http.StatusInternalServerError, "Something went wrong")
			return
		}

		if err := database.CreateUser(db, email, username, hashed); err != nil {
			if err == database.ErrUserExists {
				showError("Email or username already taken")
				return
			}
			log.Println("CREATE USER ERROR:", err)
			RenderError(db, w, r, http.StatusInternalServerError, "Something went wrong")
			return
		}

		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
}

// validateRegistration returns an error message, or "" when the input is fine.
func validateRegistration(email, username, password string) string {
	if email == "" || username == "" || password == "" {
		return "All fields are required"
	}

	if address, err := mail.ParseAddress(email); err != nil || address.Address != email {
		return "Invalid email address"
	}

	usernameLen := utf8.RuneCountInString(username)
	if usernameLen < config.UsernameMinLen || usernameLen > config.UsernameMaxLen {
		return fmt.Sprintf("Username must be between %d and %d characters", config.UsernameMinLen, config.UsernameMaxLen)
	}

	if utf8.RuneCountInString(password) < config.PasswordMinLen {
		return fmt.Sprintf("Password must be at least %d characters", config.PasswordMinLen)
	}
	if len(password) > config.PasswordMaxBytes {
		return fmt.Sprintf("Password must be at most %d bytes", config.PasswordMaxBytes)
	}

	return ""
}

func LoginHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, loggedIn := middleware.GetLoggedInUser(db, r)
			RenderTemplate(w, "login.html", PageData{LoggedIn: loggedIn})
			return
		}

		if r.Method != http.MethodPost {
			RenderError(db, w, r, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		_, loggedIn := middleware.GetLoggedInUser(db, r)

		email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
		password := r.FormValue("password")

		showError := func(statusCode int, message string) {
			log.Printf("[%d] %s %s - %s", statusCode, r.Method, r.URL.Path, message)
			w.WriteHeader(statusCode)
			RenderTemplate(w, "login.html", PageData{
				LoggedIn: loggedIn,
				Error:    message,
				Email:    email,
			})
		}

		if email == "" || password == "" {
			showError(http.StatusBadRequest, "Email and password are required")
			return
		}

		id, _, hashedPassword, err := database.GetUserByEmail(db, email)
		if err == sql.ErrNoRows {
			showError(http.StatusUnauthorized, "Invalid email or password")
			return
		}
		if err != nil {
			log.Println("GET USER ERROR:", err)
			RenderError(db, w, r, http.StatusInternalServerError, "Something went wrong")
			return
		}

		if !utils.CheckPasswordHash(password, hashedPassword) {
			showError(http.StatusUnauthorized, "Invalid email or password")
			return
		}

		
		if err := database.DeleteSessionsByUserID(db, id); err != nil {
			log.Println("DELETE SESSIONS ERROR:", err)
			RenderError(db, w, r, http.StatusInternalServerError, "Something went wrong")
			return
		}

		token, err := utils.GenerateToken()
		if err != nil {
			log.Println("TOKEN ERROR:", err)
			RenderError(db, w, r, http.StatusInternalServerError, "Something went wrong")
			return
		}
		expiresAt := time.Now().Add(config.SessionDuration)

		if err := database.CreateSession(db, id, token, expiresAt); err != nil {
			log.Println("CREATE SESSION ERROR:", err)
			RenderError(db, w, r, http.StatusInternalServerError, "Something went wrong")
			return
		}

		utils.SetSessionCookie(w, token, expiresAt)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}


func LogoutHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			RenderError(db, w, r, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		token, err := utils.GetSessionCookie(r)
		if err == nil {
			database.DeleteSessionByToken(db, token)
		}
		utils.ClearSessionCookie(w)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}
