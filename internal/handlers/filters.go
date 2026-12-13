package handlers

import (
	"net/http"
	"strconv"

	"forum/internal/database"
)

func buildPostFilter(r *http.Request, userID int, loggedIn bool) database.PostFilter {
	var filter database.PostFilter

	if categoryID := r.URL.Query().Get("category"); categoryID != "" {
		if id, err := strconv.Atoi(categoryID); err == nil {
			filter.CategoryID = id
		}
	}

	if !loggedIn {
		return filter
	}

	switch r.URL.Query().Get("filter") {
	case "mine":
		filter.CreatedBy = userID
	case "liked":
		filter.LikedBy = userID
	}

	return filter
}