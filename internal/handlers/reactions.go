package handlers

import (
	"database/sql"
	"net/http"
	"strconv"

	"forum/internal/database"
	"forum/internal/middleware"
)

func ReactToPostHandler(db *sql.DB) http.HandlerFunc {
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

		value, err := strconv.Atoi(r.FormValue("value"))
		if err != nil || (value != 1 && value != -1) {
			RenderError(db, w, r, http.StatusBadRequest, "Invalid reaction value")
			return
		}

		postExists, err := database.PostExists(db, postID)
		if err != nil {
			RenderError(db, w, r, http.StatusInternalServerError, "Could not save reaction")
			return
		}
		if !postExists {
			RenderError(db, w, r, http.StatusNotFound, "Post not found")
			return
		}

		userID := r.Context().Value(middleware.UserIDKey).(int)

		if err := database.SetPostReaction(db, userID, postID, value); err != nil {
			RenderError(db, w, r, http.StatusInternalServerError, "Could not save reaction")
			return
		}

		redirectTo := "/post?id=" + strconv.Itoa(postID)
		if r.FormValue("redirect") == "home" {
			redirectTo = "/#post-" + strconv.Itoa(postID)
		}
		http.Redirect(w, r, redirectTo, http.StatusSeeOther)
	}
}

func ReactToCommentHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			RenderError(db, w, r, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		commentID, err := strconv.Atoi(r.FormValue("comment_id"))
		if err != nil {
			RenderError(db, w, r, http.StatusBadRequest, "Invalid comment id")
			return
		}

		postID, err := strconv.Atoi(r.FormValue("post_id"))
		if err != nil {
			RenderError(db, w, r, http.StatusBadRequest, "Invalid post id")
			return
		}

		value, err := strconv.Atoi(r.FormValue("value"))
		if err != nil || (value != 1 && value != -1) {
			RenderError(db, w, r, http.StatusBadRequest, "Invalid reaction value")
			return
		}

		commentExists, err := database.CommentExists(db, commentID)
		if err != nil {
			RenderError(db, w, r, http.StatusInternalServerError, "Could not save reaction")
			return
		}
		if !commentExists {
			RenderError(db, w, r, http.StatusNotFound, "Comment not found")
			return
		}

		userID := r.Context().Value(middleware.UserIDKey).(int)

		if err := database.SetCommentReaction(db, userID, commentID, value); err != nil {
			RenderError(db, w, r, http.StatusInternalServerError, "Could not save reaction")
			return
		}

		http.Redirect(w, r, "/post?id="+strconv.Itoa(postID)+"#comment-"+strconv.Itoa(commentID), http.StatusSeeOther)
	}
}
