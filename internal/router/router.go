package router

import (
	"database/sql"
	"net/http"

	"forum/internal/handlers"
	"forum/internal/middleware"
)


func NewRouter(db *sql.DB) *http.ServeMux {
	mux := http.NewServeMux()

	
	mux.HandleFunc("/", handlers.HomeHandler(db))
	mux.HandleFunc("/register", handlers.RegisterHandler(db))
	mux.HandleFunc("/login", handlers.LoginHandler(db))
	mux.HandleFunc("/post", handlers.ViewPostHandler(db))
	mux.HandleFunc("/search", handlers.SearchHandler(db))

	
	mux.HandleFunc("/logout", middleware.RequireAuth(db, handlers.LogoutHandler(db)))
	mux.HandleFunc("/post/create", middleware.RequireAuth(db, handlers.CreatePostHandler(db)))
	mux.HandleFunc("/comment/create", middleware.RequireAuth(db, handlers.CreateCommentHandler(db)))
	mux.HandleFunc("/post/react", middleware.RequireAuth(db, handlers.ReactToPostHandler(db)))
	mux.HandleFunc("/comment/react", middleware.RequireAuth(db, handlers.ReactToCommentHandler(db)))

	
	fileServer := http.FileServer(http.Dir("web/static"))
	mux.Handle("/static/", http.StripPrefix("/static/", fileServer))

	return mux
}



