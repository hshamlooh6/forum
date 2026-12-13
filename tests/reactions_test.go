package tests

import (
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"testing"
)

type counts struct{ likes, dislikes int }

func (a *app) postCounts(postID int) counts {
	a.t.Helper()
	return counts{
		likes:    a.queryInt(`SELECT COUNT(*) FROM post_reactions WHERE post_id = ? AND value = 1`, postID),
		dislikes: a.queryInt(`SELECT COUNT(*) FROM post_reactions WHERE post_id = ? AND value = -1`, postID),
	}
}

func (a *app) commentCounts(commentID int) counts {
	a.t.Helper()
	return counts{
		likes:    a.queryInt(`SELECT COUNT(*) FROM comment_reactions WHERE comment_id = ? AND value = 1`, commentID),
		dislikes: a.queryInt(`SELECT COUNT(*) FROM comment_reactions WHERE comment_id = ? AND value = -1`, commentID),
	}
}

func reactForm(postID, value int) url.Values {
	return url.Values{"post_id": {strconv.Itoa(postID)}, "value": {strconv.Itoa(value)}}
}

func TestPostReactions(t *testing.T) {
	a := newApp(t)
	author := a.newUser("author")
	postID := a.newPost(author, "React to me", "Body", "General")

	alice := a.newUser("alice")
	bob := a.newUser("bob")

	steps := []struct {
		name   string
		who    *client
		value  int
		expect counts
	}{
		{"alice likes", alice, 1, counts{1, 0}},
		{"alice likes again and the like is removed", alice, 1, counts{0, 0}},
		{"alice likes once more", alice, 1, counts{1, 0}},
		{"alice dislikes and the like is switched", alice, -1, counts{0, 1}},
		{"bob likes", bob, 1, counts{1, 1}},
		{"alice dislikes again and the dislike is removed", alice, -1, counts{1, 0}},
		{"bob dislikes and switches", bob, -1, counts{0, 1}},
	}

	// the steps build on each other, so they run in order
	for _, step := range steps {
		r := step.who.post("/post/react", reactForm(postID, step.value))
		assertStatus(t, r, http.StatusSeeOther)
		assertLocation(t, r, "/post?id="+strconv.Itoa(postID))

		if got := a.postCounts(postID); got != step.expect {
			t.Fatalf("%s: counts = %+v, want %+v", step.name, got, step.expect)
		}
	}
}

func TestPostReactionRedirectsHome(t *testing.T) {
	a := newApp(t)
	user := a.newUser("author")
	postID := a.newPost(user, "React to me", "Body", "General")

	form := reactForm(postID, 1)
	form.Set("redirect", "home")
	r := user.post("/post/react", form)

	assertStatus(t, r, http.StatusSeeOther)
	assertLocation(t, r, "/#post-"+strconv.Itoa(postID))
}

func TestPostReactionErrors(t *testing.T) {
	tests := []struct {
		name       string
		form       url.Values
		wantStatus int
	}{
		{"nonexistent post", url.Values{"post_id": {"999"}, "value": {"1"}}, http.StatusNotFound},
		{"invalid post id", url.Values{"post_id": {"abc"}, "value": {"1"}}, http.StatusBadRequest},
		{"missing post id", url.Values{"value": {"1"}}, http.StatusBadRequest},
		{"value zero", url.Values{"post_id": {"1"}, "value": {"0"}}, http.StatusBadRequest},
		{"value too big", url.Values{"post_id": {"1"}, "value": {"5"}}, http.StatusBadRequest},
		{"missing value", url.Values{"post_id": {"1"}}, http.StatusBadRequest},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := newApp(t)
			user := a.newUser("author")
			a.newPost(user, "A post", "Body", "General")

			assertStatus(t, user.post("/post/react", tc.form), tc.wantStatus)
			if got := a.queryInt(`SELECT COUNT(*) FROM post_reactions`); got != 0 {
				t.Fatalf("reactions in database = %d, want 0", got)
			}
		})
	}

	t.Run("GET is not allowed", func(t *testing.T) {
		a := newApp(t)
		user := a.newUser("author")
		assertStatus(t, user.get("/post/react"), http.StatusMethodNotAllowed)
	})
}

func TestCommentReactions(t *testing.T) {
	a := newApp(t)
	author := a.newUser("author")
	postID := a.newPost(author, "A post", "Body", "General")
	commentID := a.newComment(author, postID, "React to this comment")

	alice := a.newUser("alice")
	bob := a.newUser("bob")

	form := func(value int) url.Values {
		return url.Values{
			"comment_id": {strconv.Itoa(commentID)},
			"post_id":    {strconv.Itoa(postID)},
			"value":      {strconv.Itoa(value)},
		}
	}

	steps := []struct {
		name   string
		who    *client
		value  int
		expect counts
	}{
		{"alice likes", alice, 1, counts{1, 0}},
		{"alice likes again and the like is removed", alice, 1, counts{0, 0}},
		{"alice dislikes", alice, -1, counts{0, 1}},
		{"alice likes and the dislike is switched", alice, 1, counts{1, 0}},
		{"bob dislikes", bob, -1, counts{1, 1}},
	}

	for _, step := range steps {
		r := step.who.post("/comment/react", form(step.value))
		assertStatus(t, r, http.StatusSeeOther)
		assertLocation(t, r, "/post?id="+strconv.Itoa(postID)+"#comment-"+strconv.Itoa(commentID))

		if got := a.commentCounts(commentID); got != step.expect {
			t.Fatalf("%s: counts = %+v, want %+v", step.name, got, step.expect)
		}
	}
}

func TestCommentReactionErrors(t *testing.T) {
	a := newApp(t)
	user := a.newUser("author")
	postID := a.newPost(user, "A post", "Body", "General")
	a.newComment(user, postID, "A comment")

	tests := []struct {
		name       string
		form       url.Values
		wantStatus int
	}{
		{"nonexistent comment", url.Values{"comment_id": {"999"}, "post_id": {"1"}, "value": {"1"}}, http.StatusNotFound},
		{"invalid comment id", url.Values{"comment_id": {"abc"}, "post_id": {"1"}, "value": {"1"}}, http.StatusBadRequest},
		{"invalid value", url.Values{"comment_id": {"1"}, "post_id": {"1"}, "value": {"2"}}, http.StatusBadRequest},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertStatus(t, user.post("/comment/react", tc.form), tc.wantStatus)
			if got := a.queryInt(`SELECT COUNT(*) FROM comment_reactions`); got != 0 {
				t.Fatalf("reactions in database = %d, want 0", got)
			}
		})
	}
}

// Two requests from the same user at the same moment must not break the
// primary key or return a server error.
func TestConcurrentReactionsDoNotFail(t *testing.T) {
	a := newApp(t)
	user := a.newUser("fast")
	postID := a.newPost(user, "Race me", "Body", "General")

	const requests = 8
	statuses := make([]int, requests)
	errs := make([]error, requests)

	var wg sync.WaitGroup
	for i := 0; i < requests; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r, err := user.tryRequest(http.MethodPost, "/post/react", reactForm(postID, 1))
			statuses[i], errs[i] = r.Status, err
		}(i)
	}
	wg.Wait()

	for i := range statuses {
		if errs[i] != nil {
			t.Fatalf("request %d: %v", i, errs[i])
		}
		if statuses[i] != http.StatusSeeOther {
			t.Fatalf("request %d: status = %d, want %d", i, statuses[i], http.StatusSeeOther)
		}
	}

	// every request is a toggle, so what is left depends on timing,
	// but there can never be more than one row for this user and post
	if got := a.queryInt(`SELECT COUNT(*) FROM post_reactions WHERE post_id = ?`, postID); got > 1 {
		t.Fatalf("reaction rows = %d, want at most 1", got)
	}
}
