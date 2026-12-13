# Forum

A web forum built with Go, SQLite, HTML templates and CSS. Visitors can read posts, registered users can write posts and comments, react with likes and dislikes, and filter or search what they see. Only the Go standard library, `go-sqlite3` and `bcrypt` are used.

## Features

- Register and log in with email, username and password (passwords are stored as bcrypt hashes)
- Cookie sessions that last 24 hours, one active session per user
- Create posts with one or more categories
- Comment on posts
- Like and dislike posts and comments (clicking the same button again removes the reaction)
- Filter posts by category, by your own posts, or by posts you liked
- Search posts by title and content: `/search?q=...`
- Input validation with clear error messages (see limits below)
- Foreign keys are enforced, so comments and reactions cannot point to missing posts

### Input limits

| Field | Rule |
| --- | --- |
| Email | Must be a valid address and not already registered (not case sensitive) |
| Username | 3 to 20 characters, unique (not case sensitive) |
| Password | At least 8 characters, at most 72 bytes |
| Post title | Required, up to 100 characters |
| Post content | Required, up to 5000 characters |
| Comment | Required, up to 1000 characters |
| Search query | Up to 100 characters |

Leading and trailing spaces are trimmed, and whitespace-only values count as empty.

## Run locally

You need Go and a C compiler (go-sqlite3 uses cgo).

```
go run ./cmd/forum
```

Open http://localhost:8080. The `data/` folder and the database file are created on the first start.

## Run with Docker

```
docker build -t forum .
docker run -p 8080:8080 forum
```

To keep the database between runs, mount a volume for the data folder:

```
docker run -p 8080:8080 -v forum-data:/app/data forum
```

## Run the tests

```
go test ./...
```

The tests start the whole app with `net/http/httptest` and a temporary SQLite database, so nothing touches `data/forum.db`. They cover registration, login and sessions, protected routes, posts, comments, reactions, filters and search.

## Database

```
users 1---* sessions
users 1---* posts
users 1---* comments
posts 1---* comments
posts *---* categories        (through post_categories)
users *---* posts             (through post_reactions)
users *---* comments          (through comment_reactions)
```

| Table | Columns | Notes |
| --- | --- | --- |
| `users` | id, email, username, password, created_at | email is unique, username is unique ignoring case |
| `sessions` | id, user_id, token, expires_at, created_at | token is unique |
| `categories` | id, name | seeded with General, Tech, Gaming, Sports, Music |
| `posts` | id, user_id, title, content, created_at | |
| `post_categories` | post_id, category_id | primary key is both columns |
| `comments` | id, post_id, user_id, content, created_at | |
| `post_reactions` | user_id, post_id, value | value is 1 (like) or -1 (dislike), one row per user and post |
| `comment_reactions` | user_id, comment_id, value | same idea for comments |

## Project structure

```
cmd/forum/main.go            starts the app: database, migrations, router, server
internal/config/             constants: port, database path, session length, input limits
internal/database/           opening the database, migrations and all SQL queries
internal/handlers/           HTTP handlers: auth, posts, comments, reactions, filters, search, errors
internal/middleware/         RequireAuth and GetLoggedInUser (session checks)
internal/models/             data structs used by queries and templates
internal/router/             route registration
internal/utils/              password hashing, session tokens, cookies
web/templates/               HTML templates
web/static/css/              stylesheet
tests/                       integration tests
Dockerfile                   container build
```

## Team

| Name | What they built |
| --- | --- |
| Jassim Aljaber | Project foundation, registration and login, sessions and middleware, database setup, Docker |
| Hussain Shamlooh | Posts, categories, comments, likes and dislikes, filters, search, templates and styling, tests |
