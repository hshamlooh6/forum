package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"

	"forum/internal/config"
	"forum/internal/database"
	"forum/internal/handlers"
	"forum/internal/router"
)

func main() {
	if err := os.MkdirAll(filepath.Dir(config.DBPath), 0755); err != nil {
		log.Fatal(err)
	}

	db, err := database.OpenDatabase(config.DBPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := database.RunMigrations(db); err != nil {
		log.Fatal(err)
	}
	if err := database.RunForumMigrations(db); err != nil {
		log.Fatal(err)
	}

	if err := handlers.LoadTemplates(); err != nil {
		log.Fatal(err)
	}

	mux := router.NewRouter(db)

	log.Println("Server started at http://localhost" + config.ServerPort)
	err = http.ListenAndServe(config.ServerPort, mux)
	if err != nil {
		log.Fatal(err)
	}
}
