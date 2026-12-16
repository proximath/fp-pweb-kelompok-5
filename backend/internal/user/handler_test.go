package user

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
)

type apiFixture struct {
	db     *sql.DB
	mux    *http.ServeMux
	reader []*http.Cookie
}

func setupAPI(t *testing.T) apiFixture {
	t.Helper()
	db := testDB(t)
	sessions := auth.New(db, []byte(strings.Repeat("x", 32)))
	mux := http.NewServeMux()
	sessions.RegisterRoutes(mux)
	(&Service{DB: db, Auth: sessions}).RegisterRoutes(mux)
	return apiFixture{db: db, mux: mux, reader: testdb.Register(t, mux)}
}

func (f apiFixture) call(cookies []*http.Cookie, method, path, body string) *httptest.ResponseRecorder {
	return testdb.Call(f.mux, cookies, method, path, body)
}

func (f apiFixture) signUp(t *testing.T, name, email string) []*http.Cookie {
	t.Helper()
	w := f.call(nil, "POST", "/api/auth/register", fmt.Sprintf(`{"name":%q,"email":%q,"password":"MyPass123"}`, name, email))
	testdb.Check(t, w, 201)
	return w.Result().Cookies()
}

func (f apiFixture) userID(t *testing.T, email string) uint64 {
	t.Helper()
	var id uint64
	if err := f.db.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func withoutCSRF(cookies []*http.Cookie) []*http.Cookie {
	out := []*http.Cookie{}
	for _, c := range cookies {
		if c.Name != "csrf_token" {
			out = append(out, c)
		}
	}
	return out
}

func TestAPIMe(t *testing.T) {
	f := setupAPI(t)

	testdb.Check(t, f.call(nil, "GET", "/api/me", ""), 401)

	w := f.call(f.reader, "GET", "/api/me", "")
	testdb.Check(t, w, 200)
	var me auth.User
	json.Unmarshal(w.Body.Bytes(), &me)
	if me.Email != "reader@example.org" || me.Role != "member" {
		t.Errorf("me = %+v", me)
	}
	if strings.Contains(w.Body.String(), "password") {
		t.Errorf("response leaks password data: %s", w.Body.String())
	}

	w = f.call(f.reader, "PUT", "/api/me", `{"name":"Reader Two","email":"reader2@example.org"}`)
	testdb.Check(t, w, 200)
	if !strings.Contains(w.Body.String(), `"email":"reader2@example.org"`) {
		t.Errorf("update not returned: %s", w.Body.String())
	}

	for _, body := range []string{
		`{"name":"R","email":"r@example.org","role":"admin"}`,
		`{"name":"R","email":"r@example.org","user_id":2}`,
		`not json`,
	} {
		testdb.Check(t, f.call(f.reader, "PUT", "/api/me", body), 400)
	}
	var role string
	f.db.QueryRow(`SELECT role FROM users WHERE email = 'reader2@example.org'`).Scan(&role)
	if role != "member" {
		t.Errorf("role changed through /api/me: %s", role)
	}

	testdb.Check(t, f.call(withoutCSRF(f.reader), "PUT", "/api/me", `{"name":"R","email":"r@example.org"}`), 403)
}

func TestAPIPassword(t *testing.T) {
	f := setupAPI(t)
	other := f.call(nil, "POST", "/api/auth/login", `{"email":"reader@example.org","password":"MyPass123"}`)
	testdb.Check(t, other, 200)

	w := f.call(f.reader, "PUT", "/api/me/password", `{"current_password":"wrong-one","new_password":"NewPass456"}`)
	testdb.Check(t, w, 400)
	if !strings.Contains(w.Body.String(), "Current password is incorrect.") {
		t.Errorf("body = %s", w.Body.String())
	}

	testdb.Check(t, f.call(f.reader, "PUT", "/api/me/password", `{"current_password":"MyPass123","new_password":"NewPass456"}`), 204)

	testdb.Check(t, f.call(nil, "POST", "/api/auth/login", `{"email":"reader@example.org","password":"MyPass123"}`), 401)
	testdb.Check(t, f.call(nil, "POST", "/api/auth/login", `{"email":"reader@example.org","password":"NewPass456"}`), 200)

	if w := f.call(f.reader, "POST", "/api/auth/refresh", ""); w.Code >= 400 {
		t.Errorf("current session was logged out: %d %s", w.Code, w.Body.String())
	}
	if w := f.call(other.Result().Cookies(), "POST", "/api/auth/refresh", ""); w.Code != 401 {
		t.Errorf("other session still works: %d", w.Code)
	}
}

func TestAPIAdminUsers(t *testing.T) {
	f := setupAPI(t)
	budiCookies := f.signUp(t, "Budi Santoso", "budi@example.org")
	budi := f.userID(t, "budi@example.org")
	reader := f.userID(t, "reader@example.org")

	testdb.Check(t, f.call(nil, "GET", "/api/users", ""), 401)
	testdb.Check(t, f.call(f.reader, "GET", "/api/users", ""), 403)
	testdb.Check(t, f.call(f.reader, "PATCH", fmt.Sprintf("/api/users/%d", budi), `{"role":"admin"}`), 403)

	testdb.Exec(t, f.db, `UPDATE users SET role = 'admin' WHERE id = ?`, reader)

	w := f.call(f.reader, "GET", "/api/users?q=budi", "")
	testdb.Check(t, w, 200)
	var page UserPage
	json.Unmarshal(w.Body.Bytes(), &page)
	if page.Total != 1 || page.Items[0].Email != "budi@example.org" || page.PerPage != 10 {
		t.Errorf("page = %+v", page)
	}
	if !strings.Contains(w.Body.String(), `"active_loans":0`) {
		t.Errorf("active_loans missing: %s", w.Body.String())
	}
	testdb.Check(t, f.call(f.reader, "GET", "/api/users?role=owner", ""), 400)
	testdb.Check(t, f.call(f.reader, "GET", "/api/users?page=0", ""), 400)

	testdb.Check(t, f.call(f.reader, "PATCH", "/api/users/abc", `{"role":"admin"}`), 400)
	testdb.Check(t, f.call(f.reader, "PATCH", fmt.Sprintf("/api/users/%d", budi), `{"role":"admin","name":"x"}`), 400)
	testdb.Check(t, f.call(f.reader, "PATCH", fmt.Sprintf("/api/users/%d", reader), `{"is_active":false}`), 409)
	testdb.Check(t, f.call(f.reader, "PATCH", "/api/users/9999", `{"role":"admin"}`), 404)

	testdb.Check(t, f.call(f.reader, "PATCH", fmt.Sprintf("/api/users/%d", budi), `{"is_active":false}`), 200)
	testdb.Check(t, f.call(budiCookies, "GET", "/api/me", ""), 401)
	testdb.Check(t, f.call(nil, "POST", "/api/auth/login", `{"email":"budi@example.org","password":"MyPass123"}`), 403)

	w = f.call(f.reader, "PATCH", fmt.Sprintf("/api/users/%d", budi), `{"is_active":true,"role":"admin"}`)
	testdb.Check(t, w, 200)
	if !strings.Contains(w.Body.String(), `"role":"admin"`) || !strings.Contains(w.Body.String(), `"is_active":true`) {
		t.Errorf("body = %s", w.Body.String())
	}
}
