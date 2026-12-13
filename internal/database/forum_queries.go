package database

import (
	"database/sql"
	"strings"

	"forum/internal/models"
)

type PostFilter struct {
	CategoryID int
	CreatedBy  int
	LikedBy    int
	Search     string
}

// likePattern escapes %, _ and \ so a search for "100%" matches the text
// literally instead of acting as a wildcard.
func likePattern(text string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text)
	return "%" + escaped + "%"
}

func exists(db *sql.DB, query string, args ...interface{}) (bool, error) {
	var found int
	err := db.QueryRow(query, args...).Scan(&found)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func PostExists(db *sql.DB, id int) (bool, error) {
	return exists(db, `SELECT 1 FROM posts WHERE id = ?`, id)
}

func CommentExists(db *sql.DB, id int) (bool, error) {
	return exists(db, `SELECT 1 FROM comments WHERE id = ?`, id)
}

func CategoryExists(db *sql.DB, id int) (bool, error) {
	return exists(db, `SELECT 1 FROM categories WHERE id = ?`, id)
}

func GetAllCategories(db *sql.DB) ([]models.Category, error) {
	rows, err := db.Query(`SELECT id, name FROM categories ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var categories []models.Category
	for rows.Next() {
		var c models.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		categories = append(categories, c)
	}
	return categories, nil
}

func GetCategoriesForPost(db *sql.DB, postID int) ([]models.Category, error) {
	rows, err := db.Query(`SELECT c.id, c.name FROM categories c
		JOIN post_categories pc ON pc.category_id = c.id
		WHERE pc.post_id = ?`, postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var categories []models.Category
	for rows.Next() {
		var c models.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		categories = append(categories, c)
	}
	return categories, nil
}

func CreatePost(db *sql.DB, userID int, title, content string, categoryIDs []int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}

	result, err := tx.Exec(`INSERT INTO posts (user_id, title, content) VALUES (?, ?, ?)`, userID, title, content)
	if err != nil {
		tx.Rollback()
		return err
	}

	postID, err := result.LastInsertId()
	if err != nil {
		tx.Rollback()
		return err
	}

	for _, categoryID := range categoryIDs {
		if _, err := tx.Exec(`INSERT INTO post_categories (post_id, category_id) VALUES (?, ?)`, postID, categoryID); err != nil {
			tx.Rollback()
			return err
		}
	}

	return tx.Commit()
}

func GetPosts(db *sql.DB, filter PostFilter) ([]models.Post, error) {
	query := `SELECT DISTINCT p.id, p.user_id, u.username, p.title, p.content, p.created_at
		FROM posts p JOIN users u ON u.id = p.user_id`

	var conditions []string
	var args []interface{}

	if filter.CategoryID != 0 {
		query += ` JOIN post_categories pc ON pc.post_id = p.id`
		conditions = append(conditions, "pc.category_id = ?")
		args = append(args, filter.CategoryID)
	}

	if filter.LikedBy != 0 {
		query += ` JOIN post_reactions pr ON pr.post_id = p.id`
		conditions = append(conditions, "pr.user_id = ? AND pr.value = 1")
		args = append(args, filter.LikedBy)
	}

	if filter.CreatedBy != 0 {
		conditions = append(conditions, "p.user_id = ?")
		args = append(args, filter.CreatedBy)
	}

	if filter.Search != "" {
		pattern := likePattern(filter.Search)
		conditions = append(conditions, `(p.title LIKE ? ESCAPE '\' OR p.content LIKE ? ESCAPE '\')`)
		args = append(args, pattern, pattern)
	}

	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY p.created_at DESC"

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var posts []models.Post
	for rows.Next() {
		var p models.Post
		if err := rows.Scan(&p.ID, &p.UserID, &p.Username, &p.Title, &p.Content, &p.CreatedAt); err != nil {
			return nil, err
		}
		posts = append(posts, p)
	}

	for i := range posts {
		categories, err := GetCategoriesForPost(db, posts[i].ID)
		if err != nil {
			return nil, err
		}
		posts[i].Categories = categories

		likes, dislikes, err := GetPostReactionCounts(db, posts[i].ID)
		if err != nil {
			return nil, err
		}
		posts[i].Likes = likes
		posts[i].Dislikes = dislikes
	}

	return posts, nil
}

func GetPostByID(db *sql.DB, id int) (models.Post, error) {
	var p models.Post
	err := db.QueryRow(`SELECT p.id, p.user_id, u.username, p.title, p.content, p.created_at
		FROM posts p JOIN users u ON u.id = p.user_id WHERE p.id = ?`, id).
		Scan(&p.ID, &p.UserID, &p.Username, &p.Title, &p.Content, &p.CreatedAt)
	if err != nil {
		return p, err
	}

	categories, err := GetCategoriesForPost(db, p.ID)
	if err != nil {
		return p, err
	}
	p.Categories = categories

	likes, dislikes, err := GetPostReactionCounts(db, p.ID)
	if err != nil {
		return p, err
	}
	p.Likes = likes
	p.Dislikes = dislikes

	return p, nil
}

func CreateComment(db *sql.DB, postID, userID int, content string) error {
	_, err := db.Exec(`INSERT INTO comments (post_id, user_id, content) VALUES (?, ?, ?)`, postID, userID, content)
	return err
}

func GetCommentsByPostID(db *sql.DB, postID int) ([]models.Comment, error) {
	rows, err := db.Query(`SELECT c.id, c.post_id, c.user_id, u.username, c.content, c.created_at
		FROM comments c JOIN users u ON u.id = c.user_id
		WHERE c.post_id = ? ORDER BY c.created_at ASC`, postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var comments []models.Comment
	for rows.Next() {
		var c models.Comment
		if err := rows.Scan(&c.ID, &c.PostID, &c.UserID, &c.Username, &c.Content, &c.CreatedAt); err != nil {
			return nil, err
		}
		comments = append(comments, c)
	}

	for i := range comments {
		likes, dislikes, err := GetCommentReactionCounts(db, comments[i].ID)
		if err != nil {
			return nil, err
		}
		comments[i].Likes = likes
		comments[i].Dislikes = dislikes
	}

	return comments, nil
}

// SetPostReaction toggles or switches a user's reaction. It starts with the
// DELETE so the transaction takes the write lock right away, which makes two
// quick clicks wait for each other instead of failing.
func SetPostReaction(db *sql.DB, userID, postID, value int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	result, err := tx.Exec(`DELETE FROM post_reactions WHERE user_id = ? AND post_id = ? AND value = ?`, userID, postID, value)
	if err != nil {
		return err
	}

	removed, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if removed == 0 {
		_, err = tx.Exec(`INSERT INTO post_reactions (user_id, post_id, value) VALUES (?, ?, ?)
			ON CONFLICT(user_id, post_id) DO UPDATE SET value = excluded.value`, userID, postID, value)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

func GetPostReactionCounts(db *sql.DB, postID int) (likes, dislikes int, err error) {
	err = db.QueryRow(`SELECT COUNT(CASE WHEN value = 1 THEN 1 END), COUNT(CASE WHEN value = -1 THEN 1 END)
		FROM post_reactions WHERE post_id = ?`, postID).Scan(&likes, &dislikes)
	return
}

func SetCommentReaction(db *sql.DB, userID, commentID, value int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	result, err := tx.Exec(`DELETE FROM comment_reactions WHERE user_id = ? AND comment_id = ? AND value = ?`, userID, commentID, value)
	if err != nil {
		return err
	}

	removed, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if removed == 0 {
		_, err = tx.Exec(`INSERT INTO comment_reactions (user_id, comment_id, value) VALUES (?, ?, ?)
			ON CONFLICT(user_id, comment_id) DO UPDATE SET value = excluded.value`, userID, commentID, value)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

func GetCommentReactionCounts(db *sql.DB, commentID int) (likes, dislikes int, err error) {
	err = db.QueryRow(`SELECT COUNT(CASE WHEN value = 1 THEN 1 END), COUNT(CASE WHEN value = -1 THEN 1 END)
		FROM comment_reactions WHERE comment_id = ?`, commentID).Scan(&likes, &dislikes)
	return
}

func GetUserPostReaction(db *sql.DB, userID, postID int) int {
	var value int
	err := db.QueryRow(`SELECT value FROM post_reactions WHERE user_id = ? AND post_id = ?`, userID, postID).Scan(&value)
	if err != nil {
		return 0
	}
	return value
}

func GetUserCommentReaction(db *sql.DB, userID, commentID int) int {
	var value int
	err := db.QueryRow(`SELECT value FROM comment_reactions WHERE user_id = ? AND comment_id = ?`, userID, commentID).Scan(&value)
	if err != nil {
		return 0
	}
	return value
}
