package auth_test

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/user"
)

func TestLoginLimitByAccount(t *testing.T) {
	db, m, _ := setup(t)
	testdb.Exec(t, db, `ALTER TABLE users MODIFY email VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci NOT NULL`)
	for range 5 {
		testdb.Check(t, testdb.Call(m, nil, "POST", "/api/auth/login", `{"email":"reader@example.org","password":"wrong"}`), 401)
	}
	w := testdb.Call(m, nil, "POST", "/api/auth/login", `{"email":"réader@example.org","password":"wrong"}`)
	testdb.Check(t, w, 429)
	if w.Header().Get("Retry-After") == "" {
		t.Fatal("missing retry delay")
	}
}

func TestDisabledLoginSingleConnection(t *testing.T) {
	db, m, _ := setup(t)
	db.SetMaxOpenConns(1)
	testdb.Exec(t, db, "UPDATE users SET is_active=0")
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	r := httptest.NewRequestWithContext(ctx, "POST", "/api/auth/login", strings.NewReader(`{"email":"reader@example.org","password":"MyPass123"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	m.ServeHTTP(w, r)
	testdb.Check(t, w, 403)
	var count int
	if e := db.QueryRow("SELECT COUNT(*) FROM audit_logs WHERE user_id=1 AND action='login_failed'").Scan(&count); e != nil || count != 1 {
		t.Fatal("missing failed login audit", e)
	}
}

func setup(t *testing.T) (*sql.DB, *http.ServeMux, []*http.Cookie) {
	db := testdb.New(t, "000001_foundation")
	s := auth.New(db, []byte(strings.Repeat("x", 32)))
	m := http.NewServeMux()
	s.RegisterRoutes(m)
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	m.Handle("/admin", s.Admin(ok))
	m.Handle("/books", s.Page(ok))
	return db, m, testdb.Register(t, m)
}
func TestSession(t *testing.T) {
	_, m, c := setup(t)
	if len(c) != 3 {
		t.Fatal("missing cookies")
	}
	r := httptest.NewRequest("POST", "/api/auth/logout", nil)
	for _, v := range c {
		if v.HttpOnly == (v.Name == "csrf_token") || v.SameSite != http.SameSiteStrictMode {
			t.Fatal(v.Name)
		}
		r.AddCookie(v)
	}
	w := httptest.NewRecorder()
	m.ServeHTTP(w, r)
	testdb.Check(t, w, 403)
	testdb.Check(t, testdb.Call(m, c, "POST", "/api/auth/logout", ""), 204)
	testdb.Check(t, testdb.Call(m, c, "POST", "/api/auth/refresh", ""), 401)
	testdb.Check(t, testdb.Call(m, nil, "POST", "/api/auth/login", `{"email":"reader@example.org","password":"MyPass123"}`), 200)
}
func TestRoleChange(t *testing.T) {
	db, m, _ := setup(t)
	users := user.NewRepository(db)
	if err := users.SetRole(t.Context(), 1, "admin"); err != nil {
		t.Fatal(err)
	}
	w := testdb.Call(m, nil, "POST", "/api/auth/login", `{"email":"reader@example.org","password":"MyPass123"}`)
	testdb.Check(t, w, 200)
	c := w.Result().Cookies()
	testdb.Check(t, testdb.Call(m, c, "GET", "/admin", ""), 204)
	if err := users.SetRole(t.Context(), 1, "member"); err != nil {
		t.Fatal(err)
	}
	testdb.Check(t, testdb.Call(m, c, "GET", "/admin", ""), 403)
}

func TestDeactivatedUserLosesAccess(t *testing.T) {
	db, m, cookies := setup(t)
	users := user.NewRepository(db)
	if err := users.SetActive(t.Context(), 1, false); err != nil {
		t.Fatal(err)
	}
	testdb.Check(t, testdb.Call(m, cookies, "GET", "/admin", ""), 401)
	testdb.Check(t, testdb.Call(m, cookies, "GET", "/books", ""), 302)
	testdb.Check(t, testdb.Call(m, cookies, "POST", "/api/auth/refresh", ""), 401)
}

func TestRevokeOtherSessions(t *testing.T) {
	db, m, first := setup(t)
	users := user.NewRepository(db)
	login := testdb.Call(m, nil, "POST", "/api/auth/login", `{"email":"reader@example.org","password":"MyPass123"}`)
	testdb.Check(t, login, 200)
	current := login.Result().Cookies()
	r := httptest.NewRequest("PUT", "/api/me/password", nil)
	for _, c := range current {
		r.AddCookie(c)
	}
	if err := users.RevokeRefreshTokens(t.Context(), 1, auth.RefreshTokenHash(r)); err != nil {
		t.Fatal(err)
	}
	testdb.Check(t, testdb.Call(m, first, "POST", "/api/auth/refresh", ""), 401)
	renew := testdb.Call(m, current, "POST", "/api/auth/refresh", "")
	testdb.Check(t, renew, 204)

	// Without a cookie there is no current session to preserve.
	noSession := httptest.NewRequest("PUT", "/api/me/password", nil)
	if err := users.RevokeRefreshTokens(t.Context(), 1, auth.RefreshTokenHash(noSession)); err != nil {
		t.Fatal(err)
	}
	testdb.Check(t, testdb.Call(m, renew.Result().Cookies(), "POST", "/api/auth/refresh", ""), 401)
}
func TestRefreshRace(t *testing.T) {
	_, m, c := setup(t)
	ch := make(chan int, 2)
	for range 2 {
		go func() { ch <- testdb.Call(m, c, "POST", "/api/auth/refresh", "").Code }()
	}
	seen := map[int]bool{}
	seen[<-ch] = true
	seen[<-ch] = true
	if !seen[401] || !seen[204] {
		t.Fatal(seen)
	}
}
func TestPageRedirect(t *testing.T) {
	_, m, c := setup(t)
	testdb.Check(t, testdb.Call(m, nil, "GET", "/books", ""), 302)
	for _, v := range c {
		if v.Name == "access_token" {
			v.Value = "expired"
		}
	}
	w := testdb.Call(m, c, "GET", "/books", "")
	testdb.Check(t, w, 204)
	if len(w.Result().Cookies()) != 3 || auth.LocalNext("//example.org") != "/books" || auth.LocalNext(`/\example.org`) != "/books" {
		t.Fatal("renewal or redirect")
	}
}
