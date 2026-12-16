package loan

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
	db  *sql.DB
	mux *http.ServeMux
}

func setupAPI(t *testing.T) apiFixture {
	t.Helper()
	db := testDB(t)
	sessions := auth.New(db, []byte(strings.Repeat("x", 32)))
	mux := http.NewServeMux()
	sessions.RegisterRoutes(mux)
	(&Service{DB: db, Auth: sessions}).RegisterRoutes(mux)
	return apiFixture{db: db, mux: mux}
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

func noCSRF(cookies []*http.Cookie) []*http.Cookie {
	out := []*http.Cookie{}
	for _, c := range cookies {
		if c.Name != "csrf_token" {
			out = append(out, c)
		}
	}
	return out
}

func TestAPIBorrowAndReturn(t *testing.T) {
	f := setupAPI(t)
	ayu := f.signUp(t, "ayu")
	book := addBook(t, f.db, "Bumi Manusia", 2)

	testdb.Check(t, f.call(nil, "GET", "/api/loans/me", ""), 401)
	testdb.Check(t, f.call(noCSRF(ayu), "POST", "/api/loans", `{"book_id":1}`), 403)
	for _, body := range []string{`{}`, `{"book_id":0}`, `{"book_id":-1}`, `{"book_id":1,"user_id":2}`, `{"book_id":1,"status":"returned"}`, `[1]`} {
		testdb.Check(t, f.call(ayu, "POST", "/api/loans", body), 400)
	}
	testdb.Check(t, f.call(ayu, "POST", "/api/loans", `{"book_id":99}`), 404)

	w := f.call(ayu, "POST", "/api/loans", fmt.Sprintf(`{"book_id":%d}`, book))
	testdb.Check(t, w, 201)
	var l Loan
	json.Unmarshal(w.Body.Bytes(), &l)
	if w.Header().Get("Location") != fmt.Sprintf("/api/loans/%d", l.ID) || l.Status != "borrowed" || l.DueDate == "" {
		t.Errorf("borrow response: %s (Location %q)", w.Body.String(), w.Header().Get("Location"))
	}
	if strings.Contains(w.Body.String(), `"user"`) {
		t.Errorf("member response includes the user: %s", w.Body.String())
	}
	w = f.call(ayu, "POST", "/api/loans", fmt.Sprintf(`{"book_id":%d}`, book))
	testdb.Check(t, w, 409)
	if !strings.Contains(w.Body.String(), "You're already borrowing this book.") {
		t.Errorf("body = %s", w.Body.String())
	}

	w = f.call(ayu, "GET", "/api/loans/me", "")
	testdb.Check(t, w, 200)
	if !strings.Contains(w.Body.String(), `"items":[{"id":1,`) {
		t.Errorf("my loans = %s", w.Body.String())
	}
	testdb.Check(t, f.call(ayu, "GET", "/api/loans/me?status=lost", ""), 400)

	path := fmt.Sprintf("/api/loans/%d/return", l.ID)
	testdb.Check(t, f.call(ayu, "POST", path, `{"user_id":1}`), 400)
	testdb.Check(t, f.call(ayu, "POST", "/api/loans/abc/return", ""), 400)
	w = f.call(ayu, "POST", path, "")
	testdb.Check(t, w, 200)
	if !strings.Contains(w.Body.String(), `"penalty_days":0`) || !strings.Contains(w.Body.String(), `"blocked_until":null`) {
		t.Errorf("return = %s", w.Body.String())
	}
	testdb.Check(t, f.call(ayu, "POST", path, ""), 409)
}

func TestAPIReturnSomeoneElsesLoan(t *testing.T) {
	f := setupAPI(t)
	ayu := f.signUp(t, "ayu")
	budi := f.signUp(t, "budi")
	f.signUp(t, "dewi")
	testdb.Exec(t, f.db, `UPDATE users SET role = 'admin' WHERE email = 'dewi@example.org'`)
	admin := f.call(nil, "POST", "/api/auth/login", `{"email":"dewi@example.org","password":"MyPass123"}`)
	testdb.Check(t, admin, 200)
	book := addBook(t, f.db, "Bumi Manusia", 1)

	w := f.call(ayu, "POST", "/api/loans", fmt.Sprintf(`{"book_id":%d}`, book))
	testdb.Check(t, w, 201)
	testdb.Exec(t, f.db, `UPDATE loans SET due_date = CURDATE() - INTERVAL 2 DAY`)

	w = f.call(budi, "POST", "/api/loans/1/return", "")
	testdb.Check(t, w, 403)
	if !strings.Contains(w.Body.String(), "You can only return your own loans.") {
		t.Errorf("body = %s", w.Body.String())
	}
	if countLoans(t, f.db, "status = 'borrowed'") != 1 || stockOf(t, f.db, book) != 0 {
		t.Fatal("budi's request changed ayu's loan")
	}
	testdb.Check(t, f.call(budi, "GET", "/api/loans", ""), 403)
	if w := f.call(budi, "GET", "/api/loans/me", ""); !strings.Contains(w.Body.String(), `"items":[]`) {
		t.Errorf("budi sees loans: %s", w.Body.String())
	}

	w = f.call(admin.Result().Cookies(), "GET", "/api/loans?overdue=true&q=ayu", "")
	testdb.Check(t, w, 200)
	for _, want := range []string{`"total":1`, `"per_page":10`, `"overdue":true`, `"days_overdue":2`, `"email":"ayu@example.org"`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("admin list is missing %s: %s", want, w.Body.String())
		}
	}
	testdb.Check(t, f.call(admin.Result().Cookies(), "GET", "/api/loans?overdue=yes", ""), 400)

	w = f.call(admin.Result().Cookies(), "POST", "/api/loans/1/return", "")
	testdb.Check(t, w, 200)
	if !strings.Contains(w.Body.String(), `"penalty_days":4`) || !strings.Contains(w.Body.String(), `"name":"ayu"`) {
		t.Errorf("admin return = %s", w.Body.String())
	}
	w = f.call(ayu, "POST", "/api/loans", fmt.Sprintf(`{"book_id":%d}`, book))
	testdb.Check(t, w, 409)
	if !strings.Contains(w.Body.String(), "Borrowing is paused until") {
		t.Errorf("penalty not enforced: %s", w.Body.String())
	}
}
