package handlers

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"forum/internal/config"
	"forum/internal/database"
	"forum/internal/middleware"
	"forum/internal/models"
)

type HomePageData struct {
	LoggedIn   bool
	Posts      []models.Post
	Categories []models.Category
	Query      string
}

type CreatePostPageData struct {
	LoggedIn   bool
	Categories []models.Category
	Error      string
	Title      string
	Content    string
	Selected   map[int]bool
}

type PostPageData struct {
	LoggedIn bool
	Post     models.Post
	Comments []models.Comment
}

func loadUserReactions(db *sql.DB, userID int, posts []models.Post) {
	for i := range posts {
		posts[i].UserReaction = database.GetUserPostReaction(db, userID, posts[i].ID)
	}
}

// validatePost returns an error message, or "" when the input is fine.
func validatePost(title, content string) string {
	if title == "" || content == "" {
		return "Title and content are required"
	}
	if utf8.RuneCountInString(title) > config.TitleMaxLen {
		return fmt.Sprintf("Title must be at most %d characters", config.TitleMaxLen)
	}
	if utf8.RuneCountInString(content) > config.PostMaxLen {
		return fmt.Sprintf("Content must be at most %d characters", config.PostMaxLen)
	}
	return ""
}

// showCreatePostError shows the form again with the message and what the user typed.
func showCreatePostError(db *sql.DB, w http.ResponseWriter, r *http.Request, message, title, content string, selected map[int]bool) {
	categories, err := database.GetAllCategories(db)
	if err != nil {
		RenderError(db, w, r, http.StatusInternalServerError, "Could not load categories")
		return
	}

	log.Printf("[%d] %s %s - %s", http.StatusBadRequest, r.Method, r.URL.Path, message)
	w.WriteHeader(http.StatusBadRequest)
	RenderTemplate(w, "create-post.html", CreatePostPageData{
		LoggedIn:   true,
		Categories: categories,
		Error:      message,
		Title:      title,
		Content:    content,
		Selected:   selected,
	})
}

func HomeHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			RenderError(db, w, r, http.StatusNotFound, "Page not found")
			return
		}

		userID, loggedIn := middleware.GetLoggedInUser(db, r)
		filter := buildPostFilter(r, userID, loggedIn)

		posts, err := database.GetPosts(db, filter)
		if err != nil {
			RenderError(db, w, r, http.StatusInternalServerError, "Could not load posts")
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
		})
	}
}

func CreatePostHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			categories, err := database.GetAllCategories(db)
			if err != nil {
				RenderError(db, w, r, http.StatusInternalServerError, "Could not load categories")
				return
			}
			RenderTemplate(w, "create-post.html", CreatePostPageData{
				LoggedIn:   true,
				Categories: categories,
			})
			return
		}

		if r.Method != http.MethodPost {
			RenderError(db, w, r, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		if err := r.ParseForm(); err != nil {
			RenderError(db, w, r, http.StatusBadRequest, "Invalid form data")
			return
		}

		title := strings.TrimSpace(r.FormValue("title"))
		content := strings.TrimSpace(r.FormValue("content"))

		var categoryIDs []int
		selected := make(map[int]bool)
		invalidCategory := false
		for _, raw := range r.Form["categories"] {
			id, err := strconv.Atoi(raw)
			if err != nil {
				invalidCategory = true
				continue
			}
			if !selected[id] {
				selected[id] = true
				categoryIDs = append(categoryIDs, id)
			}
		}

		if message := validatePost(title, content); message != "" {
			showCreatePostError(db, w, r, message, title, content, selected)
			return
		}

		if invalidCategory {
			showCreatePostError(db, w, r, "Invalid category", title, content, selected)
			return
		}

		if len(categoryIDs) == 0 {
			showCreatePostError(db, w, r, "Select at least one category", title, content, selected)
			return
		}

		for _, id := range categoryIDs {
			categoryExists, err := database.CategoryExists(db, id)
			if err != nil {
				RenderError(db, w, r, http.StatusInternalServerError, "Could not create post")
				return
			}
			if !categoryExists {
				showCreatePostError(db, w, r, "Invalid category", title, content, selected)
				return
			}
		}

		userID := r.Context().Value(middleware.UserIDKey).(int)

		if err := database.CreatePost(db, userID, title, content, categoryIDs); err != nil {
			RenderError(db, w, r, http.StatusInternalServerError, "Could not create post")
			return
		}

		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}

func ViewPostHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		postID, err := strconv.Atoi(r.URL.Query().Get("id"))
		if err != nil {
			RenderError(db, w, r, http.StatusBadRequest, "Invalid post id")
			return
		}

		post, err := database.GetPostByID(db, postID)
		if err == sql.ErrNoRows {
			RenderError(db, w, r, http.StatusNotFound, "Post not found")
			return
		}
		if err != nil {
			RenderError(db, w, r, http.StatusInternalServerError, "Could not load post")
			return
		}

		comments, err := database.GetCommentsByPostID(db, postID)
		if err != nil {
			RenderError(db, w, r, http.StatusInternalServerError, "Could not load comments")
			return
		}

		userID, loggedIn := middleware.GetLoggedInUser(db, r)
		if loggedIn {
			post.UserReaction = database.GetUserPostReaction(db, userID, post.ID)
			for i := range comments {
				comments[i].UserReaction = database.GetUserCommentReaction(db, userID, comments[i].ID)
			}
		}

		RenderTemplate(w, "post.html", PostPageData{
			LoggedIn: loggedIn,
			Post:     post,
			Comments: comments,
		})
	}
}
