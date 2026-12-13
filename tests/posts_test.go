package tests

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestProtectedRoutesRedirectToLogin(t *testing.T) {
	a := newApp(t)
	guest := a.newClient()

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{"create post page", http.MethodGet, "/post/create"},
		{"create post", http.MethodPost, "/post/create"},
		{"create comment", http.MethodPost, "/comment/create"},
		{"react to post", http.MethodPost, "/post/react"},
		{"react to comment", http.MethodPost, "/comment/react"},
		{"logout", http.MethodPost, "/logout"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var form url.Values
			if tc.method == http.MethodPost {
				form = url.Values{}
			}
			r := guest.request(tc.method, tc.path, form)

			assertStatus(t, r, http.StatusSeeOther)
			assertLocation(t, r, "/login")
		})
	}
}

func TestProtectedRoutesRejectExpiredSession(t *testing.T) {
	a := newApp(t)
	user := a.newUser("sleepy")
	token := sessionCookie(user.login("sleepy@example.com", testPassword)).Value

	if _, err := a.db.Exec(`UPDATE sessions SET expires_at = datetime('now', '-1 hour') WHERE token = ?`, token); err != nil {
		t.Fatal(err)
	}

	// a fresh client with only the cookie, so nothing else can authenticate the request
	r := a.newClient().request(http.MethodGet, "/post/create", nil, &http.Cookie{Name: "session_token", Value: token})

	assertStatus(t, r, http.StatusSeeOther)
	assertLocation(t, r, "/login")
	if got := a.queryInt(`SELECT COUNT(*) FROM sessions WHERE token = ?`, token); got != 0 {
		t.Fatal("the expired session should be deleted")
	}
}

func TestProtectedRoutesRejectUnknownToken(t *testing.T) {
	a := newApp(t)

	r := a.newClient().request(http.MethodGet, "/post/create", nil, &http.Cookie{Name: "session_token", Value: "not-a-real-token"})

	assertStatus(t, r, http.StatusSeeOther)
	assertLocation(t, r, "/login")
}

func TestCreatePost(t *testing.T) {
	tests := []struct {
		name       string
		title      string
		content    string
		categories []string // names, or "#999" for an id that does not exist, or "abc" for junk
		wantStatus int
		wantText   string
	}{
		{"success", "Hello world", "My first post", []string{"General"}, http.StatusSeeOther, ""},
		{"several categories", "Many topics", "Content here", []string{"Tech", "Gaming"}, http.StatusSeeOther, ""},
		{"surrounding spaces are trimmed", "  Spaced title  ", "  Spaced body  ", []string{"General"}, http.StatusSeeOther, ""},
		{"title at max length", strings.Repeat("t", 100), "Content here", []string{"General"}, http.StatusSeeOther, ""},
		{"arabic title counted in characters", strings.Repeat("ب", 100), "Content here", []string{"General"}, http.StatusSeeOther, ""},
		{"no category", "No category", "Content here", nil, http.StatusBadRequest, "Select at least one category"},
		{"nonexistent category", "Bad category", "Content here", []string{"#999"}, http.StatusBadRequest, "Invalid category"},
		{"one valid and one nonexistent category", "Half bad", "Content here", []string{"General", "#999"}, http.StatusBadRequest, "Invalid category"},
		{"junk category id", "Junk category", "Content here", []string{"abc"}, http.StatusBadRequest, "Invalid category"},
		{"empty title", "", "Content here", []string{"General"}, http.StatusBadRequest, "Title and content are required"},
		{"whitespace-only title", "     ", "Content here", []string{"General"}, http.StatusBadRequest, "Title and content are required"},
		{"empty content", "A title", "", []string{"General"}, http.StatusBadRequest, "Title and content are required"},
		{"whitespace-only content", "A title", " \t\n ", []string{"General"}, http.StatusBadRequest, "Title and content are required"},
		{"title too long", strings.Repeat("t", 101), "Content here", []string{"General"}, http.StatusBadRequest, "Title must be at most 100 characters"},
		{"arabic title too long", strings.Repeat("ب", 101), "Content here", []string{"General"}, http.StatusBadRequest, "Title must be at most 100 characters"},
		{"content at max length", "Long one", strings.Repeat("c", 5000), []string{"General"}, http.StatusSeeOther, ""},
		{"content too long", "Too long", strings.Repeat("c", 5001), []string{"General"}, http.StatusBadRequest, "Content must be at most 5000 characters"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := newApp(t)
			user := a.newUser("writer")

			form := url.Values{"title": {tc.title}, "content": {tc.content}}
			for _, name := range tc.categories {
				switch {
				case strings.HasPrefix(name, "#"):
					form.Add("categories", name[1:])
				case name == "abc":
					form.Add("categories", name)
				default:
					form.Add("categories", strconv.Itoa(a.categoryID(name)))
				}
			}

			r := user.post("/post/create", form)
			assertStatus(t, r, tc.wantStatus)

			if tc.wantStatus == http.StatusSeeOther {
				assertLocation(t, r, "/")
				if got := a.queryInt(`SELECT COUNT(*) FROM posts WHERE user_id = ?`, a.userID("writer")); got != 1 {
					t.Fatalf("posts in database = %d, want 1", got)
				}
				if got := a.queryInt(`SELECT COUNT(*) FROM post_categories`); got != len(tc.categories) {
					t.Fatalf("post_categories rows = %d, want %d", got, len(tc.categories))
				}
				return
			}

			assertContains(t, r, tc.wantText)
			if got := a.queryInt(`SELECT COUNT(*) FROM posts`); got != 0 {
				t.Fatalf("posts in database = %d, want 0", got)
			}
			if got := a.queryInt(`SELECT COUNT(*) FROM post_categories`); got != 0 {
				t.Fatalf("post_categories rows = %d, want 0", got)
			}
		})
	}
}

func TestCreatePostTrimsWhitespace(t *testing.T) {
	a := newApp(t)
	user := a.newUser("writer")
	user.post("/post/create", url.Values{
		"title":      {"  Padded  "},
		"content":    {"  body text  "},
		"categories": {strconv.Itoa(a.categoryID("General"))},
	})

	var title, content string
	if err := a.db.QueryRow(`SELECT title, content FROM posts`).Scan(&title, &content); err != nil {
		t.Fatal(err)
	}
	if title != "Padded" || content != "body text" {
		t.Fatalf("stored %q and %q, want trimmed values", title, content)
	}
}

func TestCreatePostFormKeepsInput(t *testing.T) {
	a := newApp(t)
	user := a.newUser("writer")

	r := user.post("/post/create", url.Values{"title": {"Keep me"}, "content": {"Keep this body"}})

	assertStatus(t, r, http.StatusBadRequest)
	assertContains(t, r, `value="Keep me"`)
	assertContains(t, r, "Keep this body")
}

func TestCreatePostRequiresPostMethodForSubmit(t *testing.T) {
	a := newApp(t)
	user := a.newUser("writer")

	assertStatus(t, user.get("/post/create"), http.StatusOK)
	assertStatus(t, user.request(http.MethodPut, "/post/create", url.Values{}), http.StatusMethodNotAllowed)
}

func TestViewPost(t *testing.T) {
	a := newApp(t)
	user := a.newUser("writer")
	id := a.newPost(user, "Visible post", "Visible body", "General")

	t.Run("guests can read a post", func(t *testing.T) {
		r := a.newClient().get("/post?id=" + strconv.Itoa(id))
		assertStatus(t, r, http.StatusOK)
		assertContains(t, r, "Visible post")
		assertContains(t, r, "Visible body")
	})

	t.Run("bad requests", func(t *testing.T) {
		guest := a.newClient()
		assertStatus(t, guest.get("/post?id=999"), http.StatusNotFound)
		assertStatus(t, guest.get("/post?id=abc"), http.StatusBadRequest)
		assertStatus(t, guest.get("/post"), http.StatusBadRequest)
	})
}

func TestHomePage(t *testing.T) {
	a := newApp(t)

	t.Run("empty forum", func(t *testing.T) {
		r := a.newClient().get("/")
		assertStatus(t, r, http.StatusOK)
		assertContains(t, r, "No posts yet.")
	})

	t.Run("unknown path is a 404", func(t *testing.T) {
		assertStatus(t, a.newClient().get("/no-such-page"), http.StatusNotFound)
	})

	t.Run("posts are escaped", func(t *testing.T) {
		user := a.newUser("writer")
		a.newPost(user, "<script>alert(1)</script>", "body", "General")

		r := a.newClient().get("/")
		assertStatus(t, r, http.StatusOK)
		assertNotContains(t, r, "<script>alert(1)</script>")
	})
}

func TestHomePageReportsDatabaseFailure(t *testing.T) {
	a := newApp(t)
	a.db.Close()

	assertStatus(t, a.newClient().get("/"), http.StatusInternalServerError)
}

func TestErrorPageShowsLoginState(t *testing.T) {
	a := newApp(t)

	t.Run("guest sees log in", func(t *testing.T) {
		r := a.newClient().get("/no-such-page")
		assertStatus(t, r, http.StatusNotFound)
		assertContains(t, r, `href="/login"`)
		assertNotContains(t, r, `action="/logout"`)
	})

	t.Run("logged in user sees log out", func(t *testing.T) {
		r := a.newUser("member").get("/no-such-page")
		assertStatus(t, r, http.StatusNotFound)
		assertContains(t, r, `action="/logout"`)
	})
}

func TestComments(t *testing.T) {
	tests := []struct {
		name       string
		postID     func(real int) string
		content    string
		wantStatus int
		wantText   string
	}{
		{"success", func(id int) string { return strconv.Itoa(id) }, "Nice post", http.StatusSeeOther, ""},
		{"trimmed", func(id int) string { return strconv.Itoa(id) }, "  Padded comment  ", http.StatusSeeOther, ""},
		{"nonexistent post", func(int) string { return "999" }, "Nice post", http.StatusNotFound, "Post not found"},
		{"invalid post id", func(int) string { return "abc" }, "Nice post", http.StatusBadRequest, ""},
		{"missing post id", func(int) string { return "" }, "Nice post", http.StatusBadRequest, ""},
		{"empty comment", func(id int) string { return strconv.Itoa(id) }, "", http.StatusBadRequest, "Comment cannot be empty"},
		{"whitespace-only comment", func(id int) string { return strconv.Itoa(id) }, "  \n\t ", http.StatusBadRequest, "Comment cannot be empty"},
		{"comment at max length", func(id int) string { return strconv.Itoa(id) }, strings.Repeat("c", 1000), http.StatusSeeOther, ""},
		{"comment too long", func(id int) string { return strconv.Itoa(id) }, strings.Repeat("c", 1001), http.StatusBadRequest, "1000"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := newApp(t)
			user := a.newUser("talker")
			postID := a.newPost(user, "Discuss me", "Body", "General")

			r := user.post("/comment/create", url.Values{"post_id": {tc.postID(postID)}, "content": {tc.content}})
			assertStatus(t, r, tc.wantStatus)

			want := 0
			if tc.wantStatus == http.StatusSeeOther {
				want = 1
				assertLocation(t, r, "/post?id="+strconv.Itoa(postID))
			}
			if tc.wantText != "" {
				assertContains(t, r, tc.wantText)
			}
			if got := a.queryInt(`SELECT COUNT(*) FROM comments`); got != want {
				t.Fatalf("comments in database = %d, want %d", got, want)
			}
		})
	}
}

func TestCommentAppearsOnPost(t *testing.T) {
	a := newApp(t)
	user := a.newUser("talker")
	postID := a.newPost(user, "Discuss me", "Body", "General")
	a.newComment(user, postID, "A very unique comment")

	r := a.newClient().get("/post?id=" + strconv.Itoa(postID))

	assertStatus(t, r, http.StatusOK)
	assertContains(t, r, "A very unique comment")
}

func TestOrphanRowsAreRejectedByTheDatabase(t *testing.T) {
	a := newApp(t)
	a.newUser("someone")
	userID := a.userID("someone")

	if got := a.queryInt(`PRAGMA foreign_keys`); got != 1 {
		t.Fatalf("PRAGMA foreign_keys = %d, want 1", got)
	}

	statements := []struct {
		name  string
		query string
		args  []interface{}
	}{
		{"comment on missing post", `INSERT INTO comments (post_id, user_id, content) VALUES (?, ?, 'x')`, []interface{}{999, userID}},
		{"post reaction on missing post", `INSERT INTO post_reactions (user_id, post_id, value) VALUES (?, ?, 1)`, []interface{}{userID, 999}},
		{"comment reaction on missing comment", `INSERT INTO comment_reactions (user_id, comment_id, value) VALUES (?, ?, 1)`, []interface{}{userID, 999}},
		{"post for missing user", `INSERT INTO posts (user_id, title, content) VALUES (?, 't', 'c')`, []interface{}{999}},
		{"category link to missing post", `INSERT INTO post_categories (post_id, category_id) VALUES (?, 1)`, []interface{}{999}},
	}

	for _, tc := range statements {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := a.db.Exec(tc.query, tc.args...); err == nil {
				t.Fatal("the insert should have been rejected by a foreign key")
			}
		})
	}
}
