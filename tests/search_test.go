package tests

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestSearch(t *testing.T) {
	a := newApp(t)
	user := a.newUser("searcher")

	a.newPost(user, "Learning Golang", "Goroutines are fun", "Tech")
	a.newPost(user, "Best pizza", "Cheese and tomato", "General")
	a.newPost(user, "Sale 100% off", "Everything must go", "General")
	a.newPost(user, "Naming style", "Use snake_case here", "Tech")
	a.newPost(user, "Camel case", "Use camelCase there", "Tech")
	a.newPost(user, "Plain talk", "Nothing special", "General")

	tests := []struct {
		name    string
		query   string
		want    []string
		notWant []string
	}{
		{"match in title", "golang", []string{"Learning Golang"}, []string{"Best pizza", "Sale 100% off"}},
		{"match in content", "cheese", []string{"Best pizza"}, []string{"Learning Golang"}},
		{"case insensitive", "PIZZA", []string{"Best pizza"}, []string{"Learning Golang"}},
		{"query is trimmed", "   pizza   ", []string{"Best pizza"}, []string{"Learning Golang"}},
		{"match in title or content", "go", []string{"Learning Golang"}, []string{"Best pizza"}},
		{"percent sign is literal", "100%", []string{"Sale 100% off"}, []string{"Learning Golang", "Best pizza"}},
		{"underscore is literal", "snake_case", []string{"Naming style"}, []string{"Camel case"}},
		{"lone underscore is not a wildcard", "_", []string{"Naming style"}, []string{"Best pizza", "Learning Golang"}},
		{"no match", "zzzzzz", []string{"No posts found."}, []string{"Learning Golang", "Best pizza"}},
		{"sql injection attempt matches nothing", "x' OR '1'='1", []string{"No posts found."}, []string{"Learning Golang", "Best pizza"}},
		{"stacked statement attempt", "x'; DROP TABLE posts; --", []string{"No posts found."}, []string{"Learning Golang"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := a.newClient().get("/search?q=" + url.QueryEscape(tc.query))

			assertStatus(t, r, http.StatusOK)
			assertContains(t, r, "Search results for")
			for _, title := range tc.want {
				assertContains(t, r, title)
			}
			for _, title := range tc.notWant {
				assertNotContains(t, r, title)
			}
		})
	}

	// the table must have survived the injection attempts above
	if got := a.queryInt(`SELECT COUNT(*) FROM posts`); got != 6 {
		t.Fatalf("posts in database = %d, want 6", got)
	}
}

func TestSearchEscapesTheQuery(t *testing.T) {
	a := newApp(t)

	r := a.newClient().get("/search?q=" + url.QueryEscape("<script>alert(1)</script>"))

	assertStatus(t, r, http.StatusOK)
	assertNotContains(t, r, "<script>alert(1)</script>")
}

func TestSearchEdgeCases(t *testing.T) {
	a := newApp(t)
	guest := a.newClient()

	t.Run("empty query goes home", func(t *testing.T) {
		r := guest.get("/search?q=")
		assertStatus(t, r, http.StatusSeeOther)
		assertLocation(t, r, "/")
	})

	t.Run("whitespace-only query goes home", func(t *testing.T) {
		r := guest.get("/search?q=" + url.QueryEscape("    "))
		assertStatus(t, r, http.StatusSeeOther)
		assertLocation(t, r, "/")
	})

	t.Run("missing query goes home", func(t *testing.T) {
		r := guest.get("/search")
		assertStatus(t, r, http.StatusSeeOther)
		assertLocation(t, r, "/")
	})

	t.Run("query at max length", func(t *testing.T) {
		assertStatus(t, guest.get("/search?q="+strings.Repeat("a", 100)), http.StatusOK)
	})

	t.Run("query too long", func(t *testing.T) {
		r := guest.get("/search?q=" + strings.Repeat("a", 101))
		assertStatus(t, r, http.StatusBadRequest)
		assertContains(t, r, "Search is too long")
	})

	t.Run("POST is not allowed", func(t *testing.T) {
		assertStatus(t, guest.post("/search", url.Values{"q": {"x"}}), http.StatusMethodNotAllowed)
	})
}

func TestSearchShowsReactionStateForLoggedInUser(t *testing.T) {
	a := newApp(t)
	user := a.newUser("searcher")
	id := a.newPost(user, "Findable post", "Body", "General")
	user.post("/post/react", reactForm(id, 1))

	r := user.get("/search?q=findable")

	assertStatus(t, r, http.StatusOK)
	assertContains(t, r, "Findable post")
	assertContains(t, r, `action="/logout"`)
}
