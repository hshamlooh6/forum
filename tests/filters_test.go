package tests

import (
	"net/http"
	"strconv"
	"testing"
)

func TestFilters(t *testing.T) {
	a := newApp(t)
	alice := a.newUser("alice")
	bob := a.newUser("bob")

	a.newPost(alice, "Alice tech post", "About computers", "Tech")
	a.newPost(alice, "Alice gaming post", "About games", "Gaming")
	a.newPost(bob, "Bob tech post", "About phones", "Tech")
	a.newPost(bob, "Bob music post", "About songs", "Music")
	a.newPost(bob, "Bob multi post", "About everything", "Tech", "Music")

	// alice likes one of bob's posts, dislikes another
	alice.post("/post/react", reactForm(a.postID("Bob music post"), 1))
	alice.post("/post/react", reactForm(a.postID("Bob tech post"), -1))

	tests := []struct {
		name    string
		who     *client
		path    string
		want    []string
		notWant []string
	}{
		{
			name:    "no filter shows everything",
			who:     a.newClient(),
			path:    "/",
			want:    []string{"Alice tech post", "Alice gaming post", "Bob tech post", "Bob music post", "Bob multi post"},
			notWant: nil,
		},
		{
			name:    "category tech",
			who:     a.newClient(),
			path:    "/?category=" + strconv.Itoa(a.categoryID("Tech")),
			want:    []string{"Alice tech post", "Bob tech post", "Bob multi post"},
			notWant: []string{"Alice gaming post", "Bob music post"},
		},
		{
			name:    "category music includes multi-category posts",
			who:     a.newClient(),
			path:    "/?category=" + strconv.Itoa(a.categoryID("Music")),
			want:    []string{"Bob music post", "Bob multi post"},
			notWant: []string{"Alice tech post", "Alice gaming post", "Bob tech post"},
		},
		{
			name:    "category with no posts",
			who:     a.newClient(),
			path:    "/?category=" + strconv.Itoa(a.categoryID("Sports")),
			want:    []string{"No posts"},
			notWant: []string{"Alice tech post", "Bob tech post", "Bob music post"},
		},
		{
			name:    "mine shows only my posts",
			who:     alice,
			path:    "/?filter=mine",
			want:    []string{"Alice tech post", "Alice gaming post"},
			notWant: []string{"Bob tech post", "Bob music post", "Bob multi post"},
		},
		{
			name:    "mine for another user",
			who:     bob,
			path:    "/?filter=mine",
			want:    []string{"Bob tech post", "Bob music post", "Bob multi post"},
			notWant: []string{"Alice tech post", "Alice gaming post"},
		},
		{
			name:    "liked shows only liked posts",
			who:     alice,
			path:    "/?filter=liked",
			want:    []string{"Bob music post"},
			notWant: []string{"Bob tech post", "Alice tech post", "Alice gaming post", "Bob multi post"},
		},
		{
			name:    "liked is empty for a user who liked nothing",
			who:     bob,
			path:    "/?filter=liked",
			want:    []string{"No posts"},
			notWant: []string{"Bob music post", "Alice tech post"},
		},
		{
			name:    "mine combined with a category",
			who:     bob,
			path:    "/?filter=mine&category=" + strconv.Itoa(a.categoryID("Music")),
			want:    []string{"Bob music post", "Bob multi post"},
			notWant: []string{"Bob tech post", "Alice tech post"},
		},
		{
			name:    "guests cannot use mine, so they see everything",
			who:     a.newClient(),
			path:    "/?filter=mine",
			want:    []string{"Alice tech post", "Bob music post"},
			notWant: nil,
		},
		{
			name:    "guests cannot use liked, so they see everything",
			who:     a.newClient(),
			path:    "/?filter=liked",
			want:    []string{"Alice tech post", "Bob music post"},
			notWant: nil,
		},
		{
			name:    "junk category is ignored",
			who:     a.newClient(),
			path:    "/?category=abc",
			want:    []string{"Alice tech post", "Bob music post"},
			notWant: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := tc.who.get(tc.path)

			assertStatus(t, r, http.StatusOK)
			for _, title := range tc.want {
				assertContains(t, r, title)
			}
			for _, title := range tc.notWant {
				assertNotContains(t, r, title)
			}
		})
	}
}
