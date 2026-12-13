package database

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

func CreateUser(db *sql.DB, email, username, hashedPassword string) error {

	_, err := db.Exec(`INSERT INTO users (email, username, password) VALUES (?, ?, ?)`, email, username, hashedPassword)
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return ErrUserExists
	}
	return err
}

func EmailExists(db *sql.DB, email string) (bool, error) {

	var id int
	err := db.QueryRow(`SELECT id FROM users WHERE email = ? COLLATE NOCASE`, email).Scan(&id)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func UsernameExists(db *sql.DB, username string) (bool, error) {

	var id int
	err := db.QueryRow(`SELECT id FROM users WHERE username = ? COLLATE NOCASE`, username).Scan(&id)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func GetUserByEmail(db *sql.DB, email string) (id int, username, hashedPassword string, err error) {
	err = db.QueryRow(`SELECT id, username, password FROM users WHERE email = ? COLLATE NOCASE`, email).Scan(&id, &username, &hashedPassword)
	return
}

func CreateSession(db *sql.DB, userID int, token string, expiresAt time.Time) error {
	_, err := db.Exec(`INSERT INTO sessions (user_id, token, expires_at) VALUES (?, ?, ?)`, userID, token, expiresAt)
	return err
}

func DeleteSessionsByUserID(db *sql.DB, userID int) error {
	_, err := db.Exec(`DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

func GetSessionByToken(db *sql.DB, token string) (userID int, expiresAt time.Time, err error) {
	err = db.QueryRow(`SELECT user_id, expires_at FROM sessions WHERE token = ?`, token).Scan(&userID, &expiresAt)
	return
}

func DeleteSessionByToken(db *sql.DB, token string) error {
	_, err := db.Exec(`DELETE FROM sessions WHERE token = ?`, token)
	return err
}

var ErrUserNotFound = errors.New("User not found")

var ErrUserExists = errors.New("User already exists")
