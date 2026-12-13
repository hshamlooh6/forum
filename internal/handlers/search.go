package handlers

import (
	"database/sql"
	"net/http"
	"strings"
	"unicode/utf8"

	"forum/internal/config"
	"forum/internal/database"
	"forum/internal/middleware"
)

func SearchHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			RenderError(db, w, r, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		query := strings.TrimSpace(r.URL.Query().Get("q"))
		if query == "" {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if utf8.RuneCountInString(query) > config.SearchMaxLen {
			RenderError(db, w, r, http.StatusBadRequest, "Search is too long")
			return
		}

		userID, loggedIn := middleware.GetLoggedInUser(db, r)

		posts, err := database.GetPosts(db, database.PostFilter{Search: query})
		if err != nil {
			RenderError(db, w, r, http.StatusInternalServerError, "Could not search posts")
			return
		}
		if loggedIn {
			loadUserReactions(db, userID, posts)
		}

		categories, err := database.GetAllCategories(db)
		if err != nil {
			RenderError(db, w, r, http.StatusInternalServerError, "Could not load categories")
			return
		}

		RenderTemplate(w, "index.html", HomePageData{
			LoggedIn:   loggedIn,
			Posts:      posts,
			Categories: categories,
			Query:      query,
		})
	}
}
