package tests

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"forum/internal/utils"
)

func sessionCookie(r response) *http.Cookie {
	for _, cookie := range r.Cookies {
		if cookie.Name == utils.SessionCookieName {
			return cookie
		}
	}
	return nil
}

func TestRegister(t *testing.T) {
	tests := []struct {
		name       string
		email      string
		username   string
		password   string
		wantStatus int
		wantText   string
	}{
		{"success", "new@example.com", "newuser", "password123", http.StatusSeeOther, ""},
		{"username at max length", "new@example.com", strings.Repeat("a", 20), "password123", http.StatusSeeOther, ""},
		{"arabic username counted in characters", "new@example.com", strings.Repeat("م", 20), "password123", http.StatusSeeOther, ""},
		{"duplicate email", "taken@example.com", "otheruser", "password123", http.StatusBadRequest, "Email already registered"},
		{"duplicate username", "other@example.com", "takenuser", "password123", http.StatusBadRequest, "Username already taken"},
		{"duplicate username in another case", "other@example.com", "TAKENUSER", "password123", http.StatusBadRequest, "Username already taken"},
		{"invalid email", "not-an-email", "newuser", "password123", http.StatusBadRequest, "Invalid email address"},
		{"email with a display name", "Bob <bob@example.com>", "newuser", "password123", http.StatusBadRequest, "Invalid email address"},
		{"empty email", "", "newuser", "password123", http.StatusBadRequest, "All fields are required"},
		{"empty username", "new@example.com", "", "password123", http.StatusBadRequest, "All fields are required"},
		{"whitespace-only username", "new@example.com", "     ", "password123", http.StatusBadRequest, "All fields are required"},
		{"empty password", "new@example.com", "newuser", "", http.StatusBadRequest, "All fields are required"},
		{"all fields empty", "", "", "", http.StatusBadRequest, "All fields are required"},
		{"username too short", "new@example.com", "ab", "password123", http.StatusBadRequest, "Username must be between 3 and 20 characters"},
		{"username too long", "new@example.com", strings.Repeat("a", 21), "password123", http.StatusBadRequest, "Username must be between 3 and 20 characters"},
		{"password too short", "new@example.com", "newuser", "short", http.StatusBadRequest, "Password must be at least 8 characters"},
		{"password too long for bcrypt", "new@example.com", "newuser", strings.Repeat("a", 73), http.StatusBadRequest, "Password must be at most 72 bytes"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := newApp(t)
			if r := a.newClient().register("taken@example.com", "takenuser", testPassword); r.Status != http.StatusSeeOther {
				t.Fatalf("seed user: status %d", r.Status)
			}

			r := a.newClient().register(tc.email, tc.username, tc.password)

			assertStatus(t, r, tc.wantStatus)
			if tc.wantText != "" {
				assertContains(t, r, tc.wantText)
			}

			wantUsers := 1
			if tc.wantStatus == http.StatusSeeOther {
				assertLocation(t, r, "/login")
				wantUsers = 2
			}
			if got := a.queryInt(`SELECT COUNT(*) FROM users`); got != wantUsers {
				t.Fatalf("users in database = %d, want %d", got, wantUsers)
			}
		})
	}
}

func TestRegisterKeepsTypedValues(t *testing.T) {
	a := newApp(t)

	r := a.newClient().register("typed@example.com", "typeduser", "short")

	assertStatus(t, r, http.StatusBadRequest)
	assertContains(t, r, `value="typed@example.com"`)
	assertContains(t, r, `value="typeduser"`)
	assertNotContains(t, r, "short\"")
}

func TestRegisterHashesPassword(t *testing.T) {
	a := newApp(t)
	a.newClient().register("hash@example.com", "hashuser", testPassword)

	var stored string
	if err := a.db.QueryRow(`SELECT password FROM users WHERE username = ?`, "hashuser").Scan(&stored); err != nil {
		t.Fatal(err)
	}

	if stored == testPassword {
		t.Fatal("password is stored as plain text")
	}
	if !strings.HasPrefix(stored, "$2a$") {
		t.Fatalf("stored password %q does not look like a bcrypt hash", stored)
	}
}

func TestLogin(t *testing.T) {
	tests := []struct {
		name        string
		email       string
		password    string
		wantStatus  int
		wantSession bool
	}{
		{"success", "login@example.com", testPassword, http.StatusSeeOther, true},
		{"wrong password", "login@example.com", "wrongpassword", http.StatusUnauthorized, false},
		{"unknown email", "nobody@example.com", testPassword, http.StatusUnauthorized, false},
		{"empty credentials", "", "", http.StatusBadRequest, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := newApp(t)
			if r := a.newClient().register("login@example.com", "loginuser", testPassword); r.Status != http.StatusSeeOther {
				t.Fatalf("seed user: status %d", r.Status)
			}

			r := a.newClient().login(tc.email, tc.password)

			assertStatus(t, r, tc.wantStatus)
			cookie := sessionCookie(r)

			if !tc.wantSession {
				assertContains(t, r, "<form")
				if cookie != nil {
					t.Fatal("a failed login must not set a session cookie")
				}
				if got := a.queryInt(`SELECT COUNT(*) FROM sessions`); got != 0 {
					t.Fatalf("sessions in database = %d, want 0", got)
				}
				return
			}

			assertLocation(t, r, "/")
			if cookie == nil || cookie.Value == "" {
				t.Fatal("login did not set a session cookie")
			}
			if !cookie.HttpOnly {
				t.Error("session cookie should be HttpOnly")
			}
			if !cookie.Expires.After(time.Now()) {
				t.Errorf("session cookie expires at %v, which is not in the future", cookie.Expires)
			}
			if got := a.queryInt(`SELECT COUNT(*) FROM sessions WHERE token = ? AND user_id = ?`, cookie.Value, a.userID("loginuser")); got != 1 {
				t.Fatalf("matching sessions in database = %d, want 1", got)
			}
		})
	}
}

func TestLoginReplacesOldSession(t *testing.T) {
	a := newApp(t)
	a.newClient().register("sam@example.com", "samuel", testPassword)

	firstBrowser := a.newClient()
	oldToken := sessionCookie(firstBrowser.login("sam@example.com", testPassword)).Value

	secondBrowser := a.newClient()
	newToken := sessionCookie(secondBrowser.login("sam@example.com", testPassword)).Value

	if oldToken == newToken {
		t.Fatal("a new login should get a new token")
	}
	if got := a.queryInt(`SELECT COUNT(*) FROM sessions`); got != 1 {
		t.Fatalf("sessions in database = %d, want 1", got)
	}
	if got := a.queryInt(`SELECT COUNT(*) FROM sessions WHERE token = ?`, oldToken); got != 0 {
		t.Fatal("the old session is still in the database")
	}

	old := firstBrowser.get("/post/create")
	assertStatus(t, old, http.StatusSeeOther)
	assertLocation(t, old, "/login")

	assertStatus(t, secondBrowser.get("/post/create"), http.StatusOK)
}

func TestLogout(t *testing.T) {
	a := newApp(t)
	user := a.newUser("leaver")

	t.Run("GET is not allowed", func(t *testing.T) {
		assertStatus(t, user.get("/logout"), http.StatusMethodNotAllowed)
		assertStatus(t, user.get("/post/create"), http.StatusOK)
	})

	t.Run("POST ends the session", func(t *testing.T) {
		r := user.post("/logout", nil)

		assertStatus(t, r, http.StatusSeeOther)
		assertLocation(t, r, "/")

		cookie := sessionCookie(r)
		if cookie == nil || cookie.Value != "" || !cookie.Expires.Before(time.Now()) {
			t.Fatal("logout should clear the session cookie")
		}
		if got := a.queryInt(`SELECT COUNT(*) FROM sessions`); got != 0 {
			t.Fatalf("sessions in database = %d, want 0", got)
		}

		after := user.get("/post/create")
		assertStatus(t, after, http.StatusSeeOther)
		assertLocation(t, after, "/login")
	})
}

func TestEmailIsCaseInsensitive(t *testing.T) {
	t.Run("duplicate email in another case is rejected", func(t *testing.T) {
		a := newApp(t)
		if r := a.newClient().register("Ali@Example.com", "ali", testPassword); r.Status != http.StatusSeeOther {
			t.Fatalf("seed user: status %d", r.Status)
		}

		r := a.newClient().register("ali@example.com", "ali2", testPassword)

		assertStatus(t, r, http.StatusBadRequest)
		assertContains(t, r, "Email already registered")
		if got := a.queryInt(`SELECT COUNT(*) FROM users`); got != 1 {
			t.Fatalf("users in database = %d, want 1", got)
		}
	})

	t.Run("email is stored in lowercase", func(t *testing.T) {
		a := newApp(t)
		a.newClient().register("Ali@Example.com", "ali", testPassword)

		if got := a.queryInt(`SELECT COUNT(*) FROM users WHERE email = 'ali@example.com'`); got != 1 {
			t.Fatal("the email should be saved in lowercase")
		}
	})

	t.Run("login ignores case and surrounding spaces", func(t *testing.T) {
		a := newApp(t)
		a.newClient().register("Ali@Example.com", "ali", testPassword)

		r := a.newClient().login(" ali@example.com ", testPassword)

		assertStatus(t, r, http.StatusSeeOther)
		assertLocation(t, r, "/")
		if sessionCookie(r) == nil {
			t.Fatal("login did not set a session cookie")
		}
	})

	t.Run("older rows saved with capitals still match", func(t *testing.T) {
		a := newApp(t)
		a.newClient().register("old@example.com", "olduser", testPassword)
		if _, err := a.db.Exec(`UPDATE users SET email = 'Old@Example.com' WHERE username = 'olduser'`); err != nil {
			t.Fatal(err)
		}

		assertStatus(t, a.newClient().login("old@example.com", testPassword), http.StatusSeeOther)
		r := a.newClient().register("OLD@example.com", "another", testPassword)
		assertStatus(t, r, http.StatusBadRequest)
		assertContains(t, r, "Email already registered")
	})
}

func TestLoginFormErrors(t *testing.T) {
	a := newApp(t)
	a.newClient().register("ali@example.com", "ali", testPassword)

	t.Run("wrong password shows the form again", func(t *testing.T) {
		r := a.newClient().login("Ali@Example.com", "wrongpassword")

		assertStatus(t, r, http.StatusUnauthorized)
		assertContains(t, r, "Invalid email or password")
		assertContains(t, r, `action="/login"`)
		assertContains(t, r, `value="ali@example.com"`)
		assertNotContains(t, r, "wrongpassword")
	})

	t.Run("unknown email gets the same message", func(t *testing.T) {
		r := a.newClient().login("nobody@example.com", testPassword)

		assertStatus(t, r, http.StatusUnauthorized)
		assertContains(t, r, "Invalid email or password")
		assertContains(t, r, `value="nobody@example.com"`)
	})

	t.Run("empty fields show the form again", func(t *testing.T) {
		r := a.newClient().login("", "")

		assertStatus(t, r, http.StatusBadRequest)
		assertContains(t, r, `action="/login"`)
		assertContains(t, r, "required")
	})

	t.Run("empty password keeps the typed email", func(t *testing.T) {
		r := a.newClient().login("ali@example.com", "")

		assertStatus(t, r, http.StatusBadRequest)
		assertContains(t, r, `value="ali@example.com"`)
	})
}
