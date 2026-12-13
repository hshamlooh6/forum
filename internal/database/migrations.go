package database

import "database/sql"

func RunMigrations(db *sql.DB) error {
	usersTable := `
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		email TEXT NOT NULL UNIQUE,
		username TEXT NOT NULL,
		password TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);`

	sessionsTable := `
	CREATE TABLE IF NOT EXISTS sessions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL,
		token TEXT NOT NULL UNIQUE,
		expires_at DATETIME NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (user_id) REFERENCES users(id)
	);`

	emailIndex := `
	CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email
	ON users(email COLLATE NOCASE);`

	usernameIndex := `
	CREATE UNIQUE INDEX IF NOT EXISTS idx_users_username
	ON users(username COLLATE NOCASE);`

	_, err := db.Exec(usersTable)
	if err != nil {
		return err
	}

	_, err = db.Exec(emailIndex)
	if err != nil {
		return err
	}

	_, err = db.Exec(usernameIndex)
	if err != nil {
		return err
	}

	_, err = db.Exec(sessionsTable)
	if err != nil {
		return err
	}

	return nil
}
