package handlers

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"forum/internal/config"
	"forum/internal/database"
	"forum/internal/middleware"
)

func CreateCommentHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			RenderError(db, w, r, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		postID, err := strconv.Atoi(r.FormValue("post_id"))
		if err != nil {
			RenderError(db, w, r, http.StatusBadRequest, "Invalid post id")
			return
		}

		content := strings.TrimSpace(r.FormValue("content"))
		if content == "" {
			RenderError(db, w, r, http.StatusBadRequest, "Comment cannot be empty")
			return
		}
		if utf8.RuneCountInString(content) > config.CommentMaxLen {
			RenderError(db, w, r, http.StatusBadRequest, fmt.Sprintf("Comment must be at most %d characters", config.CommentMaxLen))
			return
		}

		postExists, err := database.PostExists(db, postID)
		if err != nil {
			RenderError(db, w, r, http.StatusInternalServerError, "Could not add comment")
			return
		}
		if !postExists {
			RenderError(db, w, r, http.StatusNotFound, "Post not found")
			return
		}

		userID := r.Context().Value(middleware.UserIDKey).(int)

		if err := database.CreateComment(db, postID, userID, content); err != nil {
			RenderError(db, w, r, http.StatusInternalServerError, "Could not add comment")
			return
		}

		http.Redirect(w, r, "/post?id="+strconv.Itoa(postID), http.StatusSeeOther)
	}
}