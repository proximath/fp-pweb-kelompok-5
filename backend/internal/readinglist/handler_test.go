package readinglist

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
)

type apiFixture struct {
	db  *sql.DB
	mux *http.ServeMux
	s   *Service
}

func setupAPI(t *testing.T) apiFixture {
	t.Helper()
	db := testDB(t)
	sessions := auth.New(db, []byte(strings.Repeat("x", 32)))
	mux := http.NewServeMux()
	sessions.RegisterRoutes(mux)
	s := &Service{DB: db, Auth: sessions}
	s.RegisterRoutes(mux)
	return apiFixture{db: db, mux: mux, s: s}
}

func (f apiFixture) signUp(t *testing.T, name string) []*http.Cookie {
	t.Helper()
	w := testdb.Call(f.mux, nil, "POST", "/api/auth/register", fmt.Sprintf(`{"name":%q,"email":"%s@example.org","password":"MyPass123"}`, name, name))
	testdb.Check(t, w, 201)
	return w.Result().Cookies()
}

func (f apiFixture) call(c []*http.Cookie, method, path, body string) *httptest.ResponseRecorder {
	return testdb.Call(f.mux, c, method, path, body)
}

func TestAPIReadingList(t *testing.T) {
	f := setupAPI(t)
	ayu := f.signUp(t, "ayu")
	budi := f.signUp(t, "budi")
	book := addBook(t, f.db, "Laskar Pelangi", "Andrea Hirata")

	testdb.Check(t, f.call(nil, "GET", "/api/reading-list", ""), 401)
	for _, body := range []string{`{}`, `{"book_id":1,"status":"done"}`, `{"book_id":1,"user_id":2}`, `{"book_id":"1"}`} {
		testdb.Check(t, f.call(ayu, "POST", "/api/reading-list", body), 400)
	}
	testdb.Check(t, f.call(ayu, "POST", "/api/reading-list", `{"book_id":99}`), 404)

	w := f.call(ayu, "POST", "/api/reading-list", fmt.Sprintf(`{"book_id":%d}`, book))
	testdb.Check(t, w, 201)
	for _, want := range []string{`"status":"want_to_read"`, `"title":"Laskar Pelangi"`, `"authors":[{"id":1,"name":"Andrea Hirata"}]`, `"added_at":`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("item is missing %s: %s", want, w.Body.String())
		}
	}
	testdb.Check(t, f.call(ayu, "POST", "/api/reading-list", fmt.Sprintf(`{"book_id":%d}`, book)), 409)

	path := fmt.Sprintf("/api/reading-list/%d", book)
	testdb.Check(t, f.call(budi, "PATCH", path, `{"status":"read"}`), 404)
	testdb.Check(t, f.call(budi, "DELETE", path, ""), 404)
	testdb.Check(t, f.call(ayu, "PATCH", path, `{"status":"done"}`), 400)
	testdb.Check(t, f.call(ayu, "PATCH", path, `{"status":"read","book_id":2}`), 400)
	testdb.Check(t, f.call(ayu, "PATCH", "/api/reading-list/abc", `{"status":"read"}`), 400)
	w = f.call(ayu, "PATCH", path, `{"status":"reading"}`)
	testdb.Check(t, w, 200)

	w = f.call(ayu, "GET", "/api/reading-list?status=reading", "")
	testdb.Check(t, w, 200)
	if !strings.Contains(w.Body.String(), `"counts":{"want_to_read":0,"reading":1,"read":0}`) || !strings.Contains(w.Body.String(), "Laskar Pelangi") {
		t.Errorf("list = %s", w.Body.String())
	}
	if w := f.call(budi, "GET", "/api/reading-list", ""); !strings.Contains(w.Body.String(), `"items":[]`) {
		t.Errorf("budi sees ayu's list: %s", w.Body.String())
	}
	testdb.Check(t, f.call(ayu, "GET", "/api/reading-list?status=done", ""), 400)

	testdb.Check(t, f.call(ayu, "DELETE", path, `{"x":1}`), 400)
	testdb.Check(t, f.call(ayu, "DELETE", path, ""), 204)
	testdb.Check(t, f.call(ayu, "DELETE", path, ""), 404)
}
