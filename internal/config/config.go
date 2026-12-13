package config

import "time"

const (
	DBPath          = "data/forum.db"
	ServerPort      = ":8080"
	SessionDuration = 24 * time.Hour
)

const (
	UsernameMinLen   = 3
	UsernameMaxLen   = 20
	PasswordMinLen   = 8
	PasswordMaxBytes = 72 // bcrypt ignores anything longer, newer versions reject it
	TitleMaxLen      = 100
	PostMaxLen       = 5000
	CommentMaxLen    = 1000
	SearchMaxLen     = 100
)
