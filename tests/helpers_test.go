package tests

import (
	"database/sql"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"forum/internal/database"
	"forum/internal/handlers"
	"forum/internal/router"
)

const testPassword = "password123"

func TestMain(m *testing.M) {
	// templates and static files are loaded with paths relative to the project root
	if err := os.Chdir(".."); err != nil {
		log.Fatal(err)
	}
	if err := handlers.LoadTemplates(); err != nil {
		log.Fatal(err)
	}

	// the handlers log every error response, which only adds noise here
	log.SetOutput(io.Discard)

	os.Exit(m.Run())
}

// app is a running copy of the forum with its own temporary database.
type app struct {
	t      *testing.T
	db     *sql.DB
	server *httptest.Server
}

func newApp(t *testing.T) *app {
	t.Helper()

	db, err := database.OpenDatabase(filepath.Join(t.TempDir(), "forum.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	if err := database.RunMigrations(db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	if err := database.RunForumMigrations(db); err != nil {
		t.Fatalf("run forum migrations: %v", err)
	}

	server := httptest.NewServer(router.NewRouter(db))
	t.Cleanup(func() {
		server.Close()
		db.Close()
	})

	return &app{t: t, db: db, server: server}
}

func (a *app) queryInt(query string, args ...interface{}) int {
	a.t.Helper()
	var n int
	if err := a.db.QueryRow(query, args...).Scan(&n); err != nil {
		a.t.Fatalf("query %q: %v", query, err)
	}
	return n
}

func (a *app) categoryID(name string) int {
	a.t.Helper()
	return a.queryInt(`SELECT id FROM categories WHERE name = ?`, name)
}

func (a *app) userID(username string) int {
	a.t.Helper()
	return a.queryInt(`SELECT id FROM users WHERE username = ?`, username)
}

func (a *app) postID(title string) int {
	a.t.Helper()
	return a.queryInt(`SELECT id FROM posts WHERE title = ?`, title)
}

func (a *app) commentID(content string) int {
	a.t.Helper()
	return a.queryInt(`SELECT id FROM comments WHERE content = ?`, content)
}

// response is what a test needs to know about an HTTP answer.
type response struct {
	Status   int
	Body     string
	Location string
	Cookies  []*http.Cookie
}

// client is one browser: it keeps cookies but never follows redirects,
// so tests can look at the redirect itself.
type client struct {
	app  *app
	http *http.Client
}

func (a *app) newClient() *client {
	jar, err := cookiejar.New(nil)
	if err != nil {
		a.t.Fatal(err)
	}
	return &client{
		app: a,
		http: &http.Client{
			Jar: jar,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// newUser registers a user and logs them in. The username is also used for the email.
func (a *app) newUser(username string) *client {
	a.t.Helper()
	c := a.newClient()
	email := username + "@example.com"

	if r := c.register(email, username, testPassword); r.Status != http.StatusSeeOther {
		a.t.Fatalf("register %s: status %d", username, r.Status)
	}
	if r := c.login(email, testPassword); r.Status != http.StatusSeeOther {
		a.t.Fatalf("login %s: status %d", username, r.Status)
	}
	return c
}

func (c *client) tryRequest(method, path string, form url.Values, cookies ...*http.Cookie) (response, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}

	req, err := http.NewRequest(method, c.app.server.URL+path, body)
	if err != nil {
		return response{}, err
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return response{}, err
	}
	defer resp.Body.Close()

	text, err := io.ReadAll(resp.Body)
	if err != nil {
		return response{}, err
	}

	return response{
		Status:   resp.StatusCode,
		Body:     string(text),
		Location: resp.Header.Get("Location"),
		Cookies:  resp.Cookies(),
	}, nil
}

func (c *client) request(method, path string, form url.Values, cookies ...*http.Cookie) response {
	c.app.t.Helper()
	r, err := c.tryRequest(method, path, form, cookies...)
	if err != nil {
		c.app.t.Fatalf("%s %s: %v", method, path, err)
	}
	return r
}

func (c *client) get(path string) response {
	c.app.t.Helper()
	return c.request(http.MethodGet, path, nil)
}

func (c *client) post(path string, form url.Values) response {
	c.app.t.Helper()
	if form == nil {
		form = url.Values{}
	}
	return c.request(http.MethodPost, path, form)
}

func (c *client) register(email, username, password string) response {
	c.app.t.Helper()
	return c.post("/register", url.Values{"email": {email}, "username": {username}, "password": {password}})
}

func (c *client) login(email, password string) response {
	c.app.t.Helper()
	return c.post("/login", url.Values{"email": {email}, "password": {password}})
}

// newPost creates a post through the form and returns its id.
func (a *app) newPost(c *client, title, content string, categories ...string) int {
	a.t.Helper()
	form := url.Values{"title": {title}, "content": {content}}
	for _, name := range categories {
		form.Add("categories", strconv.Itoa(a.categoryID(name)))
	}
	if r := c.post("/post/create", form); r.Status != http.StatusSeeOther {
		a.t.Fatalf("create post %q: status %d", title, r.Status)
	}
	return a.postID(title)
}

// newComment adds a comment through the form and returns its id.
func (a *app) newComment(c *client, postID int, content string) int {
	a.t.Helper()
	form := url.Values{"post_id": {strconv.Itoa(postID)}, "content": {content}}
	if r := c.post("/comment/create", form); r.Status != http.StatusSeeOther {
		a.t.Fatalf("create comment %q: status %d", content, r.Status)
	}
	return a.commentID(content)
}

func assertStatus(t *testing.T, r response, want int) {
	t.Helper()
	if r.Status != want {
		t.Fatalf("status = %d, want %d (location %q)", r.Status, want, r.Location)
	}
}

func assertLocation(t *testing.T, r response, want string) {
	t.Helper()
	if r.Location != want {
		t.Fatalf("location = %q, want %q", r.Location, want)
	}
}

func assertContains(t *testing.T, r response, want string) {
	t.Helper()
	if !strings.Contains(r.Body, want) {
		t.Fatalf("page does not contain %q", want)
	}
}

func assertNotContains(t *testing.T, r response, unwanted string) {
	t.Helper()
	if strings.Contains(r.Body, unwanted) {
		t.Fatalf("page should not contain %q", unwanted)
	}
}
